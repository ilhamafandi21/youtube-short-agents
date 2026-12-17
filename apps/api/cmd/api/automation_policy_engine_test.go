package main

import (
	"context"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAutomationPolicySynchronizesExistingWorkspaceApproval(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" { t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test") }
	ctx := context.Background()
	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil { t.Fatalf("connect test database: %v", err) }
	defer db.Close()
	if err := migrate(ctx, db); err != nil { t.Fatalf("migrate test database: %v", err) }
	if _, err := db.Exec(ctx, "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs"); err != nil {
		t.Fatalf("clear policy sync fixtures: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs")
	})
	var channelID string
	if err := db.QueryRow(ctx, `INSERT INTO channels
		(name, status, engine_workspace_id, engine_workspace_status)
		VALUES ('Policy Sync Test','active','policy-sync-workspace','ready')
		RETURNING id::text`).Scan(&channelID); err != nil { t.Fatalf("create channel: %v", err) }
	var approvalRequired []bool
	var privacyModes []string
	var aiRightsModes []bool
	var learningModes []bool
	engineServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/api/workspaces/policy-sync-workspace/automation-policy" {
			t.Errorf("unexpected engine policy request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil { t.Errorf("decode body: %v", err) }
		approvalRequired = append(approvalRequired, body["approvalRequired"] == false)
		privacyModes = append(privacyModes, body["privacyStatus"].(string))
		aiRightsModes = append(aiRightsModes, body["allowAIGeneratedMedia"] == true)
		learningModes = append(learningModes, body["allowAutonomousLearning"] == true)
		_, _ = w.Write([]byte(`{"success":true,"result":{"approvalRequired":false}}`))
	}))
	defer engineServer.Close()
	s := &server{db: db, engine: newEngineClient(engineServer.URL, "test-secret")}
	call := func(enabled, autoPublish bool) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]any{
			"enabled": enabled, "auto_research": true, "auto_generate": true,
			"auto_publish": autoPublish, "publish_privacy": "private",
			"max_daily_uploads": 3, "require_fact_check": true, "allow_ai_generated_media": true,
		})
		req := httptest.NewRequest(http.MethodPut, "/api/v1/channels/"+channelID+"/automation-policy", bytes.NewReader(body))
		req.SetPathValue("id", channelID)
		rec := httptest.NewRecorder()
		s.updateChannelAutomationPolicy(rec, req)
		return rec
	}
	if rec := call(true, true); rec.Code != http.StatusOK {
		t.Fatalf("enable auto publish returned %d: %s", rec.Code, rec.Body.String())
	}
	if rec := call(false, true); rec.Code != http.StatusOK {
		t.Fatalf("disable automation returned %d: %s", rec.Code, rec.Body.String())
	}
	if len(approvalRequired) != 2 || !approvalRequired[0] || approvalRequired[1] || privacyModes[0] != "private" || privacyModes[1] != "private" || !aiRightsModes[0] || !aiRightsModes[1] || !learningModes[0] || learningModes[1] {
		t.Fatalf("workspace policy updates approval=%#v privacy=%#v aiRights=%#v learning=%#v, want approvalRequired=false then true, [private private], [true true], [true false]", approvalRequired, privacyModes, aiRightsModes, learningModes)
	}
}
