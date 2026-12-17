package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// This integration test runs against the PostgreSQL service configured in CI.
// It is skipped for local unit-test runs that do not provide TEST_DATABASE_URL.
func TestMasterOrchestratorDispatchAndResumeGate(t *testing.T) {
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
	if err := db.Ping(ctx); err != nil {
		t.Fatalf("ping test database: %v", err)
	}
	if err := migrate(ctx, db); err != nil {
		t.Fatalf("migrate test database: %v", err)
	}
	if _, err := db.Exec(ctx, "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs"); err != nil {
		t.Fatalf("clear integration fixtures: %v", err)
	}
	var channelID string
	if err := db.QueryRow(ctx, "INSERT INTO channels (name, status, engine_workspace_id, engine_workspace_status) VALUES ($1,$2,$3,$4) RETURNING id::text", "Test Channel", "active", "test-workspace", "ready").Scan(&channelID); err != nil {
		t.Fatalf("create test channel: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs")
	})

	var generateCalls, resumeCalls, cancelCalls int
	engineServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/generate":
			if got := r.Header.Get("x-workspace-id"); got != "test-workspace" { t.Errorf("generate workspace = %q, want test-workspace", got) }
			generateCalls++
			_, _ = w.Write([]byte(`{"success":true,"result":{"jobId":"engine-job-test"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/jobs/engine-job-test/resume":
			if got := r.Header.Get("x-workspace-id"); got != "test-workspace" { t.Errorf("resume workspace = %q, want test-workspace", got) }
			resumeCalls++
			_, _ = w.Write([]byte(`{"success":true}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/jobs/engine-job-test/cancel":
			if got := r.Header.Get("x-workspace-id"); got != "test-workspace" { t.Errorf("cancel workspace = %q, want test-workspace", got) }
			cancelCalls++
			_, _ = w.Write([]byte(`{"success":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer engineServer.Close()

	s := &server{db: db, engine: newEngineClient(engineServer.URL, "test-secret")}
	setOrchestrator := func(enabled bool) {
		t.Helper()
		payload, _ := json.Marshal(map[string]bool{"enabled": enabled})
		if _, err := db.Exec(ctx, "UPDATE app_settings SET value=$1::jsonb WHERE key='orchestrator'", string(payload)); err != nil {
			t.Fatalf("set orchestrator=%v: %v", enabled, err)
		}
	}
	post := func(handler http.HandlerFunc, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
		rec := httptest.NewRecorder()
		handler(rec, req)
		return rec
	}

	// Master OFF must reject production before an engine request or job insert.
	setOrchestrator(false)
	blockedCreate := post(s.createJob, "/api/v1/jobs", fmt.Sprintf(`{"kind":"production","channel_id":"%s","input":{"topic":"test topic"}}`, channelID))
	if blockedCreate.Code != http.StatusConflict {
		t.Fatalf("create while OFF returned %d, want %d: %s", blockedCreate.Code, http.StatusConflict, blockedCreate.Body.String())
	}
	if generateCalls != 0 {
		t.Fatalf("engine received %d generate calls while Master was OFF", generateCalls)
	}
	var count int
	if err := db.QueryRow(ctx, "SELECT COUNT(*) FROM jobs").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("created %d jobs while Master was OFF, want 0", count)
	}

	// Turn ON, dispatch once, then turn OFF and prove resume is blocked.
	setOrchestrator(true)
	created := post(s.createJob, "/api/v1/jobs", fmt.Sprintf(`{"kind":"production","channel_id":"%s","input":{"topic":"test topic"}}`, channelID))
	if created.Code != http.StatusCreated {
		t.Fatalf("create while ON returned %d, want %d: %s", created.Code, http.StatusCreated, created.Body.String())
	}
	var response jobResponse
	if err := json.Unmarshal(created.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if response.ID == "" || response.Status != "dispatched" || response.Input["length"] != "short" || generateCalls != 1 {
		t.Fatalf("unexpected dispatch result: response=%#v generateCalls=%d", response, generateCalls)
	}

	setOrchestrator(false)
	resumeReq := httptest.NewRequest(http.MethodPost, "/api/v1/jobs/"+response.ID+"/resume", bytes.NewBufferString(`{"stage":"script"}`))
	resumeReq.SetPathValue("id", response.ID)
	resumeRec := httptest.NewRecorder()
	s.resumeJob(resumeRec, resumeReq)
	if resumeRec.Code != http.StatusConflict {
		t.Fatalf("resume while OFF returned %d, want %d: %s", resumeRec.Code, http.StatusConflict, resumeRec.Body.String())
	}
	if resumeCalls != 0 {
		t.Fatalf("engine received %d resume calls while Master was OFF", resumeCalls)
	}

	// Cancel remains available while OFF as an emergency stop control.
	cancelReq := httptest.NewRequest(http.MethodPost, "/api/v1/jobs/"+response.ID+"/cancel", bytes.NewBufferString(`{"reason":"safety stop"}`))
	cancelReq.SetPathValue("id", response.ID)
	cancelRec := httptest.NewRecorder()
	s.cancelJob(cancelRec, cancelReq)
	if cancelRec.Code != http.StatusOK {
		t.Fatalf("cancel while OFF returned %d, want %d: %s", cancelRec.Code, http.StatusOK, cancelRec.Body.String())
	}
	if cancelCalls != 1 {
		t.Fatalf("engine received %d cancel calls, want 1", cancelCalls)
	}
}
