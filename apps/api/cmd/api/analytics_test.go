package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestChannelAnalyticsUsesIsolatedWorkspace(t *testing.T) {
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
	if _, err := db.Exec(ctx, "TRUNCATE TABLE schedules, oauth_states, channels, jobs"); err != nil {
		t.Fatalf("clear analytics fixtures: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), "TRUNCATE TABLE schedules, oauth_states, channels, jobs")
	})
	var channelID string
	if err := db.QueryRow(ctx, `INSERT INTO channels
		(name, youtube_channel_id, status, engine_workspace_id, engine_workspace_status)
		VALUES ('Analytics Test Channel','UC-analytics-test','active','analytics-workspace','ready')
		RETURNING id::text`).Scan(&channelID); err != nil {
		t.Fatalf("create analytics channel: %v", err)
	}
	var calls int
	engineServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/analytics/channel" || r.URL.Query().Get("refresh") != "1" {
			t.Errorf("unexpected analytics request: %s %s", r.Method, r.URL.String())
		}
		if r.Header.Get("x-workspace-id") != "analytics-workspace" {
			t.Errorf("analytics workspace header = %q", r.Header.Get("x-workspace-id"))
		}
		calls++
		_, _ = w.Write([]byte(`{"success":true,"result":{"available":true,"channel":{"title":"Analytics Test Channel","views":1234},"recent":{"available":false,"reason":"Analytics API not enabled"}}}`))
	}))
	defer engineServer.Close()
	s := &server{db: db, engine: newEngineClient(engineServer.URL, "test-secret")}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/channels/"+channelID+"/analytics?refresh=1", nil)
	req.SetPathValue("id", channelID)
	rec := httptest.NewRecorder()
	s.getChannelAnalytics(rec, req)
	if rec.Code != http.StatusOK || calls != 1 {
		t.Fatalf("analytics returned %d calls=%d: %s", rec.Code, calls, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "1234") {
		t.Fatalf("analytics response missing channel metrics: %s", rec.Body.String())
	}
}
