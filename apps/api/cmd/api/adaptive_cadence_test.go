package main

import (
	"context"
	"net/http"
	"os"
	"strings"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestEvaluateAdaptiveCadenceRequiresComparableEvidence(t *testing.T) {
	previousWindow := analyticsWindow{start: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), end: time.Date(2026, 11, 7, 0, 0, 0, 0, time.UTC)}
	currentWindow := analyticsWindow{start: time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC), end: time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC)}
	previous := []videoScoreObservation{{"v1", 40}, {"v2", 50}, {"v3", 60}}
	improved := []videoScoreObservation{{"v1", 60}, {"v2", 70}, {"v3", 80}}
	got := evaluateAdaptiveCadence(previous, improved, previousWindow, currentWindow)
	if got.deltaMinutes != -30 || got.sampleCount != 3 || got.reason != "performance_improved" {
		t.Fatalf("improvement evaluation = %#v, want -30 minutes with 3 matched videos", got)
	}

	declined := []videoScoreObservation{{"v1", 20}, {"v2", 25}, {"v3", 30}}
	got = evaluateAdaptiveCadence(previous, declined, previousWindow, currentWindow)
	if got.deltaMinutes != 30 || got.reason != "performance_declined" {
		t.Fatalf("decline evaluation = %#v, want +30 minutes", got)
	}

	got = evaluateAdaptiveCadence(previous, improved[:2], previousWindow, currentWindow)
	if got.deltaMinutes != 0 || got.reason != "insufficient_data" {
		t.Fatalf("sparse evaluation = %#v, want no change", got)
	}

	unequalWindow := analyticsWindow{start: currentWindow.start, end: currentWindow.end.Add(24 * time.Hour)}
	got = evaluateAdaptiveCadence(previous, improved, previousWindow, unequalWindow)
	if got.deltaMinutes != 0 || got.reason != "incomparable_reporting_windows" {
		t.Fatalf("unequal window evaluation = %#v, want no change", got)
	}
}

func TestAdaptiveCadencePersistsBoundedIdempotentAdjustment(t *testing.T) {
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
		t.Fatalf("clear adaptive cadence fixtures: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs")
	})
	var channelID, scheduleID string
	if err := db.QueryRow(ctx, `INSERT INTO channels (name, status) VALUES ('Adaptive cadence test','active') RETURNING id::text`).Scan(&channelID); err != nil {
		t.Fatalf("create channel: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO channel_automation_policies (channel_id,enabled,auto_generate)
		VALUES ($1,true,true)`, channelID); err != nil { t.Fatalf("create policy: %v", err) }
	if _, err := db.Exec(ctx, "UPDATE app_settings SET value='{\"enabled\":true}'::jsonb WHERE key='orchestrator'"); err != nil {
		t.Fatalf("enable master orchestrator: %v", err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO schedules (channel_id,interval_minutes,enabled,input,next_run_at)
		VALUES ($1,300,true,'{}'::jsonb,NOW()+INTERVAL '1 hour') RETURNING id::text`, channelID).Scan(&scheduleID); err != nil {
		t.Fatalf("create schedule: %v", err)
	}
	previousStart, previousEnd := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 7, 0, 0, 0, 0, time.UTC)
	currentStart, currentEnd := time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC)
	for index, videoID := range []string{"v1", "v2", "v3"} {
		previousScore := float64(40 + index*10)
		currentScore := float64(60 + index*10)
		if _, err := db.Exec(ctx, `INSERT INTO video_analytics_snapshots
			(channel_id,video_id,reporting_start,reporting_end,performance_score,raw_payload)
			VALUES ($1,$2,$3,$4,$5,'{}'::jsonb),($1,$2,$6,$7,$8,'{}'::jsonb)`,
			channelID, videoID, previousStart, previousEnd, previousScore, currentStart, currentEnd, currentScore); err != nil {
			t.Fatalf("insert analytics window for %s: %v", videoID, err)
		}
	}
	s := &server{db: db}
	s.applyAdaptiveCadence(ctx, channelID)
	var interval, auditCount int
	if err := db.QueryRow(ctx, "SELECT interval_minutes FROM schedules WHERE id=$1", scheduleID).Scan(&interval); err != nil { t.Fatal(err) }
	if err := db.QueryRow(ctx, "SELECT COUNT(*) FROM adaptive_cadence_adjustments WHERE schedule_id=$1", scheduleID).Scan(&auditCount); err != nil { t.Fatal(err) }
	if interval != 270 || auditCount != 1 {
		t.Fatalf("after adjustment interval=%d audit=%d, want 270 and 1", interval, auditCount)
	}
	s.applyAdaptiveCadence(ctx, channelID)
	if err := db.QueryRow(ctx, "SELECT interval_minutes FROM schedules WHERE id=$1", scheduleID).Scan(&interval); err != nil { t.Fatal(err) }
	if err := db.QueryRow(ctx, "SELECT COUNT(*) FROM adaptive_cadence_adjustments WHERE schedule_id=$1", scheduleID).Scan(&auditCount); err != nil { t.Fatal(err) }
	if interval != 270 || auditCount != 1 {
		t.Fatalf("repeated collection changed interval=%d audit=%d; adjustment must be idempotent", interval, auditCount)
	}
	historyReq := httptest.NewRequest(http.MethodGet, "/?limit=10", nil)
	historyReq.SetPathValue("id", channelID)
	historyRec := httptest.NewRecorder()
	s.getAdaptiveCadenceHistory(historyRec, historyReq)
	if historyRec.Code != http.StatusOK || !strings.Contains(historyRec.Body.String(), `"previous_interval_minutes":300`) {
		t.Fatalf("cadence history response %d: %s", historyRec.Code, historyRec.Body.String())
	}
	thirdStart, thirdEnd := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
	for index, videoID := range []string{"v1", "v2", "v3"} {
		if _, err := db.Exec(ctx, `INSERT INTO video_analytics_snapshots
			(channel_id,video_id,reporting_start,reporting_end,performance_score,raw_payload)
			VALUES ($1,$2,$3,$4,$5,'{}'::jsonb)`, channelID, videoID, thirdStart, thirdEnd, float64(80+index*10)); err != nil {
			t.Fatalf("insert third analytics window for %s: %v", videoID, err)
		}
	}
	if _, err := db.Exec(ctx, "UPDATE app_settings SET value='{\"enabled\":false}'::jsonb WHERE key='orchestrator'"); err != nil {
		t.Fatalf("disable master orchestrator: %v", err)
	}
	s.applyAdaptiveCadence(ctx, channelID)
	if err := db.QueryRow(ctx, "SELECT interval_minutes FROM schedules WHERE id=$1", scheduleID).Scan(&interval); err != nil { t.Fatal(err) }
	if interval != 270 {
		t.Fatalf("cadence changed while Master Orchestrator OFF: interval=%d, want 270", interval)
	}
}
