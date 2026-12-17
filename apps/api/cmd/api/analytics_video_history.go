package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type videoAnalyticsSnapshot struct {
	VideoID string `json:"videoId"`
	LearningSnapshot json.RawMessage `json:"learningSnapshot"`
	VideoDetails struct {
		Title string `json:"title"`
		PublishedAt string `json:"publishedAt"`
		Statistics struct {
			Likes *int64 `json:"likeCount"`
			Comments *int64 `json:"commentCount"`
		} `json:"statistics"`
	} `json:"videoDetails"`
	Analytics struct {
		Simulated *bool `json:"simulated"`
		Period struct {
			StartDate string `json:"startDate"`
			EndDate string `json:"endDate"`
		} `json:"period"`
		Views struct {
			TotalViews *int64 `json:"totalViews"`
			TotalImpressions *int64 `json:"totalImpressions"`
			AverageCTR *float64 `json:"averageCTR"`
		} `json:"views"`
		WatchTime struct {
			TotalWatchTime *float64 `json:"totalWatchTime"`
			AverageViewDuration *float64 `json:"averageViewDuration"`
			AverageViewPercentage *float64 `json:"averageViewPercentage"`
		} `json:"watchTime"`
		Engagement struct {
			EngagementRate *float64 `json:"engagementRate"`
		} `json:"engagement"`
		Outcomes struct {
			SubscribersGained *int64 `json:"subscribersGained"`
			SubscribersLost *int64 `json:"subscribersLost"`
			NetSubscribers *int64 `json:"netSubscribers"`
		} `json:"outcomes"`
	} `json:"analytics"`
	Performance struct {
		Score *float64 `json:"score"`
	} `json:"performance"`
	AnalyzedAt string `json:"analyzedAt"`
	RawPayload json.RawMessage `json:"-"`
}

func validNonNegativeFloat(value *float64) bool {
	return value == nil || (!math.IsNaN(*value) && !math.IsInf(*value, 0) && *value >= 0)
}

func validNonNegativeInt(value *int64) bool {
	return value == nil || *value >= 0
}

// normalizeVideoAnalyticsPayload follows the pinned engine's performance-report
// contract. Simulated reports and records without a real reporting period are
// intentionally excluded from evidence storage.
func normalizeVideoAnalyticsPayload(payload []byte) ([]videoAnalyticsSnapshot, error) {
	var envelope struct {
		Result struct {
			TopPerformers []json.RawMessage `json:"topPerformers"`
		} `json:"result"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return nil, err
	}
	snapshots := make([]videoAnalyticsSnapshot, 0, len(envelope.Result.TopPerformers))
	for _, raw := range envelope.Result.TopPerformers {
		var item videoAnalyticsSnapshot
		if err := json.Unmarshal(raw, &item); err != nil {
			return nil, err
		}
		item.RawPayload = append(json.RawMessage(nil), raw...)
		if strings.TrimSpace(item.VideoID) == "" {
			continue
		}
		if item.Analytics.Simulated == nil || *item.Analytics.Simulated {
			continue
		}
		start, startErr := time.Parse("2006-01-02", item.Analytics.Period.StartDate)
		end, endErr := time.Parse("2006-01-02", item.Analytics.Period.EndDate)
		if startErr != nil || endErr != nil || end.Before(start) {
			continue
		}
		for name, value := range map[string]*int64{
			"views": item.Analytics.Views.TotalViews,
			"impressions": item.Analytics.Views.TotalImpressions,
			"likes": item.VideoDetails.Statistics.Likes,
			"comments": item.VideoDetails.Statistics.Comments,
			"subscribers_gained": item.Analytics.Outcomes.SubscribersGained,
			"subscribers_lost": item.Analytics.Outcomes.SubscribersLost,
		} {
			if !validNonNegativeInt(value) {
				return nil, errors.New("negative integer metric in topPerformers")
			}
			_ = name
		}
		for name, value := range map[string]*float64{
			"average_ctr": item.Analytics.Views.AverageCTR,
			"total_watch_time_minutes": item.Analytics.WatchTime.TotalWatchTime,
			"average_view_duration_seconds": item.Analytics.WatchTime.AverageViewDuration,
			"average_view_percentage": item.Analytics.WatchTime.AverageViewPercentage,
			"engagement_rate": item.Analytics.Engagement.EngagementRate,
			"performance_score": item.Performance.Score,
		} {
			if !validNonNegativeFloat(value) {
				return nil, errors.New("invalid numeric metric in topPerformers: " + name)
			}
		}
		if item.VideoDetails.PublishedAt != "" {
			if _, err := time.Parse(time.RFC3339, item.VideoDetails.PublishedAt); err != nil {
				return nil, errors.New("invalid publishedAt in topPerformers")
			}
		}
		if item.AnalyzedAt != "" {
			if _, err := time.Parse(time.RFC3339, item.AnalyzedAt); err != nil {
				return nil, errors.New("invalid analyzedAt in topPerformers")
			}
		}
		snapshots = append(snapshots, item)
	}
	return snapshots, nil
}

func (s *server) storeVideoAnalyticsSnapshots(r *http.Request, channelID string, payload []byte) error {
	items, err := normalizeVideoAnalyticsPayload(payload)
	if err != nil {
		return err
	}
	for _, item := range items {
		publishedAt := nullableRFC3339(item.VideoDetails.PublishedAt)
		analyzedAt := nullableRFC3339(item.AnalyzedAt)
		raw := item.RawPayload
		if len(raw) == 0 {
			return errors.New("video analytics source payload is missing")
		}
		_, err = s.db.Exec(r.Context(), `INSERT INTO video_analytics_snapshots (
			channel_id, video_id, title, published_at, reporting_start, reporting_end,
			analyzed_at, views, impressions, average_ctr, total_watch_time_minutes,
			average_view_duration_seconds, average_view_percentage, engagement_rate,
			likes, comments, subscribers_gained, subscribers_lost, net_subscribers,
			performance_score, raw_payload
		) VALUES (
			$1,$2,NULLIF($3,''),$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21::jsonb
		) ON CONFLICT (channel_id, video_id, reporting_start, reporting_end) DO UPDATE SET
			title=EXCLUDED.title, published_at=EXCLUDED.published_at, collected_at=NOW(),
			analyzed_at=EXCLUDED.analyzed_at, views=EXCLUDED.views, impressions=EXCLUDED.impressions,
			average_ctr=EXCLUDED.average_ctr, total_watch_time_minutes=EXCLUDED.total_watch_time_minutes,
			average_view_duration_seconds=EXCLUDED.average_view_duration_seconds,
			average_view_percentage=EXCLUDED.average_view_percentage, engagement_rate=EXCLUDED.engagement_rate,
			likes=EXCLUDED.likes, comments=EXCLUDED.comments, subscribers_gained=EXCLUDED.subscribers_gained,
			subscribers_lost=EXCLUDED.subscribers_lost, net_subscribers=EXCLUDED.net_subscribers,
			performance_score=EXCLUDED.performance_score, raw_payload=EXCLUDED.raw_payload, updated_at=NOW()`,
			channelID, item.VideoID, item.VideoDetails.Title, publishedAt,
			item.Analytics.Period.StartDate, item.Analytics.Period.EndDate, analyzedAt,
			item.Analytics.Views.TotalViews, item.Analytics.Views.TotalImpressions, item.Analytics.Views.AverageCTR,
			item.Analytics.WatchTime.TotalWatchTime, item.Analytics.WatchTime.AverageViewDuration,
			item.Analytics.WatchTime.AverageViewPercentage, item.Analytics.Engagement.EngagementRate,
			item.VideoDetails.Statistics.Likes, item.VideoDetails.Statistics.Comments,
			item.Analytics.Outcomes.SubscribersGained, item.Analytics.Outcomes.SubscribersLost,
			item.Analytics.Outcomes.NetSubscribers, item.Performance.Score, string(raw))
		if err != nil {
			return err
		}
	}
	return nil
}

func nullableRFC3339(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil
	}
	return parsed
}

type videoAnalyticsHistoryItem struct {
	ID string `json:"id"`
	ChannelID string `json:"channel_id"`
	VideoID string `json:"video_id"`
	Title *string `json:"title"`
	PublishedAt *string `json:"published_at"`
	ReportingStart string `json:"reporting_start"`
	ReportingEnd string `json:"reporting_end"`
	CollectedAt string `json:"collected_at"`
	AnalyzedAt *string `json:"analyzed_at"`
	Views *int64 `json:"views"`
	Impressions *int64 `json:"impressions"`
	AverageCTR *float64 `json:"average_ctr"`
	TotalWatchTimeMinutes *float64 `json:"total_watch_time_minutes"`
	AverageViewDurationSeconds *float64 `json:"average_view_duration_seconds"`
	AverageViewPercentage *float64 `json:"average_view_percentage"`
	EngagementRate *float64 `json:"engagement_rate"`
	Likes *int64 `json:"likes"`
	Comments *int64 `json:"comments"`
	SubscribersGained *int64 `json:"subscribers_gained"`
	SubscribersLost *int64 `json:"subscribers_lost"`
	NetSubscribers *int64 `json:"net_subscribers"`
	PerformanceScore *float64 `json:"performance_score"`
	LearningStatus string `json:"learning_status"`
	LearningAttempts int `json:"learning_attempts"`
	LearningLastAttemptAt *string `json:"learning_last_attempt_at"`
	LearningLastError *string `json:"learning_last_error"`
}

func (s *server) getChannelVideoAnalyticsHistory(w http.ResponseWriter, r *http.Request) {
	channelID := r.PathValue("id")
	var exists bool
	if err := s.db.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM channels WHERE id=$1)", channelID).Scan(&exists); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal memeriksa channel")
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, "channel tidak ditemukan")
		return
	}
	limit, offset := 30, 0
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			writeError(w, http.StatusBadRequest, "limit harus 1 sampai 100")
			return
		}
		limit = value
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("offset")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 || value > 10000 {
			writeError(w, http.StatusBadRequest, "offset harus 0 sampai 10000")
			return
		}
		offset = value
	}
	var from, to any
	fromRaw, toRaw := strings.TrimSpace(r.URL.Query().Get("from")), strings.TrimSpace(r.URL.Query().Get("to"))
	if (fromRaw == "") != (toRaw == "") {
		writeError(w, http.StatusBadRequest, "from dan to harus diisi bersamaan")
		return
	}
	if fromRaw != "" {
		value, err := time.Parse("2006-01-02", fromRaw)
		if err != nil { writeError(w, http.StatusBadRequest, "from harus berformat YYYY-MM-DD"); return }
		from = value
	}
	if toRaw != "" {
		value, err := time.Parse("2006-01-02", toRaw)
		if err != nil { writeError(w, http.StatusBadRequest, "to harus berformat YYYY-MM-DD"); return }
		to = value
	}
	if from != nil && to != nil {
		start, end := from.(time.Time), to.(time.Time)
		if end.Before(start) || end.Sub(start) > 366*24*time.Hour {
			writeError(w, http.StatusBadRequest, "rentang tanggal tidak valid atau melebihi 366 hari")
			return
		}
	}
	var total int
	if err := s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM video_analytics_snapshots
		WHERE channel_id=$1 AND ($2::date IS NULL OR reporting_end >= $2::date)
		AND ($3::date IS NULL OR reporting_start <= $3::date)`, channelID, from, to).Scan(&total); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal menghitung riwayat analytics video")
		return
	}
	rows, err := s.db.Query(r.Context(), `SELECT id::text, channel_id::text, video_id, title,
		published_at, reporting_start, reporting_end, collected_at, analyzed_at, views, impressions,
		average_ctr, total_watch_time_minutes, average_view_duration_seconds, average_view_percentage,
		engagement_rate, likes, comments, subscribers_gained, subscribers_lost, net_subscribers, performance_score,
		learning_status, learning_attempts, learning_last_attempt_at, learning_last_error
		FROM video_analytics_snapshots
		WHERE channel_id=$1 AND ($2::date IS NULL OR reporting_end >= $2::date)
		AND ($3::date IS NULL OR reporting_start <= $3::date)
		ORDER BY reporting_end DESC, collected_at DESC, video_id ASC LIMIT $4 OFFSET $5`,
		channelID, from, to, limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "gagal mengambil riwayat analytics video")
		return
	}
	defer rows.Close()
	items := make([]videoAnalyticsHistoryItem, 0)
	for rows.Next() {
		var item videoAnalyticsHistoryItem
		var publishedAt, analyzedAt sql.NullTime
		var title sql.NullString
		var views, impressions, likes, comments, gained, lost, net sql.NullInt64
		var ctr, watch, duration, percentage, engagement, score sql.NullFloat64
		var reportingStart, reportingEnd, collectedAt time.Time
		var learningLastAttemptAt sql.NullTime
		var learningLastError sql.NullString
		if err := rows.Scan(&item.ID, &item.ChannelID, &item.VideoID, &title, &publishedAt,
			&reportingStart, &reportingEnd, &collectedAt, &analyzedAt, &views, &impressions,
			&ctr, &watch, &duration, &percentage, &engagement, &likes, &comments, &gained, &lost, &net, &score,
			&item.LearningStatus, &item.LearningAttempts, &learningLastAttemptAt, &learningLastError); err != nil {
			writeError(w, http.StatusInternalServerError, "gagal membaca riwayat analytics video")
			return
		}
		if title.Valid { value := title.String; item.Title = &value }
		if publishedAt.Valid { value := publishedAt.Time.UTC().Format(time.RFC3339); item.PublishedAt = &value }
		if analyzedAt.Valid { value := analyzedAt.Time.UTC().Format(time.RFC3339); item.AnalyzedAt = &value }
		item.ReportingStart = reportingStart.Format("2006-01-02")
		item.ReportingEnd = reportingEnd.Format("2006-01-02")
		item.CollectedAt = collectedAt.UTC().Format(time.RFC3339)
		if views.Valid { value := views.Int64; item.Views = &value }
		if impressions.Valid { value := impressions.Int64; item.Impressions = &value }
		if likes.Valid { value := likes.Int64; item.Likes = &value }
		if comments.Valid { value := comments.Int64; item.Comments = &value }
		if gained.Valid { value := gained.Int64; item.SubscribersGained = &value }
		if lost.Valid { value := lost.Int64; item.SubscribersLost = &value }
		if net.Valid { value := net.Int64; item.NetSubscribers = &value }
		if ctr.Valid { value := ctr.Float64; item.AverageCTR = &value }
		if watch.Valid { value := watch.Float64; item.TotalWatchTimeMinutes = &value }
		if duration.Valid { value := duration.Float64; item.AverageViewDurationSeconds = &value }
		if percentage.Valid { value := percentage.Float64; item.AverageViewPercentage = &value }
		if engagement.Valid { value := engagement.Float64; item.EngagementRate = &value }
		if score.Valid { value := score.Float64; item.PerformanceScore = &value }
		if learningLastAttemptAt.Valid { value := learningLastAttemptAt.Time.UTC().Format(time.RFC3339); item.LearningLastAttemptAt = &value }
		if learningLastError.Valid { value := learningLastError.String; item.LearningLastError = &value }
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal membaca riwayat analytics video")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "limit": limit, "offset": offset, "total": total})
}
