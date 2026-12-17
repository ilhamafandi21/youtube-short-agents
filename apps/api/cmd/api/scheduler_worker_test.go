package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPlatformSchedulerRespectsMasterAndDispatchesDueSchedule(t *testing.T) {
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
		t.Fatalf("clear scheduler fixtures: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs")
	})

	var channelID, scheduleID string
	if err := db.QueryRow(ctx, `INSERT INTO channels
		(name, status, engine_workspace_id, engine_workspace_status)
		VALUES ('Scheduler Test Channel','active','scheduler-workspace','ready')
		RETURNING id::text`).Scan(&channelID); err != nil {
		t.Fatalf("create scheduler channel: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO channel_automation_policies
		(channel_id, enabled, auto_research, auto_generate, auto_publish, publish_privacy, max_daily_uploads, require_fact_check)
		VALUES ($1,true,true,true,true,'private',3,true)`, channelID); err != nil {
		t.Fatalf("enable autonomous policy: %v", err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO schedules
		(channel_id, interval_minutes, enabled, input, next_run_at)
		VALUES ($1,120,true,'{"topic":"scheduled test topic"}'::jsonb,NOW()-INTERVAL '1 minute')
		RETURNING id::text`, channelID).Scan(&scheduleID); err != nil {
		t.Fatalf("create due schedule: %v", err)
	}

	var pausedChannelID, deferredScheduleID string
	if err := db.QueryRow(ctx, `INSERT INTO channels
		(name, status, engine_workspace_id, engine_workspace_status)
		VALUES ('Paused Scheduler Channel','paused','paused-workspace','ready')
		RETURNING id::text`).Scan(&pausedChannelID); err != nil {
		t.Fatalf("create paused channel: %v", err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO schedules
		(channel_id, interval_minutes, enabled, input, next_run_at)
		VALUES ($1,120,true,'{"topic":"must defer"}'::jsonb,NOW()-INTERVAL '1 minute')
		RETURNING id::text`, pausedChannelID).Scan(&deferredScheduleID); err != nil {
		t.Fatalf("create deferred schedule: %v", err)
	}

	var generateCalls atomic.Int32
	engineServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/generate" {
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("x-workspace-id"); got != "scheduler-workspace" {
			t.Errorf("workspace header = %q, want scheduler-workspace", got)
		}
		generateCalls.Add(1)
		_, _ = w.Write([]byte(`{"success":true,"result":{"jobId":"scheduled-engine-job"}}`))
	}))
	defer engineServer.Close()
	s := &server{db: db, engine: newEngineClient(engineServer.URL, "test-secret")}

	setMaster := func(enabled bool) {
		t.Helper()
		payload, _ := json.Marshal(map[string]bool{"enabled": enabled})
		if _, err := db.Exec(ctx, "UPDATE app_settings SET value=$1::jsonb WHERE key='orchestrator'", string(payload)); err != nil {
			t.Fatalf("set Master Orchestrator=%v: %v", enabled, err)
		}
	}
	setMaster(false)
	if err := s.dispatchDueSchedules(ctx); err != nil {
		t.Fatalf("dispatch while Master OFF: %v", err)
	}
	if got := generateCalls.Load(); got != 0 {
		t.Fatalf("engine received %d requests while Master OFF", got)
	}
	var jobCount int
	if err := db.QueryRow(ctx, "SELECT COUNT(*) FROM jobs").Scan(&jobCount); err != nil {
		t.Fatal(err)
	}
	if jobCount != 0 {
		t.Fatalf("scheduler created %d jobs while Master OFF", jobCount)
	}

	setMaster(true)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- s.dispatchDueSchedules(ctx)
		}()
	}
	wg.Wait()
	close(errs)
	for dispatchErr := range errs {
		if dispatchErr != nil {
			t.Fatalf("concurrent dispatch while Master ON: %v", dispatchErr)
		}
	}
	if got := generateCalls.Load(); got != 1 {
		t.Fatalf("concurrent workers sent %d engine requests, want exactly one", got)
	}
	var status, engineJobID, length, autoPublish, privacy string
	if err := db.QueryRow(ctx, "SELECT status, input->>'engine_job_id', input->>'length', input->>'auto_publish', input->>'publish_privacy' FROM jobs ORDER BY created_at DESC LIMIT 1").Scan(&status, &engineJobID, &length, &autoPublish, &privacy); err != nil {
		t.Fatalf("read dispatched job: %v", err)
	}
	if status != "dispatched" || engineJobID != "scheduled-engine-job" || length != "short" || autoPublish != "true" || privacy != "private" {
		t.Fatalf("unexpected scheduled job status=%q engine_job_id=%q", status, engineJobID)
	}
	var nextRunIsFuture bool
	var lastJobID string
	if err := db.QueryRow(ctx, "SELECT next_run_at > NOW(), last_job_id::text FROM schedules WHERE id=$1", scheduleID).Scan(&nextRunIsFuture, &lastJobID); err != nil {
		t.Fatalf("read schedule after dispatch: %v", err)
	}
	if !nextRunIsFuture || lastJobID == "" {
		t.Fatalf("schedule was not advanced after dispatch: next_run_future=%v last_job_id=%q", nextRunIsFuture, lastJobID)
	}
	var deferredHasNoRun bool
	var deferredError string
	if err := db.QueryRow(ctx, "SELECT last_run_at IS NULL, COALESCE(last_error,'') FROM schedules WHERE id=$1", deferredScheduleID).Scan(&deferredHasNoRun, &deferredError); err != nil {
		t.Fatalf("read deferred schedule: %v", err)
	}
	if !deferredHasNoRun || deferredError == "" {
		t.Fatalf("deferred schedule should retain empty last_run_at and explain deferral; null=%v error=%q", deferredHasNoRun, deferredError)
	}
}
