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

func TestChannelAutomationPolicyDefaultsAndValidation(t *testing.T) {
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
		t.Fatalf("clear automation policy fixtures: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs")
	})
	var channelID string
	if err := db.QueryRow(ctx, "INSERT INTO channels (name) VALUES ('Automation Policy Test') RETURNING id::text").Scan(&channelID); err != nil {
		t.Fatalf("create channel: %v", err)
	}
	s := &server{db: db}
	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/channels/"+channelID+"/automation-policy", nil)
	getReq.SetPathValue("id", channelID)
	getRec := httptest.NewRecorder()
	s.getChannelAutomationPolicy(getRec, getReq)
	var defaults channelAutomationPolicy
	if getRec.Code != http.StatusOK || json.Unmarshal(getRec.Body.Bytes(), &defaults) != nil {
		t.Fatalf("get default policy returned %d: %s", getRec.Code, getRec.Body.String())
	}
	if defaults.Enabled || !defaults.AutoResearch || !defaults.AutoGenerate || !defaults.AutoPublish ||
		defaults.PublishPrivacy != "private" || defaults.MaxDailyUploads != 3 || !defaults.RequireFactCheck || defaults.AllowAIGeneratedMedia {
		t.Fatalf("unexpected safe autonomous defaults: %#v", defaults)
	}
	invalidReq := httptest.NewRequest(http.MethodPut, "/api/v1/channels/"+channelID+"/automation-policy",
		bytes.NewBufferString(`{"enabled":true,"auto_research":true,"auto_generate":true,"auto_publish":true,"publish_privacy":"invalid","max_daily_uploads":3,"require_fact_check":true}`))
	invalidReq.SetPathValue("id", channelID)
	invalidRec := httptest.NewRecorder()
	s.updateChannelAutomationPolicy(invalidRec, invalidReq)
	if invalidRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid privacy returned %d: %s", invalidRec.Code, invalidRec.Body.String())
	}
	unsafeReq := httptest.NewRequest(http.MethodPut, "/api/v1/channels/"+channelID+"/automation-policy",
		bytes.NewBufferString(`{"enabled":true,"auto_research":true,"auto_generate":true,"auto_publish":true,"publish_privacy":"private","max_daily_uploads":3,"require_fact_check":false}`))
	unsafeReq.SetPathValue("id", channelID)
	unsafeRec := httptest.NewRecorder()
	s.updateChannelAutomationPolicy(unsafeRec, unsafeReq)
	if unsafeRec.Code != http.StatusBadRequest {
		t.Fatalf("disabling fact-check with auto-publish returned %d: %s", unsafeRec.Code, unsafeRec.Body.String())
	}
	putReq := httptest.NewRequest(http.MethodPut, "/api/v1/channels/"+channelID+"/automation-policy",
		bytes.NewBufferString(`{"enabled":true,"auto_research":true,"auto_generate":true,"auto_publish":true,"publish_privacy":"private","max_daily_uploads":5,"require_fact_check":true,"allow_ai_generated_media":true}`))
	putReq.SetPathValue("id", channelID)
	putRec := httptest.NewRecorder()
	s.updateChannelAutomationPolicy(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("save policy returned %d: %s", putRec.Code, putRec.Body.String())
	}
	var saved channelAutomationPolicy
	if err := json.Unmarshal(putRec.Body.Bytes(), &saved); err != nil { t.Fatalf("decode saved policy: %v", err) }
	if !saved.Enabled || !saved.AutoPublish || saved.PublishPrivacy != "private" || saved.MaxDailyUploads != 5 || !saved.AllowAIGeneratedMedia {
		t.Fatalf("saved policy mismatch: %#v", saved)
	}
	publicReq := httptest.NewRequest(http.MethodPut, "/api/v1/channels/"+channelID+"/automation-policy",
		bytes.NewBufferString(`{"enabled":true,"auto_research":true,"auto_generate":true,"auto_publish":true,"publish_privacy":"public","max_daily_uploads":3,"require_fact_check":true}`))
	publicReq.SetPathValue("id", channelID)
	publicRec := httptest.NewRecorder()
	s.updateChannelAutomationPolicy(publicRec, publicReq)
	if publicRec.Code != http.StatusOK {
		t.Fatalf("public privacy policy returned %d: %s", publicRec.Code, publicRec.Body.String())
	}
	var publicPolicy channelAutomationPolicy
	if err := json.Unmarshal(publicRec.Body.Bytes(), &publicPolicy); err != nil { t.Fatal(err) }
	if publicPolicy.PublishPrivacy != "public" {
		t.Fatalf("public privacy policy saved as %q", publicPolicy.PublishPrivacy)
	}
}
