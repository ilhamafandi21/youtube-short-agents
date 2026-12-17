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

func TestHumanApprovalRequiredBeforePrivatePublish(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL publishing integration test")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil { t.Fatalf("connect test database: %v", err) }
	defer db.Close()
	if err := migrate(ctx, db); err != nil { t.Fatalf("migrate test database: %v", err) }
	if _, err := db.Exec(ctx, "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, jobs, channels"); err != nil {
		t.Fatalf("clear publishing test data: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, jobs, channels") })

	var channelID, jobID string
	if err := db.QueryRow(ctx, "INSERT INTO channels (name,status,youtube_channel_id,engine_workspace_id,engine_workspace_status) VALUES ($1,$2,$3,$4,$5) RETURNING id::text",
		"Test Channel", "active", "UC-test-channel", "test-workspace", "ready").Scan(&channelID); err != nil {
		t.Fatalf("create test channel: %v", err)
	}
	input := map[string]any{
		"channel_id": channelID,
		"engine_workspace_id": "test-workspace",
		"engine_job_id": "engine-job-test",
		"production_id": "production-test",
	}
	rawInput, _ := json.Marshal(input)
	if err := db.QueryRow(ctx, "INSERT INTO jobs (kind,status,input) VALUES ('production','succeeded',$1::jsonb) RETURNING id::text", string(rawInput)).Scan(&jobID); err != nil {
		t.Fatalf("create completed production job: %v", err)
	}

	if _, err := db.Exec(ctx, "UPDATE app_settings SET value='{\"enabled\":true}'::jsonb WHERE key='orchestrator'"); err != nil {
		t.Fatalf("enable Master Orchestrator for publishing test: %v", err)
	}

	var contentCalls, approvalCalls, publishCalls int
	engineServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "engine-secret" || r.Header.Get("x-workspace-id") != "test-workspace" {
			t.Errorf("workspace authentication headers missing for %s %s", r.Method, r.URL.Path)
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/content/production-test":
			contentCalls++
			_, _ = w.Write([]byte(`{"id":"production-test","review_status":"needs_review","editorData":{"title":"Test Short"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/content/production-test/approve":
			approvalCalls++
			_, _ = w.Write([]byte(`{"success":true,"result":{"review_status":"approved"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/publish/production-test":
			publishCalls++
			_, _ = w.Write([]byte(`{"success":true,"result":{"videoId":"youtube-video-test"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer engineServer.Close()
	s := &server{db: db, engine: newEngineClient(engineServer.URL, "engine-secret")}

	contentReq := httptest.NewRequest(http.MethodGet, "/api/v1/jobs/"+jobID+"/content", nil)
	contentReq.SetPathValue("id", jobID)
	contentRec := httptest.NewRecorder()
	s.getJobContent(contentRec, contentReq)
	if contentRec.Code != http.StatusOK || !bytes.Contains(contentRec.Body.Bytes(), []byte("Test Short")) || contentCalls != 1 {
		t.Fatalf("content review returned %d: %s", contentRec.Code, contentRec.Body.String())
	}

	publishReq := httptest.NewRequest(http.MethodPost, "/api/v1/jobs/"+jobID+"/publish", bytes.NewBufferString("{}"))
	publishReq.SetPathValue("id", jobID)
	publishRec := httptest.NewRecorder()
	s.publishJob(publishRec, publishReq)
	if publishRec.Code != http.StatusConflict || publishCalls != 0 {
		t.Fatalf("publish before approval returned %d, engine calls=%d; want 409 and 0", publishRec.Code, publishCalls)
	}

	approveReq := httptest.NewRequest(http.MethodPost, "/api/v1/jobs/"+jobID+"/approve", bytes.NewBufferString(`{"notes":"reviewed by operator"}`))
	approveReq.SetPathValue("id", jobID)
	approveRec := httptest.NewRecorder()
	s.approveJob(approveRec, approveReq)
	if approveRec.Code != http.StatusOK || approvalCalls != 1 {
		t.Fatalf("approval returned %d, engine calls=%d: %s", approveRec.Code, approvalCalls, approveRec.Body.String())
	}

	if _, err := db.Exec(ctx, "UPDATE app_settings SET value='{\"enabled\":false}'::jsonb WHERE key='orchestrator'"); err != nil {
		t.Fatalf("disable Master Orchestrator: %v", err)
	}
	publishReq = httptest.NewRequest(http.MethodPost, "/api/v1/jobs/"+jobID+"/publish", bytes.NewBufferString("{}"))
	publishReq.SetPathValue("id", jobID)
	publishRec = httptest.NewRecorder()
	s.publishJob(publishRec, publishReq)
	if publishRec.Code != http.StatusConflict || publishCalls != 0 {
		t.Fatalf("publish while Master OFF returned %d, engine calls=%d; want 409 and 0", publishRec.Code, publishCalls)
	}

	if _, err := db.Exec(ctx, "UPDATE app_settings SET value='{\"enabled\":true}'::jsonb WHERE key='orchestrator'"); err != nil {
		t.Fatalf("re-enable Master Orchestrator: %v", err)
	}
	publishReq = httptest.NewRequest(http.MethodPost, "/api/v1/jobs/"+jobID+"/publish", bytes.NewBufferString("{}"))
	publishReq.SetPathValue("id", jobID)
	publishRec = httptest.NewRecorder()
	s.publishJob(publishRec, publishReq)
	if publishRec.Code != http.StatusOK || publishCalls != 1 {
		t.Fatalf("private publish returned %d, engine calls=%d: %s", publishRec.Code, publishCalls, publishRec.Body.String())
	}
	var stored []byte
	if err := db.QueryRow(ctx, "SELECT input FROM jobs WHERE id=$1", jobID).Scan(&stored); err != nil { t.Fatal(err) }
	var metadata map[string]any
	if err := json.Unmarshal(stored, &metadata); err != nil { t.Fatal(err) }
	if metadata["platform_approved"] != true || metadata["published"] != true || metadata["published_privacy"] != "private" || metadata["publish_state"] != "published" {
		t.Fatalf("approval/private publish metadata missing: %#v", metadata)
	}
	repeatReq := httptest.NewRequest(http.MethodPost, "/api/v1/jobs/"+jobID+"/publish", bytes.NewBufferString("{}"))
	repeatReq.SetPathValue("id", jobID)
	repeatRec := httptest.NewRecorder()
	s.publishJob(repeatRec, repeatReq)
	if repeatRec.Code != http.StatusConflict || publishCalls != 1 {
		t.Fatalf("duplicate publish returned %d, engine calls=%d; want 409 and exactly one upload", repeatRec.Code, publishCalls)
	}
}
