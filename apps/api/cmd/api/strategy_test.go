package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestChannelStrategyConfigurationIsWorkspaceScoped(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}
	defer db.Close()
	if err := migrate(ctx, db); err != nil {
		t.Fatalf("migrate test database: %v", err)
	}
	if _, err := db.Exec(ctx, "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs"); err != nil {
		t.Fatalf("clear strategy fixtures: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs")
	})
	var channelID string
	if err := db.QueryRow(ctx, `INSERT INTO channels
		(name, status, engine_workspace_id, engine_workspace_status)
		VALUES ('Strategy Test Channel','active','strategy-workspace','ready')
		RETURNING id::text`).Scan(&channelID); err != nil {
		t.Fatalf("create strategy channel: %v", err)
	}
	var saveCalls int
	engineServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-workspace-id") != "strategy-workspace" {
			t.Errorf("strategy workspace header = %q", r.Header.Get("x-workspace-id"))
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/dashboard":
			_, _ = w.Write([]byte(`{"channelStrategy":{"objective":"Educate","audience":"Curious viewers","contentPillars":["Science"]}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/operator/strategy":
			saveCalls++
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode engine strategy payload: %v", err)
			}
			if payload["status"] != "draft" || payload["cadencePerWeek"] != float64(1) ||
				payload["videosPerRun"] != float64(1) || payload["targetWindowDays"] != float64(28) ||
				payload["defaultFormat"] != "explainer" || payload["defaultLength"] != "short" || payload["primaryKpi"] != "views" {
				t.Errorf("strategy defaults or draft status incorrect: %#v", payload)
			}
			_, _ = w.Write([]byte(`{"success":true,"result":{"objective":"Teach science","audience":"Students","contentPillars":["Space"],"status":"draft"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer engineServer.Close()
	s := &server{db: db, engine: newEngineClient(engineServer.URL, "test-secret")}
	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/channels/"+channelID+"/strategy", nil)
	getReq.SetPathValue("id", channelID)
	getRec := httptest.NewRecorder()
	s.getChannelStrategy(getRec, getReq)
	if getRec.Code != http.StatusOK || !bytes.Contains(getRec.Body.Bytes(), []byte("Educate")) {
		t.Fatalf("get strategy returned %d: %s", getRec.Code, getRec.Body.String())
	}
	invalidReq := httptest.NewRequest(http.MethodPut, "/api/v1/channels/"+channelID+"/strategy",
		bytes.NewBufferString(`{"objective":"Teach science","audience":"Students","contentPillars":["Space"],"cadencePerWeek":0}`))
	invalidReq.SetPathValue("id", channelID)
	invalidRec := httptest.NewRecorder()
	s.saveChannelStrategy(invalidRec, invalidReq)
	if invalidRec.Code != http.StatusBadRequest || saveCalls != 0 {
		t.Fatalf("invalid cadence returned %d calls=%d: %s", invalidRec.Code, saveCalls, invalidRec.Body.String())
	}
	putReq := httptest.NewRequest(http.MethodPut, "/api/v1/channels/"+channelID+"/strategy",
		bytes.NewBufferString(`{"objective":"Teach science","audience":"Students","contentPillars":["Space"],"status":"active"}`))
	putReq.SetPathValue("id", channelID)
	putRec := httptest.NewRecorder()
	s.saveChannelStrategy(putRec, putReq)
	if putRec.Code != http.StatusOK || saveCalls != 1 {
		t.Fatalf("save strategy returned %d calls=%d: %s", putRec.Code, saveCalls, putRec.Body.String())
	}
}
