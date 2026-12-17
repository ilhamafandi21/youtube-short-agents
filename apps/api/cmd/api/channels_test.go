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

func TestChannelRegistryCRUD(t *testing.T) {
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
	if _, err := db.Exec(ctx, "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels"); err != nil {
		t.Fatalf("clear channels: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels") })

	s := &server{db: db}
	create := httptest.NewRecorder()
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/channels", bytes.NewBufferString(
		`{"name":"Channel Edukasi","youtube_channel_id":"UC-test-001","niche":"education"}`))
	s.createChannel(create, createReq)
	if create.Code != http.StatusCreated {
		t.Fatalf("create returned %d: %s", create.Code, create.Body.String())
	}
	var channel channelRecord
	if err := json.Unmarshal(create.Body.Bytes(), &channel); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if channel.ID == "" || channel.Status != "draft" || channel.Language != "id" || channel.Timezone != "Asia/Jakarta" || channel.EngineWorkspaceStatus != "not_configured" {
		t.Fatalf("unexpected channel defaults: %#v", channel)
	}

	update := httptest.NewRecorder()
	updateReq := httptest.NewRequest(http.MethodPut, "/api/v1/channels/"+channel.ID, bytes.NewBufferString(
		`{"name":"Channel Edukasi Indonesia","youtube_channel_id":"UC-test-001","niche":"science","language":"id","timezone":"Asia/Jakarta","status":"active"}`))
	updateReq.SetPathValue("id", channel.ID)
	s.updateChannel(update, updateReq)
	if update.Code != http.StatusOK {
		t.Fatalf("update returned %d: %s", update.Code, update.Body.String())
	}
	if err := json.Unmarshal(update.Body.Bytes(), &channel); err != nil {
		t.Fatalf("decode update response: %v", err)
	}
	if channel.Name != "Channel Edukasi Indonesia" || channel.Niche != "science" || channel.Status != "active" {
		t.Fatalf("unexpected updated channel: %#v", channel)
	}

	list := httptest.NewRecorder()
	s.listChannels(list, httptest.NewRequest(http.MethodGet, "/api/v1/channels", nil))
	if list.Code != http.StatusOK {
		t.Fatalf("list returned %d: %s", list.Code, list.Body.String())
	}
	var channels []channelRecord
	if err := json.Unmarshal(list.Body.Bytes(), &channels); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if len(channels) != 1 || channels[0].ID != channel.ID {
		t.Fatalf("unexpected channel list: %#v", channels)
	}

	engineServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/workspaces" {
			t.Fatalf("unexpected engine request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "engine-secret" {
			t.Fatal("engine API key missing")
		}
		_, _ = w.Write([]byte(`{"success":true,"result":{"id":"channel-science"}}`))
	}))
	defer engineServer.Close()
	s.engine = newEngineClient(engineServer.URL, "engine-secret")
	retryProvision := httptest.NewRecorder()
	retryReq := httptest.NewRequest(http.MethodPost, "/api/v1/channels/"+channel.ID+"/provision", nil)
	retryReq.SetPathValue("id", channel.ID)
	s.provisionChannel(retryProvision, retryReq)
	if retryProvision.Code != http.StatusOK {
		t.Fatalf("retry provision returned %d: %s", retryProvision.Code, retryProvision.Body.String())
	}
	if err := json.Unmarshal(retryProvision.Body.Bytes(), &channel); err != nil {
		t.Fatalf("decode provision response: %v", err)
	}
	if channel.EngineWorkspaceID != "channel-science" || channel.EngineWorkspaceStatus != "ready" {
		t.Fatalf("existing channel workspace was not provisioned: %#v", channel)
	}
	provisioned := httptest.NewRecorder()
	provisionReq := httptest.NewRequest(http.MethodPost, "/api/v1/channels", bytes.NewBufferString(
		`{"name":"Science Channel","niche":"science"}`))
	s.createChannel(provisioned, provisionReq)
	if provisioned.Code != http.StatusCreated {
		t.Fatalf("provisioned channel create returned %d: %s", provisioned.Code, provisioned.Body.String())
	}
	var provisionedChannel channelRecord
	if err := json.Unmarshal(provisioned.Body.Bytes(), &provisionedChannel); err != nil {
		t.Fatalf("decode provisioned channel: %v", err)
	}
	if provisionedChannel.EngineWorkspaceID != "channel-science" || provisionedChannel.EngineWorkspaceStatus != "ready" {
		t.Fatalf("engine workspace was not recorded: %#v", provisionedChannel)
	}
}
