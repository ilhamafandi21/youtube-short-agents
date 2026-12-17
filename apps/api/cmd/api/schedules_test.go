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

func TestScheduleCRUDAndValidation(t *testing.T) {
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
		t.Fatalf("clear schedule fixtures: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs")
	})

	var channelID string
	if err := db.QueryRow(ctx, `INSERT INTO channels
		(name, status, engine_workspace_id, engine_workspace_status)
		VALUES ('Schedule CRUD Channel','active','schedule-workspace','ready')
		RETURNING id::text`).Scan(&channelID); err != nil {
		t.Fatalf("create channel: %v", err)
	}
	s := &server{db: db}
	call := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		rec := httptest.NewRecorder()
		switch method {
		case http.MethodGet:
			s.listSchedules(rec, req)
		case http.MethodPost:
			s.createSchedule(rec, req)
		case http.MethodPut:
			req.SetPathValue("id", path[len("/api/v1/schedules/"):])
			s.updateSchedule(rec, req)
		case http.MethodDelete:
			req.SetPathValue("id", path[len("/api/v1/schedules/"):])
			s.deleteSchedule(rec, req)
		}
		return rec
	}

	invalid := call(http.MethodPost, "/api/v1/schedules",
		`{"channel_id":"`+channelID+`","interval_minutes":119,"enabled":true,"input":{"topic":"invalid interval"}}`)
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid interval returned %d, want 400: %s", invalid.Code, invalid.Body.String())
	}
	created := call(http.MethodPost, "/api/v1/schedules",
		`{"channel_id":"`+channelID+`","interval_minutes":120,"enabled":true,"input":{"topic":"daily science facts"}}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create returned %d, want 201: %s", created.Code, created.Body.String())
	}
	var schedule scheduleRecord
	if err := json.Unmarshal(created.Body.Bytes(), &schedule); err != nil {
		t.Fatalf("decode created schedule: %v", err)
	}
	if schedule.ID == "" || schedule.IntervalMinutes != 120 || !schedule.Enabled || schedule.ChannelID != channelID || schedule.Input["length"] != "short" {
		t.Fatalf("unexpected created schedule: %#v", schedule)
	}

	listed := call(http.MethodGet, "/api/v1/schedules", "")
	if listed.Code != http.StatusOK {
		t.Fatalf("list returned %d: %s", listed.Code, listed.Body.String())
	}
	var schedules []scheduleRecord
	if err := json.Unmarshal(listed.Body.Bytes(), &schedules); err != nil {
		t.Fatalf("decode schedule list: %v", err)
	}
	if len(schedules) != 1 || schedules[0].ID != schedule.ID {
		t.Fatalf("unexpected schedule list: %#v", schedules)
	}

	updated := call(http.MethodPut, "/api/v1/schedules/"+schedule.ID,
		`{"interval_minutes":240,"enabled":false,"input":{"topic":"updated topic"}}`)
	if updated.Code != http.StatusOK {
		t.Fatalf("update returned %d: %s", updated.Code, updated.Body.String())
	}
	if err := json.Unmarshal(updated.Body.Bytes(), &schedule); err != nil {
		t.Fatalf("decode updated schedule: %v", err)
	}
	if schedule.IntervalMinutes != 240 || schedule.Enabled || schedule.Input["topic"] != "updated topic" || schedule.Input["length"] != "short" {
		t.Fatalf("unexpected updated schedule: %#v", schedule)
	}

	deleted := call(http.MethodDelete, "/api/v1/schedules/"+schedule.ID, "")
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete returned %d, want 204: %s", deleted.Code, deleted.Body.String())
	}
	if _, err := db.Exec(ctx, `INSERT INTO channel_automation_policies
		(channel_id, enabled, auto_research, auto_generate, auto_publish, publish_privacy, max_daily_uploads, require_fact_check)
		VALUES ($1,true,true,true,true,'private',3,true)`, channelID); err != nil {
		t.Fatalf("enable auto research policy: %v", err)
	}
	autoTopic := call(http.MethodPost, "/api/v1/schedules",
		`{"channel_id":"`+channelID+`","interval_minutes":120,"enabled":true,"input":{"length":"short"}}`)
	if autoTopic.Code != http.StatusCreated {
		t.Fatalf("create auto-topic schedule returned %d: %s", autoTopic.Code, autoTopic.Body.String())
	}
	var automatic scheduleRecord
	if err := json.Unmarshal(autoTopic.Body.Bytes(), &automatic); err != nil { t.Fatal(err) }
	if automatic.Input["topic"] != nil || automatic.Input["length"] != "short" {
		t.Fatalf("auto-topic schedule should leave topic to research agent: %#v", automatic.Input)
	}
}
