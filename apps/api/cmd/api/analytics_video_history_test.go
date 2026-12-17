package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

const realVideoAnalyticsFixture = `{"success":true,"result":{"totalVideos":1,"topPerformers":[{
	"videoId":"video-123",
	"videoDetails":{"title":"Short topic A","publishedAt":"2026-12-01T00:00:00Z","statistics":{"viewCount":9876,"likeCount":321,"commentCount":12}},
	"analytics":{"simulated":false,"period":{"startDate":"2026-11-17","endDate":"2026-12-16"},"views":{"totalViews":9876,"totalImpressions":12000,"averageCTR":5.5},"watchTime":{"totalWatchTime":456.7,"averageViewDuration":31.2,"averageViewPercentage":68.4},"engagement":{"engagementRate":3.37},"outcomes":{"subscribersGained":18,"subscribersLost":2,"netSubscribers":16}},
	"performance":{"score":82.5},"analyzedAt":"2026-12-17T10:00:00Z"
}],"insights":["Topic A is outperforming"]}}`

func TestNormalizeVideoAnalyticsPayload(t *testing.T) {
	items, err := normalizeVideoAnalyticsPayload([]byte(realVideoAnalyticsFixture))
	if err != nil { t.Fatalf("normalize valid payload: %v", err) }
	if len(items) != 1 || items[0].VideoID != "video-123" || items[0].Analytics.Views.TotalViews == nil || *items[0].Analytics.Views.TotalViews != 9876 {
		t.Fatalf("unexpected normalized records: %#v", items)
	}
	simulated := strings.Replace(realVideoAnalyticsFixture, `"simulated":false`, `"simulated":true`, 1)
	items, err = normalizeVideoAnalyticsPayload([]byte(simulated))
	if err != nil || len(items) != 0 { t.Fatalf("simulated data should be excluded, items=%d err=%v", len(items), err) }
	missingWindow := strings.Replace(realVideoAnalyticsFixture, `"period":{"startDate":"2026-11-17","endDate":"2026-12-16"}`, `"period":{}`, 1)
	items, err = normalizeVideoAnalyticsPayload([]byte(missingWindow))
	if err != nil || len(items) != 0 { t.Fatalf("records without reporting window should be excluded, items=%d err=%v", len(items), err) }
}

func TestPersistAndReadVideoAnalyticsHistory(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" { t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test") }
	ctx := context.Background()
	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil { t.Fatalf("connect test database: %v", err) }
	defer db.Close()
	if err := migrate(ctx, db); err != nil { t.Fatalf("migrate test database: %v", err) }
	if _, err := db.Exec(ctx, "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs"); err != nil {
		t.Fatalf("clear fixtures: %v", err)
	}
	t.Cleanup(func(){ _, _ = db.Exec(context.Background(), "TRUNCATE TABLE adaptive_cadence_adjustments, channel_automation_policies, video_analytics_snapshots, channel_analytics_snapshots, schedules, oauth_states, channels, jobs") })
	var channelA, channelB string
	for _, target := range []*string{&channelA,&channelB} {
		if err := db.QueryRow(ctx, "INSERT INTO channels (name) VALUES ('Video history test') RETURNING id::text").Scan(target); err != nil {
			t.Fatalf("create channel: %v", err)
		}
	}
	s := &server{db:db}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if err := s.storeVideoAnalyticsSnapshots(req, channelA, []byte(realVideoAnalyticsFixture)); err != nil { t.Fatalf("store snapshot: %v", err) }
	if err := s.storeVideoAnalyticsSnapshots(req, channelA, []byte(realVideoAnalyticsFixture)); err != nil { t.Fatalf("idempotent upsert: %v", err) }
	var count int
	if err := db.QueryRow(ctx, "SELECT COUNT(*) FROM video_analytics_snapshots WHERE channel_id=$1", channelA).Scan(&count); err != nil { t.Fatal(err) }
	if count != 1 { t.Fatalf("upsert produced %d rows, want 1", count) }

	historyReq := httptest.NewRequest(http.MethodGet, "/?limit=10&from=2026-11-01&to=2026-12-31", nil)
	historyReq.SetPathValue("id", channelA)
	historyRec := httptest.NewRecorder()
	s.getChannelVideoAnalyticsHistory(historyRec, historyReq)
	if historyRec.Code != http.StatusOK || !strings.Contains(historyRec.Body.String(), `"video_id":"video-123"`) || !strings.Contains(historyRec.Body.String(), `"total":1`) {
		t.Fatalf("history response %d: %s", historyRec.Code, historyRec.Body.String())
	}
	otherReq := httptest.NewRequest(http.MethodGet, "/", nil)
	otherReq.SetPathValue("id", channelB)
	otherRec := httptest.NewRecorder()
	s.getChannelVideoAnalyticsHistory(otherRec, otherReq)
	if otherRec.Code != http.StatusOK || !strings.Contains(otherRec.Body.String(), `"total":0`) {
		t.Fatalf("channel isolation response %d: %s", otherRec.Code, otherRec.Body.String())
	}
	invalidReq := httptest.NewRequest(http.MethodGet, "/?limit=101", nil)
	invalidReq.SetPathValue("id", channelA)
	invalidRec := httptest.NewRecorder()
	s.getChannelVideoAnalyticsHistory(invalidRec, invalidReq)
	if invalidRec.Code != http.StatusBadRequest { t.Fatalf("invalid limit status=%d", invalidRec.Code) }
	oneSidedRangeReq := httptest.NewRequest(http.MethodGet, "/?from=2026-11-01", nil)
	oneSidedRangeReq.SetPathValue("id", channelA)
	oneSidedRangeRec := httptest.NewRecorder()
	s.getChannelVideoAnalyticsHistory(oneSidedRangeRec, oneSidedRangeReq)
	if oneSidedRangeRec.Code != http.StatusBadRequest {
		t.Fatalf("one-sided date range status=%d, want 400", oneSidedRangeRec.Code)
	}
}
