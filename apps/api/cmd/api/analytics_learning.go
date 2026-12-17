package main

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// refreshAnalyticsLearning asks the pinned engine to analyze each real video
// once per day. Failed attempts use capped exponential backoff; successful
// analyses create learning snapshots and recommendations inside the workspace.
func (s *server) refreshAnalyticsLearning(ctx context.Context, channelID, workspaceID string, videos []videoAnalyticsSnapshot) {
	if s.engine == nil || !s.engine.enabled() || channelID == "" || workspaceID == "" {
		return
	}
	for _, video := range videos {
		if ctx.Err() != nil {
			return
		}
		if strings.TrimSpace(video.VideoID) == "" {
			continue
		}
		start, startErr := time.Parse("2006-01-02", video.Analytics.Period.StartDate)
		end, endErr := time.Parse("2006-01-02", video.Analytics.Period.EndDate)
		if startErr != nil || endErr != nil || end.Before(start) {
			continue
		}
		if len(video.LearningSnapshot) > 0 && string(video.LearningSnapshot) != "null" {
			if _, err := s.db.Exec(ctx, `UPDATE video_analytics_snapshots
				SET learning_status='completed', learning_last_attempt_at=COALESCE(learning_last_attempt_at,NOW()),
					learning_last_error=NULL
				WHERE channel_id=$1 AND video_id=$2 AND reporting_start=$3 AND reporting_end=$4`,
				channelID, video.VideoID, start, end); err != nil {
				log.Printf("record engine learning snapshot failed for %s/%s: %v", channelID, video.VideoID, err)
			}
			continue
		}
		var attempts int
		err := s.db.QueryRow(ctx, `UPDATE video_analytics_snapshots
			SET learning_status='running', learning_attempts=learning_attempts+1,
				learning_last_attempt_at=NOW(), learning_last_error=NULL
			WHERE channel_id=$1 AND video_id=$2 AND reporting_start=$3 AND reporting_end=$4
			  AND learning_status <> 'completed'
			  AND (learning_last_attempt_at IS NULL OR learning_last_attempt_at <=
				NOW() - make_interval(mins => LEAST(360, (15 * power(2, LEAST(learning_attempts,5)))::int)))
			  AND NOT EXISTS (
				SELECT 1 FROM video_analytics_snapshots recent
				WHERE recent.channel_id=$1 AND recent.video_id=$2
				  AND recent.learning_status='completed'
				  AND recent.learning_last_attempt_at > NOW()-INTERVAL '24 hours'
			  )
			RETURNING learning_attempts`, channelID, video.VideoID, start, end).Scan(&attempts)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			log.Printf("reserve analytics learning refresh failed for %s/%s: %v", channelID, video.VideoID, err)
			continue
		}

		refreshErr := s.engine.refreshWorkspaceVideoLearning(ctx, workspaceID, video.VideoID)
		if refreshErr != nil {
			message := refreshErr.Error()
			if len(message) > 500 { message = message[:500] }
			_, updateErr := s.db.Exec(ctx, `UPDATE video_analytics_snapshots
				SET learning_status='failed', learning_last_error=$1, updated_at=NOW()
				WHERE channel_id=$2 AND video_id=$3 AND reporting_start=$4 AND reporting_end=$5`,
				message, channelID, video.VideoID, start, end)
			if updateErr != nil {
				log.Printf("record analytics learning failure failed for %s/%s: %v", channelID, video.VideoID, updateErr)
			}
			log.Printf("workspace learning refresh attempt %d failed for channel %s video %s: %v", attempts, channelID, video.VideoID, refreshErr)
			continue
		}
		if _, err := s.db.Exec(ctx, `UPDATE video_analytics_snapshots
			SET learning_status='completed', learning_last_error=NULL, updated_at=NOW()
			WHERE channel_id=$1 AND video_id=$2 AND reporting_start=$3 AND reporting_end=$4`,
			channelID, video.VideoID, start, end); err != nil {
			log.Printf("record analytics learning success failed for %s/%s: %v", channelID, video.VideoID, err)
		}
	}
}
