package main

import (
	"context"
	"errors"
	"math"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	minAdaptiveScheduleInterval = 120
	maxAdaptiveScheduleInterval = 43200
	adaptiveCadenceStepMinutes  = 30
	adaptiveCadenceMinSamples   = 3
	adaptiveCadenceChangeRatio  = 0.15
)

type analyticsWindow struct {
	start time.Time
	end   time.Time
}

type videoScoreObservation struct {
	videoID string
	score   float64
}

type cadenceEvaluation struct {
	previousMedian float64
	currentMedian  float64
	sampleCount    int
	deltaMinutes   int
	reason         string
}

func medianScore(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	middle := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[middle]
	}
	return (sorted[middle-1] + sorted[middle]) / 2
}

// evaluateAdaptiveCadence compares the same videos across two equal-length,
// real reporting windows. It deliberately returns no action for sparse data,
// incomparable windows, or a zero baseline.
func evaluateAdaptiveCadence(previous, current []videoScoreObservation, previousWindow, currentWindow analyticsWindow) cadenceEvaluation {
	result := cadenceEvaluation{reason: "insufficient_data"}
	if previousWindow.end.Before(previousWindow.start) || currentWindow.end.Before(currentWindow.start) {
		return result
	}
	if int(previousWindow.end.Sub(previousWindow.start).Hours()/24) != int(currentWindow.end.Sub(currentWindow.start).Hours()/24) {
		result.reason = "incomparable_reporting_windows"
		return result
	}
	previousByVideo := make(map[string]float64, len(previous))
	for _, item := range previous {
		if item.videoID != "" && !math.IsNaN(item.score) && !math.IsInf(item.score, 0) && item.score >= 0 {
			previousByVideo[item.videoID] = item.score
		}
	}
	previousScores, currentScores := make([]float64, 0), make([]float64, 0)
	for _, item := range current {
		if score, ok := previousByVideo[item.videoID]; ok && item.videoID != "" &&
			!math.IsNaN(item.score) && !math.IsInf(item.score, 0) && item.score >= 0 {
			previousScores = append(previousScores, score)
			currentScores = append(currentScores, item.score)
		}
	}
	result.sampleCount = len(currentScores)
	if result.sampleCount < adaptiveCadenceMinSamples {
		return result
	}
	result.previousMedian = medianScore(previousScores)
	result.currentMedian = medianScore(currentScores)
	if result.previousMedian <= 0 {
		result.reason = "zero_or_missing_baseline"
		return result
	}
	switch {
	case result.currentMedian >= result.previousMedian*(1+adaptiveCadenceChangeRatio):
		result.deltaMinutes = -adaptiveCadenceStepMinutes
		result.reason = "performance_improved"
	case result.currentMedian <= result.previousMedian*(1-adaptiveCadenceChangeRatio):
		result.deltaMinutes = adaptiveCadenceStepMinutes
		result.reason = "performance_declined"
	default:
		result.reason = "performance_within_noise_band"
	}
	return result
}

func (s *server) applyAdaptiveCadence(ctx context.Context, channelID string) {
	var masterEnabled, policyEnabled, autoGenerate bool
	err := s.db.QueryRow(ctx, `SELECT
		COALESCE((SELECT (value->>'enabled')::boolean FROM app_settings WHERE key='orchestrator'),false),
		COALESCE(p.enabled,false), COALESCE(p.auto_generate,false)
		FROM channels ch LEFT JOIN channel_automation_policies p ON p.channel_id=ch.id
		WHERE ch.id=$1 AND ch.status='active'`, channelID).Scan(&masterEnabled, &policyEnabled, &autoGenerate)
	if err != nil || !masterEnabled || !policyEnabled || !autoGenerate {
		return
	}

	windows, err := s.latestComparableAnalyticsWindows(ctx, channelID)
	if err != nil || len(windows) < 2 {
		return
	}
	previousScores, err := s.videoScoresForWindow(ctx, channelID, windows[1])
	if err != nil {
		return
	}
	currentScores, err := s.videoScoresForWindow(ctx, channelID, windows[0])
	if err != nil {
		return
	}
	evaluation := evaluateAdaptiveCadence(previousScores, currentScores, windows[1], windows[0])
	if evaluation.deltaMinutes == 0 || evaluation.sampleCount < adaptiveCadenceMinSamples {
		return
	}

	rows, err := s.db.Query(ctx, "SELECT id::text, interval_minutes FROM schedules WHERE channel_id=$1 AND enabled=true ORDER BY created_at", channelID)
	if err != nil {
		return
	}
	type scheduleTarget struct {
		id       string
		interval int
	}
	targets := make([]scheduleTarget, 0)
	for rows.Next() {
		var item scheduleTarget
		if err := rows.Scan(&item.id, &item.interval); err != nil {
			rows.Close()
			return
		}
		targets = append(targets, item)
	}
	rowsErr := rows.Err()
	rows.Close()
	if rowsErr != nil {
		return
	}

	for _, target := range targets {
		next := target.interval + evaluation.deltaMinutes
		if next < minAdaptiveScheduleInterval {
			next = minAdaptiveScheduleInterval
		}
		if next > maxAdaptiveScheduleInterval {
			next = maxAdaptiveScheduleInterval
		}
		if next == target.interval {
			continue
		}
		tx, err := s.db.Begin(ctx)
		if err != nil {
			return
		}
		var lockedInterval int
		err = tx.QueryRow(ctx, "SELECT interval_minutes FROM schedules WHERE id=$1 AND enabled=true FOR UPDATE", target.id).Scan(&lockedInterval)
		if errors.Is(err, pgx.ErrNoRows) {
			_ = tx.Rollback(ctx)
			continue
		}
		if err != nil {
			_ = tx.Rollback(ctx)
			return
		}
		if lockedInterval != target.interval {
			_ = tx.Rollback(ctx)
			continue
		}
		tag, err := tx.Exec(ctx, `INSERT INTO adaptive_cadence_adjustments (
			channel_id, schedule_id, previous_interval_minutes, new_interval_minutes,
			previous_median_score, current_median_score, sample_count,
			previous_reporting_start, previous_reporting_end, current_reporting_start, current_reporting_end
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (schedule_id, previous_reporting_start, previous_reporting_end, current_reporting_start, current_reporting_end)
		DO NOTHING`, channelID, target.id, lockedInterval, next, evaluation.previousMedian,
			evaluation.currentMedian, evaluation.sampleCount, windows[1].start, windows[1].end,
			windows[0].start, windows[0].end)
		if err != nil {
			_ = tx.Rollback(ctx)
			return
		}
		if tag.RowsAffected() == 0 {
			_ = tx.Rollback(ctx)
			continue
		}
		if _, err := tx.Exec(ctx, "UPDATE schedules SET interval_minutes=$1, updated_at=NOW() WHERE id=$2", next, target.id); err != nil {
			_ = tx.Rollback(ctx)
			return
		}
		if err := tx.Commit(ctx); err != nil {
			return
		}
	}
}

func (s *server) latestComparableAnalyticsWindows(ctx context.Context, channelID string) ([]analyticsWindow, error) {
	rows, err := s.db.Query(ctx, `SELECT reporting_start, reporting_end
		FROM video_analytics_snapshots
		WHERE channel_id=$1 AND performance_score IS NOT NULL
		GROUP BY reporting_start, reporting_end
		HAVING COUNT(DISTINCT video_id) >= $2
		ORDER BY reporting_end DESC, reporting_start DESC
		LIMIT 2`, channelID, adaptiveCadenceMinSamples)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	windows := make([]analyticsWindow, 0, 2)
	for rows.Next() {
		var item analyticsWindow
		if err := rows.Scan(&item.start, &item.end); err != nil {
			return nil, err
		}
		windows = append(windows, item)
	}
	return windows, rows.Err()
}

func (s *server) videoScoresForWindow(ctx context.Context, channelID string, window analyticsWindow) ([]videoScoreObservation, error) {
	rows, err := s.db.Query(ctx, `SELECT video_id, performance_score::float8
		FROM video_analytics_snapshots
		WHERE channel_id=$1 AND reporting_start=$2 AND reporting_end=$3
		  AND performance_score IS NOT NULL
		ORDER BY video_id`, channelID, window.start, window.end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]videoScoreObservation, 0)
	for rows.Next() {
		var item videoScoreObservation
		if err := rows.Scan(&item.videoID, &item.score); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

type cadenceAdjustmentResponse struct {
	ID                    string    `json:"id"`
	ScheduleID            string    `json:"schedule_id"`
	PreviousInterval      int       `json:"previous_interval_minutes"`
	NewInterval           int       `json:"new_interval_minutes"`
	PreviousMedianScore   float64   `json:"previous_median_score"`
	CurrentMedianScore    float64   `json:"current_median_score"`
	SampleCount           int       `json:"sample_count"`
	PreviousReportingFrom string    `json:"previous_reporting_start"`
	PreviousReportingTo   string    `json:"previous_reporting_end"`
	CurrentReportingFrom  string    `json:"current_reporting_start"`
	CurrentReportingTo    string    `json:"current_reporting_end"`
	CreatedAt             time.Time `json:"created_at"`
}

func (s *server) getAdaptiveCadenceHistory(w http.ResponseWriter, r *http.Request) {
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
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			writeError(w, http.StatusBadRequest, "limit harus 1 sampai 100")
			return
		}
		limit = value
	}
	rows, err := s.db.Query(r.Context(), `SELECT id::text, schedule_id::text, previous_interval_minutes,
		new_interval_minutes, previous_median_score, current_median_score, sample_count,
		previous_reporting_start, previous_reporting_end, current_reporting_start, current_reporting_end, created_at
		FROM adaptive_cadence_adjustments WHERE channel_id=$1
		ORDER BY created_at DESC LIMIT $2`, channelID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "gagal mengambil riwayat adaptive cadence")
		return
	}
	defer rows.Close()
	result := make([]cadenceAdjustmentResponse, 0)
	for rows.Next() {
		var item cadenceAdjustmentResponse
		var previousStart, previousEnd, currentStart, currentEnd time.Time
		if err := rows.Scan(&item.ID, &item.ScheduleID, &item.PreviousInterval, &item.NewInterval,
			&item.PreviousMedianScore, &item.CurrentMedianScore, &item.SampleCount,
			&previousStart, &previousEnd, &currentStart, &currentEnd, &item.CreatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "gagal membaca riwayat adaptive cadence")
			return
		}
		item.PreviousReportingFrom = previousStart.Format("2006-01-02")
		item.PreviousReportingTo = previousEnd.Format("2006-01-02")
		item.CurrentReportingFrom = currentStart.Format("2006-01-02")
		item.CurrentReportingTo = currentEnd.Format("2006-01-02")
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal membaca riwayat adaptive cadence")
		return
	}
	writeJSON(w, http.StatusOK, result)
}
