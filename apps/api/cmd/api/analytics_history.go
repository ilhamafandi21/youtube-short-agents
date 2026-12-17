package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type analyticsSnapshotResponse struct {
	ID string `json:"id"`
	ChannelID string `json:"channel_id"`
	CapturedAt string `json:"captured_at"`
	ChannelViews *int64 `json:"channel_views"`
	Subscribers *int64 `json:"subscribers"`
	SubscribersHidden bool `json:"subscribers_hidden"`
	VideoCount *int64 `json:"video_count"`
	RecentViews *int64 `json:"recent_views"`
	WatchHours *float64 `json:"watch_hours"`
	SubscribersGained *int64 `json:"subscribers_gained"`
	SubscribersLost *int64 `json:"subscribers_lost"`
	NetSubscribers *int64 `json:"net_subscribers"`
	RecentAvailable bool `json:"recent_available"`
	RecentReason string `json:"recent_reason,omitempty"`
}

func (s *server) storeChannelAnalyticsSnapshot(r *http.Request, channelID string, raw json.RawMessage) error {
	var payload struct {
		Success bool `json:"success"`
		Result struct {
			FetchedAt string `json:"fetchedAt"`
			Available bool `json:"available"`
			Channel struct {
				Subscribers *int64 `json:"subscribers"`
				SubscribersHidden bool `json:"subscribersHidden"`
				Views *int64 `json:"views"`
				Videos *int64 `json:"videos"`
			} `json:"channel"`
			Recent struct {
				Available bool `json:"available"`
				Reason string `json:"reason"`
				Views *int64 `json:"views"`
				WatchHours *float64 `json:"watchHours"`
				SubscribersGained *int64 `json:"subscribersGained"`
				SubscribersLost *int64 `json:"subscribersLost"`
				NetSubscribers *int64 `json:"netSubscribers"`
			} `json:"recent"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return err
	}
	if !payload.Success || !payload.Result.Available {
		return nil
	}
	if payload.Result.FetchedAt != "" {
		var exists bool
		if err := s.db.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM channel_analytics_snapshots WHERE channel_id=$1 AND source->'result'->>'fetchedAt'=$2)", channelID, payload.Result.FetchedAt).Scan(&exists); err != nil {
			return err
		}
		if exists { return nil }
	}
	_, err := s.db.Exec(r.Context(), `INSERT INTO channel_analytics_snapshots
		(channel_id, channel_views, subscribers, subscribers_hidden, video_count,
		 recent_views, watch_hours, subscribers_gained, subscribers_lost, net_subscribers,
		 recent_available, recent_reason, source)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,NULLIF($12,''),$13::jsonb)`,
		channelID, payload.Result.Channel.Views, payload.Result.Channel.Subscribers,
		payload.Result.Channel.SubscribersHidden, payload.Result.Channel.Videos,
		payload.Result.Recent.Views, payload.Result.Recent.WatchHours,
		payload.Result.Recent.SubscribersGained, payload.Result.Recent.SubscribersLost,
		payload.Result.Recent.NetSubscribers, payload.Result.Recent.Available,
		payload.Result.Recent.Reason, string(raw))
	if err != nil { return err }
	_, err = s.db.Exec(r.Context(), `DELETE FROM channel_analytics_snapshots
		WHERE channel_id=$1 AND id NOT IN (
			SELECT id FROM channel_analytics_snapshots WHERE channel_id=$1
			ORDER BY captured_at DESC LIMIT 90
		)`, channelID)
	return err
}

func (s *server) getChannelAnalyticsHistory(w http.ResponseWriter, r *http.Request) {
	limit := 30
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 90 {
			writeError(w, http.StatusBadRequest, "limit harus 1 sampai 90")
			return
		}
		limit = parsed
	}
	rows, err := s.db.Query(r.Context(), `SELECT id::text, channel_id::text, captured_at,
		channel_views, subscribers, subscribers_hidden, video_count, recent_views, watch_hours,
		subscribers_gained, subscribers_lost, net_subscribers, recent_available, COALESCE(recent_reason,'')
		FROM channel_analytics_snapshots WHERE channel_id=$1 ORDER BY captured_at DESC LIMIT $2`,
		r.PathValue("id"), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "gagal mengambil riwayat analytics")
		return
	}
	defer rows.Close()
	result := make([]analyticsSnapshotResponse, 0)
	for rows.Next() {
		var item analyticsSnapshotResponse
		var capturedAt time.Time
		var channelViews, subscribers, videoCount, recentViews sql.NullInt64
		var gained, lost, net sql.NullInt64
		var watchHours sql.NullFloat64
		if err := rows.Scan(&item.ID, &item.ChannelID, &capturedAt,
			&channelViews, &subscribers, &item.SubscribersHidden, &videoCount,
			&recentViews, &watchHours, &gained, &lost, &net, &item.RecentAvailable, &item.RecentReason); err != nil {
			writeError(w, http.StatusInternalServerError, "gagal membaca riwayat analytics")
			return
		}
		item.CapturedAt = capturedAt.UTC().Format(time.RFC3339)
		if channelViews.Valid { value := channelViews.Int64; item.ChannelViews = &value }
		if subscribers.Valid { value := subscribers.Int64; item.Subscribers = &value }
		if videoCount.Valid { value := videoCount.Int64; item.VideoCount = &value }
		if recentViews.Valid { value := recentViews.Int64; item.RecentViews = &value }
		if watchHours.Valid { value := watchHours.Float64; item.WatchHours = &value }
		if gained.Valid { value := gained.Int64; item.SubscribersGained = &value }
		if lost.Valid { value := lost.Int64; item.SubscribersLost = &value }
		if net.Valid { value := net.Int64; item.NetSubscribers = &value }
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal membaca riwayat analytics")
		return
	}
	writeJSON(w, http.StatusOK, result)
}
