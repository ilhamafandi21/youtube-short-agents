package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPerChannelYouTubeOAuthFlow(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL OAuth integration test")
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
	if _, err := db.Exec(ctx, "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels"); err != nil {
		t.Fatalf("clear OAuth test data: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels") })

	var channelID string
	if err := db.QueryRow(ctx, "INSERT INTO channels (name, status, engine_workspace_id, engine_workspace_status) VALUES ($1,$2,$3,$4) RETURNING id::text",
		"Science Channel", "draft", "science-workspace", "ready").Scan(&channelID); err != nil {
		t.Fatalf("create OAuth test channel: %v", err)
	}

	var credentialCalls, tokenCalls int
	engineServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.Header.Get("x-api-key") != "engine-secret" ||
			r.Header.Get("x-workspace-id") != "science-workspace" {
			t.Fatalf("unexpected engine OAuth request: %s %s", r.Method, r.URL.Path)
		}
		switch r.URL.Path {
		case "/api/workspaces/science-workspace/credentials":
			credentialCalls++
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil { t.Fatal(err) }
			youtube := body["youtube"].(map[string]any)
			if youtube["client_id"] != "google-client" || youtube["client_secret"] != "google-secret" {
				t.Fatalf("OAuth client credentials missing: %#v", youtube)
			}
		case "/api/workspaces/science-workspace/tokens":
			tokenCalls++
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil { t.Fatal(err) }
			youtube := body["youtube"].(map[string]any)
			if youtube["refresh_token"] != "refresh-test" || youtube["access_token"] != "access-test" {
				t.Fatalf("OAuth tokens missing: %#v", youtube)
			}
		default:
			t.Fatalf("unexpected engine OAuth path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"success":true,"result":{"youtubeAuthenticated":true}}`))
	}))
	defer engineServer.Close()

	googleServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			if err := r.ParseForm(); err != nil { t.Fatal(err) }
			if r.Form.Get("grant_type") != "authorization_code" || r.Form.Get("code") != "test-code" ||
				r.Form.Get("client_id") != "google-client" || r.Form.Get("client_secret") != "google-secret" {
				t.Fatalf("unexpected Google token exchange form: %#v", r.Form)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"access-test","refresh_token":"refresh-test","token_type":"Bearer","scope":"https://www.googleapis.com/auth/youtube.upload https://www.googleapis.com/auth/youtube.readonly https://www.googleapis.com/auth/yt-analytics.readonly","expires_in":3600}`))
		case "/youtube/v3/channels":
			if r.Header.Get("Authorization") != "Bearer access-test" || r.URL.Query().Get("mine") != "true" {
				t.Fatalf("unexpected YouTube channel verification request")
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"items":[{"id":"UC-linked-test","snippet":{"title":"Science Channel"}}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer googleServer.Close()

	s := &server{
		db: db,
		engine: newEngineClient(engineServer.URL, "engine-secret"),
		oauthClientID: "google-client",
		oauthClientSecret: "google-secret",
		oauthRedirectURL: "http://localhost:3000/api/v1/oauth/google/callback",
		oauthHTTPClient: googleServer.Client(),
		googleTokenURL: googleServer.URL + "/token",
		googleChannelsURL: googleServer.URL + "/youtube/v3/channels",
	}
	startReq := httptest.NewRequest(http.MethodPost, "/api/v1/channels/"+channelID+"/oauth/start", nil)
	startReq.SetPathValue("id", channelID)
	startRec := httptest.NewRecorder()
	s.startYouTubeOAuth(startRec, startReq)
	if startRec.Code != http.StatusOK {
		t.Fatalf("OAuth start returned %d: %s", startRec.Code, startRec.Body.String())
	}
	var startResponse struct {
		AuthorizationURL string `json:"authorization_url"`
	}
	if err := json.Unmarshal(startRec.Body.Bytes(), &startResponse); err != nil {
		t.Fatalf("decode OAuth start response: %v", err)
	}
	authorizationURL, err := url.Parse(startResponse.AuthorizationURL)
	if err != nil { t.Fatalf("parse authorization URL: %v", err) }
	state := authorizationURL.Query().Get("state")
	if state == "" || authorizationURL.Query().Get("access_type") != "offline" ||
		authorizationURL.Query().Get("prompt") != "consent" ||
		!strings.Contains(authorizationURL.Query().Get("scope"), "youtube.upload") || !strings.Contains(authorizationURL.Query().Get("scope"), "yt-analytics.readonly") {
		t.Fatalf("OAuth URL missing required state/offline/upload scope: %s", startResponse.AuthorizationURL)
	}

	callbackURL := "/api/v1/oauth/google/callback?code=test-code&state=" + url.QueryEscape(state)
	callbackReq := httptest.NewRequest(http.MethodGet, callbackURL, nil)
	callbackRec := httptest.NewRecorder()
	s.googleOAuthCallback(callbackRec, callbackReq)
	if callbackRec.Code != http.StatusOK || !strings.Contains(callbackRec.Body.String(), "YouTube channel connected") {
		t.Fatalf("OAuth callback returned %d: %s", callbackRec.Code, callbackRec.Body.String())
	}
	if credentialCalls != 1 || tokenCalls != 1 {
		t.Fatalf("engine credential/token writes = %d/%d, want 1/1", credentialCalls, tokenCalls)
	}
	var linkedChannelID string
	if err := db.QueryRow(ctx, "SELECT youtube_channel_id FROM channels WHERE id=$1", channelID).Scan(&linkedChannelID); err != nil {
		t.Fatal(err)
	}
	if linkedChannelID != "UC-linked-test" {
		t.Fatalf("linked YouTube channel ID = %q, want UC-linked-test", linkedChannelID)
	}

	replayReq := httptest.NewRequest(http.MethodGet, callbackURL, nil)
	replayRec := httptest.NewRecorder()
	s.googleOAuthCallback(replayRec, replayReq)
	if replayRec.Code != http.StatusBadRequest {
		t.Fatalf("OAuth state replay returned %d, want 400", replayRec.Code)
	}
}
