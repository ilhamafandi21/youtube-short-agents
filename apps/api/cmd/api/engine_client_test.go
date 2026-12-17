package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEngineClientGetStatus(t *testing.T) {
	const jobID = "engine-job-123"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/api/jobs/"+jobID {
			t.Fatalf("path = %s, want /api/jobs/%s", r.URL.Path, jobID)
		}
		if got := r.Header.Get("x-api-key"); got != "test-secret" {
			t.Fatalf("x-api-key = %q, want test-secret", got)
		}
		if got := r.Header.Get("x-workspace-id"); got != "default" {
			t.Fatalf("x-workspace-id = %q, want default", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"engine-job-123","status":"running","stage":"rendering","progress":42,"title":"Demo","error":null,"cancelRequested":true,"production_id":"production-789"}`))
	}))
	defer server.Close()

	client := newEngineClient(server.URL, "test-secret")
	got, err := client.getStatus(context.Background(), jobID, "default")
	if err != nil {
		t.Fatalf("getStatus() error = %v", err)
	}
	if got.Status != "running" || got.Stage != "rendering" || got.Progress == nil || *got.Progress != 42 || got.Title != "Demo" {
		t.Fatalf("unexpected status payload: %#v", got)
	}
	if !got.CancelRequested || got.ProductionID != "production-789" {
		t.Fatalf("cancel/production fields not decoded from upstream response: %#v", got)
	}
}

func TestPlatformJobStatus(t *testing.T) {
	tests := []struct {
		engine string
		want   string
		ok     bool
	}{
		{"queued", "queued", true},
		{"running", "running", true},
		{"completed", "succeeded", true},
		{"failed", "failed", true},
		{"interrupted", "interrupted", true},
		{"cancelled", "cancelled", true},
		{"unknown-new-upstream-state", "", false},
	}
	for _, test := range tests {
		got, ok := platformJobStatus(test.engine)
		if got != test.want || ok != test.ok {
			t.Errorf("platformJobStatus(%q) = (%q, %v), want (%q, %v)", test.engine, got, ok, test.want, test.ok)
		}
	}
}

func TestEngineClientJobActions(t *testing.T) {
	seen := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "test-secret" || r.Header.Get("x-workspace-id") != "default" {
			t.Errorf("missing engine authentication/workspace headers")
		}
		if r.Method != http.MethodPost { t.Errorf("method = %s, want POST", r.Method) }
		if r.URL.Path == "/api/jobs/job-1/resume" {
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil { t.Errorf("decode resume body: %v", err) }
			if body["stage"] != "script" { t.Errorf("resume stage = %q, want script", body["stage"]) }
			seen["resume"] = true
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"success":true,"result":{"status":"queued"}}`))
			return
		}
		if r.URL.Path == "/api/jobs/job-1/cancel" {
			seen["cancel"] = true
			_, _ = w.Write([]byte(`{"success":true,"result":{"cancelRequested":true}}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	client := newEngineClient(server.URL, "test-secret")
	if err := client.resume(context.Background(), "job-1", "script", "default"); err != nil { t.Fatalf("resume() error = %v", err) }
	if err := client.cancel(context.Background(), "job-1", "stop", "default"); err != nil { t.Fatalf("cancel() error = %v", err) }
	if !seen["resume"] || !seen["cancel"] { t.Fatalf("actions not received: %#v", seen) }
}


func TestPlatformJobStatusCancelRequested(t *testing.T) {
	for _, engineStatus := range []string{"queued", "running"} {
		got, ok := platformJobStatus(engineStatus, true)
		if !ok || got != "cancelling" {
			t.Errorf("platformJobStatus(%q, true) = (%q, %v), want (cancelling, true)", engineStatus, got, ok)
		}
	}
}

func TestEngineClientDownloadVideo(t *testing.T) {
	const productionID = "production-123"
	const video = "test-mp4-bytes"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/content/"+productionID+"/asset/video" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "test-secret" || r.Header.Get("x-workspace-id") != "default" {
			t.Fatalf("missing engine authentication/workspace headers")
		}
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write([]byte(video))
	}))
	defer server.Close()

	client := newEngineClient(server.URL, "test-secret")
	var destination bytes.Buffer
	size, contentType, err := client.downloadVideo(context.Background(), productionID, "default", &destination)
	if err != nil { t.Fatalf("downloadVideo() error = %v", err) }
	if size != int64(len(video)) || contentType != "video/mp4" || destination.String() != video {
		t.Fatalf("unexpected download: size=%d type=%q body=%q", size, contentType, destination.String())
	}
}

func TestEngineClientUsesSelectedWorkspace(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("x-workspace-id"); got != "channel-science" {
			t.Fatalf("x-workspace-id = %q, want channel-science", got)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil { t.Fatalf("decode production request: %v", err) }
		if body["length"] != "short" { t.Fatalf("default production length = %v, want short", body["length"]) }
		_, _ = w.Write([]byte(`{"success":true,"result":{"jobId":"job-channel"}}`))
	}))
	defer server.Close()
	client := newEngineClient(server.URL, "test-secret")
	jobID, err := client.submit(context.Background(), map[string]any{"topic":"Black holes"}, "channel-science")
	if err != nil { t.Fatalf("submit() error = %v", err) }
	if jobID != "job-channel" { t.Fatalf("job ID = %q, want job-channel", jobID) }
}

func TestEngineClientCreateWorkspace(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/workspaces" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "test-secret" { t.Fatal("missing API key") }
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil { t.Fatal(err) }
		if body["isolatedCredentials"] != true || body["approvalRequired"] != false || body["automationPaused"] != true {
			t.Fatalf("workspace autonomous approval defaults missing: %#v", body)
		}
		credentials := body["credentials"].(map[string]any)
		aiProvider := credentials["aiProvider"].(map[string]any)
		if aiProvider["provider"] != "ollama" || aiProvider["model"] != "qwen3:4b" {
			t.Fatalf("isolated workspace local model config missing: %#v", aiProvider)
		}
		localTTS := credentials["localTts"].(map[string]any)
		if localTTS["baseURL"] != "http://tts:8880/v1" || localTTS["voice"] != "af_heart" || localTTS["model"] != "kokoro" {
			t.Fatalf("isolated workspace local TTS config missing: %#v", localTTS)
		}
		_, _ = w.Write([]byte(`{"success":true,"result":{"id":"science-channel"}}`))
	}))
	defer server.Close()
	client := newEngineClient(server.URL, "test-secret")
	id, err := client.createWorkspace(context.Background(), "Science Channel", "Asia/Jakarta", "", "", "http://tts:8880/v1", "af_heart", "kokoro")
	if err != nil { t.Fatalf("createWorkspace() error = %v", err) }
	if id != "science-channel" { t.Fatalf("workspace ID = %q", id) }
}

func TestEngineClientStoresWorkspaceOAuthData(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodPut || r.Header.Get("x-api-key") != "test-secret" ||
			r.Header.Get("x-workspace-id") != "channel-science" {
			t.Fatalf("unexpected workspace request: %s %s", r.Method, r.URL.Path)
		}
		switch r.URL.Path {
		case "/api/workspaces/channel-science/credentials":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil { t.Fatal(err) }
			youtube := body["youtube"].(map[string]any)
			if youtube["client_id"] != "client-id" || youtube["client_secret"] != "client-secret" {
				t.Fatalf("YouTube client credentials missing: %#v", youtube)
			}
			aiProvider := body["aiProvider"].(map[string]any)
			if aiProvider["provider"] != "ollama" || aiProvider["model"] != "qwen3:4b" {
				t.Fatalf("local AI provider missing from OAuth workspace update: %#v", aiProvider)
			}
			localTTS := body["localTts"].(map[string]any)
			if localTTS["baseURL"] != "http://tts:8880/v1" {
				t.Fatalf("local TTS provider missing from OAuth workspace update: %#v", localTTS)
			}
		case "/api/workspaces/channel-science/tokens":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil { t.Fatal(err) }
			youtube := body["youtube"].(map[string]any)
			if youtube["refresh_token"] != "refresh-secret" {
				t.Fatalf("refresh token missing: %#v", youtube)
			}
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"success":true,"result":{"youtubeAuthenticated":true}}`))
	}))
	defer server.Close()
	client := newEngineClient(server.URL, "test-secret")
	ctx := context.Background()
	if err := client.configureWorkspaceYouTube(ctx, "channel-science", "client-id", "client-secret", "http://localhost/callback", "", "", "http://tts:8880/v1", "af_heart", "kokoro"); err != nil {
		t.Fatalf("configureWorkspaceYouTube() error = %v", err)
	}
	if err := client.saveWorkspaceYouTubeTokens(ctx, "channel-science", map[string]any{
		"access_token":"access-secret", "refresh_token":"refresh-secret", "scope":"youtube.upload",
	}); err != nil {
		t.Fatalf("saveWorkspaceYouTubeTokens() error = %v", err)
	}
	if calls != 2 { t.Fatalf("workspace OAuth calls = %d, want 2", calls) }
}

func TestEngineClientReviewAndPublishUseWorkspace(t *testing.T) {
	var approveCalls, publishCalls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "test-secret" || r.Header.Get("x-workspace-id") != "channel-science" {
			t.Fatalf("workspace headers missing for %s %s", r.Method, r.URL.Path)
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/content/production-123":
			_, _ = w.Write([]byte(`{"id":"production-123","review_status":"needs_review"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/content/production-123/approve":
			approveCalls++
			_, _ = w.Write([]byte(`{"success":true,"result":{"review_status":"approved"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/publish/production-123":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil { t.Fatalf("decode publish body: %v", err) }
			if body["privacyStatus"] != "public" { t.Fatalf("publish privacy = %q, want public", body["privacyStatus"]) }
			publishCalls++
			_, _ = w.Write([]byte(`{"success":true,"result":{"videoId":"youtube-video-123"}}`))
		default:
			t.Fatalf("unexpected engine route: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()
	client := newEngineClient(server.URL, "test-secret")
	ctx := context.Background()
	if _, err := client.getContent(ctx, "production-123", "channel-science"); err != nil {
		t.Fatalf("getContent() error = %v", err)
	}
	approved, err := client.approveContent(ctx, "production-123", "channel-science", "reviewed")
	if err != nil || checkEngineSuccess(approved) != nil {
		t.Fatalf("approveContent() error = %v", err)
	}
	published, err := client.publishContent(ctx, "production-123", "channel-science", "public")
	if err != nil || checkEngineSuccess(published) != nil {
		t.Fatalf("publishContent() error = %v", err)
	}
	if approveCalls != 1 || publishCalls != 1 {
		t.Fatalf("approve/publish calls = %d/%d, want 1/1", approveCalls, publishCalls)
	}
}

func TestEngineClientUpdatesWorkspaceAutomationPolicy(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/api/workspaces/channel-science/automation-policy" {
			t.Fatalf("unexpected workspace policy request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "test-secret" || r.Header.Get("x-workspace-id") != "channel-science" {
			t.Fatal("missing engine authentication/workspace headers")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil { t.Fatal(err) }
		if body["approvalRequired"] != false || body["privacyStatus"] != "public" || body["allowAIGeneratedMedia"] != true || body["allowAutonomousLearning"] != true { t.Fatalf("unexpected workspace automation policy: %#v", body) }
		_, _ = w.Write([]byte(`{"success":true,"result":{"approvalRequired":false}}`))
	}))
	defer server.Close()
	client := newEngineClient(server.URL, "test-secret")
	if err := client.updateWorkspaceAutomationPolicy(context.Background(), "channel-science", false, "public", true, true); err != nil {
		t.Fatalf("updateWorkspaceAutomationPolicy() error = %v", err)
	}
}


func TestEngineClientRefreshesWorkspaceVideoLearning(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/retention/video-learning-123/refresh" {
			t.Fatalf("unexpected learning refresh request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "test-secret" || r.Header.Get("x-workspace-id") != "channel-science" {
			t.Fatal("missing engine authentication/workspace headers")
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil { t.Fatal(err) }
		if body["measurementWindow"] != "7d" { t.Fatalf("measurement window = %q, want 7d", body["measurementWindow"]) }
		_, _ = w.Write([]byte(`{"success":true,"result":{"measured":true},"learning":{"confidence":"high"},"analytics":{"simulated":false}}`))
	}))
	defer server.Close()
	client := newEngineClient(server.URL, "test-secret")
	if err := client.refreshWorkspaceVideoLearning(context.Background(), "channel-science", "video-learning-123"); err != nil {
		t.Fatalf("refreshWorkspaceVideoLearning() error = %v", err)
	}
}


func TestEngineClientRejectsSimulatedWorkspaceLearning(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"learning":{"confidence":"unverified"},"analytics":{"simulated":true}}`))
	}))
	defer server.Close()
	client := newEngineClient(server.URL, "test-secret")
	if err := client.refreshWorkspaceVideoLearning(context.Background(), "channel-science", "video-simulated"); err == nil {
		t.Fatal("refreshWorkspaceVideoLearning() accepted simulated analytics")
	}
}
