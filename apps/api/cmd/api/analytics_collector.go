package main

import (
	"context"
	"log"
	"net/http"
	"time"
)

func (s *server) runAnalyticsCollector(ctx context.Context, interval time.Duration) {
	if interval <= 0 { interval = 6 * time.Hour }
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	log.Printf("autonomous analytics collector aktif; interval=%s", interval)
	s.collectAnalyticsForEnabledChannels(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.collectAnalyticsForEnabledChannels(ctx)
		}
	}
}

func (s *server) collectAnalyticsForEnabledChannels(ctx context.Context) {
	if s.engine == nil || !s.engine.enabled() { return }
	var masterEnabled bool
	if err := s.db.QueryRow(ctx, "SELECT (value->>'enabled')::boolean FROM app_settings WHERE key='orchestrator'").Scan(&masterEnabled); err != nil || !masterEnabled {
		return
	}
	rows, err := s.db.Query(ctx, `SELECT ch.id::text, COALESCE(ch.engine_workspace_id,'')
		FROM channels ch JOIN channel_automation_policies p ON p.channel_id=ch.id
		WHERE p.enabled=true AND p.auto_generate=true AND ch.status='active' AND ch.engine_workspace_status='ready'
		  AND COALESCE(ch.engine_workspace_id,'') <> '' AND COALESCE(ch.youtube_channel_id,'') <> ''
		ORDER BY ch.created_at`)
	if err != nil {
		log.Printf("analytics collector query gagal: %v", err)
		return
	}
	type target struct { channelID, workspaceID string }
	targets := make([]target, 0)
	for rows.Next() {
		var item target
		if err := rows.Scan(&item.channelID, &item.workspaceID); err != nil {
			log.Printf("analytics collector scan gagal: %v", err)
			rows.Close()
			return
		}
		targets = append(targets, item)
	}
	rowsErr := rows.Err()
	rows.Close()
	if rowsErr != nil { log.Printf("analytics collector rows gagal: %v", rowsErr); return }
	for _, item := range targets {
		if ctx.Err() != nil { return }
		s.collectChannelAnalytics(ctx, item.channelID, item.workspaceID)
	}
}

func (s *server) collectChannelAnalytics(ctx context.Context, channelID, workspaceID string) {
	var policyEnabled, autoGenerate, autoPublish, allowAIGeneratedMedia bool
	var privacy string
	if err := s.db.QueryRow(ctx, `SELECT enabled, auto_generate, auto_publish, publish_privacy, allow_ai_generated_media
		FROM channel_automation_policies WHERE channel_id=$1`, channelID).Scan(
		&policyEnabled, &autoGenerate, &autoPublish, &privacy, &allowAIGeneratedMedia); err != nil || !policyEnabled || !autoGenerate {
		return
	}
	if err := s.engine.updateWorkspaceAutomationPolicy(ctx, workspaceID, !autoPublish, privacy, allowAIGeneratedMedia, true); err != nil {
		log.Printf("sinkronisasi autonomous workspace policy gagal untuk %s: %v", channelID, err)
		return
	}
	channelPayload, err := s.engine.getWorkspaceChannelAnalytics(ctx, workspaceID, true)
	if err != nil {
		log.Printf("analytics channel gagal untuk %s: %v", channelID, err)
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	if err != nil { return }
	if err := s.storeChannelAnalyticsSnapshot(req, channelID, channelPayload); err != nil {
		log.Printf("simpan analytics channel gagal untuk %s: %v", channelID, err)
	}
	videoPayload, err := s.engine.getWorkspaceVideoAnalytics(ctx, workspaceID, true)
	if err != nil {
		log.Printf("analytics video gagal untuk %s: %v", channelID, err)
		return
	}
	validated, err := validateVideoAnalyticsPayload(videoPayload)
	if err != nil {
		log.Printf("payload analytics video invalid untuk %s: %v", channelID, err)
		return
	}
	if err := s.storeVideoAnalyticsSnapshots(req, channelID, validated); err != nil {
		log.Printf("simpan analytics video gagal untuk %s: %v", channelID, err)
		return
	}
	normalizedVideos, err := normalizeVideoAnalyticsPayload(validated)
	if err != nil {
		log.Printf("normalisasi analytics learning gagal untuk %s: %v", channelID, err)
		return
	}
	s.refreshAnalyticsLearning(req.Context(), channelID, workspaceID, normalizedVideos)
	s.applyAdaptiveCadence(req.Context(), channelID)
}
