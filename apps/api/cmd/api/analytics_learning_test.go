package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAnalyticsLearningRefreshIsIdempotentAndBackedOff(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil { t.Fatalf("connect test database: %v", err) }
	defer db.Close()
	if err := migrate(ctx, db); err != nil { t.Fatalf("migrate test database: %v", err) }
	if _, err := db.Exec(ctx, "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs"); err != nil {
		t.Fatalf("clear analytics learning fixtures: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs")
	})
	var channelID string
	if err := db.QueryRow(ctx, `INSERT INTO channels (name,status) VALUES ('Learning refresh test','active') RETURNING id::text`).Scan(&channelID); err != nil {
		t.Fatalf("create channel: %v", err)
	}
	start, end := "2026-11-01", "2026-11-07"
	startDate, _ := time.Parse("2006-01-02", start)
	endDate, _ := time.Parse("2006-01-02", end)
	for _, videoID := range []string{"video-success", "video-failure"} {
		if _, err := db.Exec(ctx, `INSERT INTO video_analytics_snapshots
			(channel_id,video_id,reporting_start,reporting_end,performance_score,raw_payload)
			VALUES ($1,$2,$3,$4,55,'{}'::jsonb)`, channelID, videoID, startDate, endDate); err != nil {
			t.Fatalf("insert video snapshot %s: %v", videoID, err)
		}
	}
	calls := map[string]int{}
	engineServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("x-api-key") != "test-secret" ||
			r.Header.Get("x-workspace-id") != "learning-workspace" {
			t.Errorf("unexpected learning request: %s %s", r.Method, r.URL.Path)
		}
		if r.URL.Path != "/api/retention/video-success/refresh" && r.URL.Path != "/api/retention/video-failure/refresh" {
			http.NotFound(w, r)
			return
		}
		calls[r.URL.Path]++
		if r.URL.Path == "/api/retention/video-failure/refresh" {
			http.Error(w, "analytics provider unavailable", http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"result":{"measured":true},"learning":{"confidence":"high"},"analytics":{"simulated":false}}`))
	}))
	defer engineServer.Close()
	s := &server{db: db, engine: newEngineClient(engineServer.URL, "test-secret")}
	videos := []videoAnalyticsSnapshot{
		{VideoID: "video-success"},
		{VideoID: "video-failure"},
	}
	for index := range videos {
		videos[index].Analytics.Period.StartDate = start
		videos[index].Analytics.Period.EndDate = end
	}
	s.refreshAnalyticsLearning(ctx, channelID, "learning-workspace", videos)
	var successStatus, failureStatus string
	var successAttempts, failureAttempts int
	if err := db.QueryRow(ctx, "SELECT learning_status,learning_attempts FROM video_analytics_snapshots WHERE channel_id=$1 AND video_id='video-success'", channelID).Scan(&successStatus, &successAttempts); err != nil { t.Fatal(err) }
	if err := db.QueryRow(ctx, "SELECT learning_status,learning_attempts FROM video_analytics_snapshots WHERE channel_id=$1 AND video_id='video-failure'", channelID).Scan(&failureStatus, &failureAttempts); err != nil { t.Fatal(err) }
	if successStatus != "completed" || successAttempts != 1 || failureStatus != "failed" || failureAttempts != 1 {
		t.Fatalf("learning state success=%s/%d failure=%s/%d", successStatus, successAttempts, failureStatus, failureAttempts)
	}
	s.refreshAnalyticsLearning(ctx, channelID, "learning-workspace", videos)
	if calls["/api/retention/video-success/refresh"] != 1 || calls["/api/retention/video-failure/refresh"] != 1 {
		t.Fatalf("refresh calls repeated despite completion/backoff: %#v", calls)
	}
}
