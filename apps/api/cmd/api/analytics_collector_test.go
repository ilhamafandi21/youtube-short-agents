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

func TestAnalyticsCollectorPersistsChannelAndVideoSnapshots(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" { t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test") }
	ctx := context.Background()
	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil { t.Fatalf("connect test database: %v", err) }
	defer db.Close()
	if err := migrate(ctx, db); err != nil { t.Fatalf("migrate test database: %v", err) }
	if _, err := db.Exec(ctx, "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs"); err != nil {
		t.Fatalf("clear analytics collector fixtures: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs")
	})
	var channelID string
	if err := db.QueryRow(ctx, `INSERT INTO channels
		(name, youtube_channel_id, status, engine_workspace_id, engine_workspace_status)
		VALUES ('Analytics Collector Test','UC_ANALYTICS_TEST','active','analytics-collector-workspace','ready')
		RETURNING id::text`).Scan(&channelID); err != nil { t.Fatalf("create channel: %v", err) }
	if _, err := db.Exec(ctx, `INSERT INTO channel_automation_policies
		(channel_id,enabled,auto_research,auto_generate,auto_publish,publish_privacy,max_daily_uploads,require_fact_check)
		VALUES ($1,true,true,true,true,'private',3,true)`, channelID); err != nil {
		t.Fatalf("create automation policy: %v", err)
	}
	engineServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-workspace-id") != "analytics-collector-workspace" || r.Header.Get("x-api-key") != "test-secret" {
			t.Errorf("analytics collector missing workspace/auth headers")
		}
		switch r.URL.Path {
		case "/api/workspaces/analytics-collector-workspace/automation-policy":
			if r.Method != http.MethodPut { t.Errorf("workspace policy method = %s, want PUT", r.Method) }
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil { t.Errorf("decode policy body: %v", err) }
			if body["allowAutonomousLearning"] != true || body["approvalRequired"] != false {
				t.Errorf("workspace policy body = %#v", body)
			}
			_, _ = w.Write([]byte(`{"success":true,"result":{"approvalRequired":false}}`))
		case "/api/analytics/channel":
			_, _ = w.Write([]byte(`{"success":true,"result":{"available":true,"fetchedAt":"2026-12-17T10:00:00Z","channel":{"views":1234,"subscribers":56,"videos":7},"recent":{"available":true,"views":321,"watchHours":12.5}}}`))
		case "/analytics":
			_, _ = w.Write([]byte(realVideoAnalyticsFixture))
		default:
			http.NotFound(w, r)
		}
	}))
	defer engineServer.Close()
	s := &server{db: db, engine: newEngineClient(engineServer.URL, "test-secret")}
	s.collectChannelAnalytics(ctx, channelID, "analytics-collector-workspace")
	var channelSnapshots, videoSnapshots int
	if err := db.QueryRow(ctx, "SELECT COUNT(*) FROM channel_analytics_snapshots WHERE channel_id=$1", channelID).Scan(&channelSnapshots); err != nil { t.Fatal(err) }
	if err := db.QueryRow(ctx, "SELECT COUNT(*) FROM video_analytics_snapshots WHERE channel_id=$1", channelID).Scan(&videoSnapshots); err != nil { t.Fatal(err) }
	if channelSnapshots != 1 || videoSnapshots != 1 {
		t.Fatalf("collector snapshots channel=%d video=%d, want 1/1", channelSnapshots, videoSnapshots)
	}
}
