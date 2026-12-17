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

func TestChannelIdeasProxyAndMasterGatedGeneration(t *testing.T) {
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
		t.Fatalf("clear idea fixtures: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs")
	})
	var channelID string
	if err := db.QueryRow(ctx, `INSERT INTO channels
		(name, status, engine_workspace_id, engine_workspace_status)
		VALUES ('Idea Test Channel','active','idea-workspace','ready')
		RETURNING id::text`).Scan(&channelID); err != nil {
		t.Fatalf("create idea channel: %v", err)
	}

	var createCalls, updateCalls, generateCalls int
	engineServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("x-workspace-id"); got != "idea-workspace" {
			t.Errorf("workspace header = %q, want idea-workspace", got)
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/dashboard":
			_, _ = w.Write([]byte(`{"ideas":[{"id":"idea-123","topic":"Mars"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/ideas":
			createCalls++
			_, _ = w.Write([]byte(`{"success":true,"result":{"id":"idea-123","topic":"Mars"}}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/ideas/idea-123":
			updateCalls++
			_, _ = w.Write([]byte(`{"success":true,"result":{"id":"idea-123","topic":"Mars 2"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/ideas/idea-123/generate":
			generateCalls++
			_, _ = w.Write([]byte(`{"success":true,"result":{"id":"engine-idea-job"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer engineServer.Close()
	s := &server{db: db, engine: newEngineClient(engineServer.URL, "test-secret")}
	makeRequest := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.SetPathValue("id", channelID)
		if method == http.MethodPatch || (method == http.MethodPost && path != "/api/v1/channels/"+channelID+"/ideas") {
			req.SetPathValue("ideaID", "idea-123")
		}
		rec := httptest.NewRecorder()
		switch {
		case method == http.MethodGet:
			s.listChannelIdeas(rec, req)
		case method == http.MethodPost && path == "/api/v1/channels/"+channelID+"/ideas":
			s.createChannelIdea(rec, req)
		case method == http.MethodPatch:
			s.updateChannelIdea(rec, req)
		case method == http.MethodPost:
			s.generateChannelIdea(rec, req)
		}
		return rec
	}

	listed := makeRequest(http.MethodGet, "/api/v1/channels/"+channelID+"/ideas", "")
	if listed.Code != http.StatusOK || !bytes.Contains(listed.Body.Bytes(), []byte("idea-123")) {
		t.Fatalf("list ideas returned %d: %s", listed.Code, listed.Body.String())
	}
	created := makeRequest(http.MethodPost, "/api/v1/channels/"+channelID+"/ideas", `{"topic":"Mars","style":"educational"}`)
	if created.Code != http.StatusCreated || createCalls != 1 {
		t.Fatalf("create idea returned %d calls=%d: %s", created.Code, createCalls, created.Body.String())
	}
	updated := makeRequest(http.MethodPatch, "/api/v1/channels/"+channelID+"/ideas/idea-123", `{"topic":"Mars 2"}`)
	if updated.Code != http.StatusOK || updateCalls != 1 {
		t.Fatalf("update idea returned %d calls=%d: %s", updated.Code, updateCalls, updated.Body.String())
	}

	setMaster := func(enabled bool) {
		t.Helper()
		payload, _ := json.Marshal(map[string]bool{"enabled": enabled})
		if _, err := db.Exec(ctx, "UPDATE app_settings SET value=$1::jsonb WHERE key='orchestrator'", string(payload)); err != nil {
			t.Fatalf("set Master Orchestrator: %v", err)
		}
	}
	invalidLength := makeRequest(http.MethodPost, "/api/v1/channels/"+channelID+"/ideas/idea-123/generate", `{"length":"medium"}`)
	if invalidLength.Code != http.StatusBadRequest || generateCalls != 0 {
		t.Fatalf("non-Shorts generation length returned %d and calls=%d: %s", invalidLength.Code, generateCalls, invalidLength.Body.String())
	}
	setMaster(false)
	blocked := makeRequest(http.MethodPost, "/api/v1/channels/"+channelID+"/ideas/idea-123/generate", `{"length":"short"}`)
	if blocked.Code != http.StatusConflict || generateCalls != 0 {
		t.Fatalf("generation while Master OFF returned %d and calls=%d: %s", blocked.Code, generateCalls, blocked.Body.String())
	}
	setMaster(true)
	generated := makeRequest(http.MethodPost, "/api/v1/channels/"+channelID+"/ideas/idea-123/generate", `{"length":"short"}`)
	if generated.Code != http.StatusAccepted || generateCalls != 1 {
		t.Fatalf("generation while Master ON returned %d and calls=%d: %s", generated.Code, generateCalls, generated.Body.String())
	}
	var job jobResponse
	if err := json.Unmarshal(generated.Body.Bytes(), &job); err != nil {
		t.Fatalf("decode generated platform job: %v", err)
	}
	if job.ID == "" || job.Status != "dispatched" || job.Input["engine_job_id"] != "engine-idea-job" ||
		job.Input["engine_workspace_id"] != "idea-workspace" || job.Input["idea_id"] != "idea-123" || job.Input["length"] != "short" {
		t.Fatalf("unexpected generated platform job: %#v", job)
	}
}
