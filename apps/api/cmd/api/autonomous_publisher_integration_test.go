package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAutonomousPublisherPublishesOnlyEngineApprovedContent(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" { t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test") }
	ctx := context.Background()
	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil { t.Fatalf("connect test database: %v", err) }
	defer db.Close()
	if err := migrate(ctx, db); err != nil { t.Fatalf("migrate test database: %v", err) }
	if _, err := db.Exec(ctx, "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs"); err != nil {
		t.Fatalf("clear autonomous publisher fixtures: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs")
	})
	if _, err := db.Exec(ctx, "UPDATE app_settings SET value='{\"enabled\":true}'::jsonb WHERE key='orchestrator'"); err != nil {
		t.Fatalf("enable master orchestrator: %v", err)
	}
	var channelID, jobID string
	if err := db.QueryRow(ctx, `INSERT INTO channels
		(name, youtube_channel_id, status, engine_workspace_id, engine_workspace_status)
		VALUES ('Autonomous Publish Test','UC_AUTOMATION_TEST','active','automation-workspace','ready')
		RETURNING id::text`).Scan(&channelID); err != nil { t.Fatalf("create channel: %v", err) }
	if _, err := db.Exec(ctx, `INSERT INTO channel_automation_policies
		(channel_id, enabled, auto_research, auto_generate, auto_publish, publish_privacy, max_daily_uploads, require_fact_check)
		VALUES ($1,true,true,true,true,'public',3,true)`, channelID); err != nil { t.Fatalf("create automation policy: %v", err) }
	input, _ := json.Marshal(map[string]any{
		"channel_id": channelID, "engine_workspace_id": "automation-workspace",
		"production_id": "production-autonomous-1", "engine_job_id": "engine-job-1",
		"auto_publish": true, "artifact_available": true,
	})
	if err := db.QueryRow(ctx, "INSERT INTO jobs (kind,status,input) VALUES ('production','succeeded',$1::jsonb) RETURNING id::text", string(input)).Scan(&jobID); err != nil {
		t.Fatalf("create production job: %v", err)
	}
	var publishCalls int
	engineServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-workspace-id") != "automation-workspace" || r.Header.Get("x-api-key") != "test-secret" {
			t.Errorf("missing engine workspace/auth headers: %#v", r.Header)
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/content/production-autonomous-1":
			_, _ = w.Write([]byte(`{"status":"ready","review_status":"approved","assets":{"finalVideo":{"simulated":false}},"mediaProvenance":{"visualAssetCount":1,"assets":[{"origin":"stock","mediaType":"image","provider":"pexels","externalId":"123","sourceUrl":"https://www.pexels.com/photo/123","creator":"Creator","license":"Pexels License (free commercial use, no attribution required)"}]},"script":{"factCheckRequired":false,"unverifiedClaimCount":0}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/publish/production-autonomous-1":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil { t.Errorf("decode publish request: %v", err) }
			if body["privacyStatus"] != "public" { t.Errorf("publish privacy = %q, want public", body["privacyStatus"]) }
			publishCalls++
			_, _ = w.Write([]byte(`{"success":true,"result":{"videoId":"youtube-video-1"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer engineServer.Close()
	s := &server{db: db, engine: newEngineClient(engineServer.URL, "test-secret")}
	s.processAutonomousPublish(ctx, jobID)
	var saved []byte
	if err := db.QueryRow(ctx, "SELECT input FROM jobs WHERE id=$1", jobID).Scan(&saved); err != nil { t.Fatalf("read job: %v", err) }
	var result map[string]any
	if err := json.Unmarshal(saved, &result); err != nil { t.Fatal(err) }
	if result["published"] != true || result["publish_state"] != "published" || result["published_privacy"] != "public" {
		t.Fatalf("autonomous publish state not persisted: %#v", result)
	}
	if publishCalls != 1 { t.Fatalf("publish calls = %d, want 1", publishCalls) }
}

func TestAutonomousPublisherBlocksUnreviewedContent(t *testing.T) {
	approved, factCheck, unverified, err := autonomousContentPublishable(json.RawMessage(`{"review_status":"needs_review","script":{"factCheckRequired":false,"unverifiedClaimCount":0}}`))
	if err != nil || approved || factCheck || unverified != 0 {
		t.Fatalf("unreviewed content must be blocked: approved=%v factCheck=%v unverified=%d err=%v", approved, factCheck, unverified, err)
	}
}
