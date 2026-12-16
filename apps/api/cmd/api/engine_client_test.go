package main

import (
	"context"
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
		_, _ = w.Write([]byte(`{"id":"engine-job-123","status":"running","stage":"rendering","progress":42,"title":"Demo","error":null}`))
	}))
	defer server.Close()

	client := newEngineClient(server.URL, "test-secret")
	got, err := client.getStatus(context.Background(), jobID)
	if err != nil {
		t.Fatalf("getStatus() error = %v", err)
	}
	if got.Status != "running" || got.Stage != "rendering" || got.Progress == nil || *got.Progress != 42 || got.Title != "Demo" {
		t.Fatalf("unexpected status payload: %#v", got)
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
