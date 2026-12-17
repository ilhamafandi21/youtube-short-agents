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
	if _, err := db.Exec(ctx, "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs"); err != nil {
		t.Fatalf("clear analytics fixtures: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs")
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
		if r.Method != http.MethodGet || r.URL.Path != "/api/analytics/channel" {
			t.Errorf("unexpected analytics request: %s %s", r.Method, r.URL.String())
		}
		if r.Header.Get("x-workspace-id") != "analytics-workspace" {
			t.Errorf("analytics workspace header = %q", r.Header.Get("x-workspace-id"))
		}
		calls++
		_, _ = w.Write([]byte(`{"success":true,"result":{"available":true,"fetchedAt":"2026-12-17T10:00:00Z","channel":{"title":"Analytics Test Channel","views":1234},"recent":{"available":false,"reason":"Analytics API not enabled"}}}`))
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
	// A second read of the same engine cache must not create a duplicate snapshot.
	secondReq := httptest.NewRequest(http.MethodGet, "/api/v1/channels/"+channelID+"/analytics", nil)
	secondReq.SetPathValue("id", channelID)
	secondRec := httptest.NewRecorder()
	s.getChannelAnalytics(secondRec, secondReq)
	if secondRec.Code != http.StatusOK || calls != 2 {
		t.Fatalf("cached analytics read returned %d calls=%d: %s", secondRec.Code, calls, secondRec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "1234") {
		t.Fatalf("analytics response missing channel metrics: %s", rec.Body.String())
	}
	var snapshotCount int
	if err := db.QueryRow(ctx, "SELECT COUNT(*) FROM channel_analytics_snapshots WHERE channel_id=$1", channelID).Scan(&snapshotCount); err != nil {
		t.Fatalf("count analytics snapshots: %v", err)
	}
	if snapshotCount != 1 {
		t.Fatalf("stored %d analytics snapshots, want 1", snapshotCount)
	}
	historyReq := httptest.NewRequest(http.MethodGet, "/api/v1/channels/"+channelID+"/analytics/history?limit=10", nil)
	historyReq.SetPathValue("id", channelID)
	historyRec := httptest.NewRecorder()
	s.getChannelAnalyticsHistory(historyRec, historyReq)
	if historyRec.Code != http.StatusOK || !strings.Contains(historyRec.Body.String(), "\"channel_views\":1234") {
		t.Fatalf("analytics history returned %d: %s", historyRec.Code, historyRec.Body.String())
	}
	invalidLimitReq := httptest.NewRequest(http.MethodGet, "/api/v1/channels/"+channelID+"/analytics/history?limit=100", nil)
	invalidLimitReq.SetPathValue("id", channelID)
	invalidLimitRec := httptest.NewRecorder()
	s.getChannelAnalyticsHistory(invalidLimitRec, invalidLimitReq)
	if invalidLimitRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid history limit returned %d, want 400", invalidLimitRec.Code)
	}
}

func TestChannelVideoAnalyticsUsesIsolatedWorkspace(t *testing.T) {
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
		t.Fatalf("clear video analytics fixtures: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs")
	})
	var channelID string
	if err := db.QueryRow(ctx, `INSERT INTO channels
		(name, youtube_channel_id, status, engine_workspace_id, engine_workspace_status)
		VALUES ('Video Analytics Channel','UC-video-test','active','video-analytics-workspace','ready')
		RETURNING id::text`).Scan(&channelID); err != nil {
		t.Fatalf("create video analytics channel: %v", err)
	}
	var calls int
	engineServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodGet || r.URL.Path != "/analytics" {
			t.Errorf("unexpected video analytics request: %s %s", r.Method, r.URL.String())
		}
		if r.Header.Get("x-workspace-id") != "video-analytics-workspace" {
			t.Errorf("video analytics workspace header = %q", r.Header.Get("x-workspace-id"))
		}
		_, _ = w.Write([]byte(realVideoAnalyticsFixture))
	}))
	defer engineServer.Close()
	s := &server{db: db, engine: newEngineClient(engineServer.URL, "test-secret")}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/channels/"+channelID+"/analytics/videos", nil)
	req.SetPathValue("id", channelID)
	rec := httptest.NewRecorder()
	s.getChannelVideoAnalytics(rec, req)
	if rec.Code != http.StatusOK || calls != 1 {
		t.Fatalf("video analytics returned %d calls=%d: %s", rec.Code, calls, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "video-123") || !strings.Contains(rec.Body.String(), "9876") {
		t.Fatalf("video analytics response missing video-level data: %s", rec.Body.String())
	}
	var storedVideoCount int
	if err := db.QueryRow(ctx, "SELECT COUNT(*) FROM video_analytics_snapshots WHERE channel_id=$1 AND video_id='video-123'", channelID).Scan(&storedVideoCount); err != nil {
		t.Fatalf("count persisted video analytics snapshots: %v", err)
	}
	if storedVideoCount != 1 {
		t.Fatalf("stored %d video analytics snapshots, want 1", storedVideoCount)
	}
}
