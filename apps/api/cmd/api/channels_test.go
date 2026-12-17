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
	if _, err := db.Exec(ctx, "TRUNCATE TABLE channels"); err != nil {
		t.Fatalf("clear channels: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), "TRUNCATE TABLE channels") })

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
	if channel.ID == "" || channel.Status != "draft" || channel.Language != "id" || channel.Timezone != "Asia/Jakarta" {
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
}
