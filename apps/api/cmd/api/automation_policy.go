package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type channelAutomationPolicy struct {
	ChannelID       string    `json:"channel_id"`
	Enabled         bool      `json:"enabled"`
	AutoResearch    bool      `json:"auto_research"`
	AutoGenerate    bool      `json:"auto_generate"`
	AutoPublish     bool      `json:"auto_publish"`
	PublishPrivacy  string    `json:"publish_privacy"`
	MaxDailyUploads int       `json:"max_daily_uploads"`
	RequireFactCheck bool     `json:"require_fact_check"`
	AllowAIGeneratedMedia bool `json:"allow_ai_generated_media"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func defaultChannelAutomationPolicy(channelID string) channelAutomationPolicy {
	return channelAutomationPolicy{
		ChannelID: channelID, Enabled: false, AutoResearch: true,
		AutoGenerate: true, AutoPublish: true, PublishPrivacy: "private",
		MaxDailyUploads: 3, RequireFactCheck: true,
	}
}

func (s *server) getChannelAutomationPolicy(w http.ResponseWriter, r *http.Request) {
	channelID := r.PathValue("id")
	var policy channelAutomationPolicy
	err := s.db.QueryRow(r.Context(), `SELECT channel_id::text, enabled, auto_research, auto_generate,
		auto_publish, publish_privacy, max_daily_uploads, require_fact_check, allow_ai_generated_media, updated_at
		FROM channel_automation_policies WHERE channel_id=$1`, channelID).Scan(
		&policy.ChannelID, &policy.Enabled, &policy.AutoResearch, &policy.AutoGenerate,
		&policy.AutoPublish, &policy.PublishPrivacy, &policy.MaxDailyUploads,
		&policy.RequireFactCheck, &policy.AllowAIGeneratedMedia, &policy.UpdatedAt)
	if err == nil {
		writeJSON(w, http.StatusOK, policy)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusInternalServerError, "gagal membaca automation policy")
		return
	}
	var exists bool
	if checkErr := s.db.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM channels WHERE id=$1)", channelID).Scan(&exists); checkErr != nil || !exists {
		writeError(w, http.StatusNotFound, "channel tidak ditemukan")
		return
	}
	writeJSON(w, http.StatusOK, defaultChannelAutomationPolicy(channelID))
}

func (s *server) updateChannelAutomationPolicy(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Enabled          *bool  `json:"enabled"`
		AutoResearch     *bool  `json:"auto_research"`
		AutoGenerate     *bool  `json:"auto_generate"`
		AutoPublish      *bool  `json:"auto_publish"`
		PublishPrivacy   string `json:"publish_privacy"`
		MaxDailyUploads  int    `json:"max_daily_uploads"`
		RequireFactCheck *bool  `json:"require_fact_check"`
		AllowAIGeneratedMedia *bool `json:"allow_ai_generated_media"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	if request.Enabled == nil || request.AutoResearch == nil || request.AutoGenerate == nil ||
		request.AutoPublish == nil || request.RequireFactCheck == nil {
		writeError(w, http.StatusBadRequest, "semua flag automation wajib dikirim")
		return
	}
	request.PublishPrivacy = strings.ToLower(strings.TrimSpace(request.PublishPrivacy))
	if request.PublishPrivacy == "" {
		request.PublishPrivacy = "private"
	}
	if request.PublishPrivacy != "private" && request.PublishPrivacy != "unlisted" && request.PublishPrivacy != "public" {
		writeError(w, http.StatusBadRequest, "publish_privacy harus private, unlisted, atau public")
		return
	}
	if *request.AutoPublish && !*request.RequireFactCheck {
		writeError(w, http.StatusBadRequest, "fact-check gate wajib aktif untuk autonomous publishing")
		return
	}
	if request.MaxDailyUploads == 0 {
		request.MaxDailyUploads = 3
	}
	if request.MaxDailyUploads < 1 || request.MaxDailyUploads > 20 {
		writeError(w, http.StatusBadRequest, "max_daily_uploads harus 1 sampai 20")
		return
	}
	if request.PublishPrivacy != "private" && !*request.AutoPublish {
		writeError(w, http.StatusBadRequest, "publish_privacy selain private hanya relevan saat auto_publish aktif")
		return
	}
	channelID := r.PathValue("id")
	var workspaceID string
	if err := s.db.QueryRow(r.Context(), "SELECT COALESCE(engine_workspace_id,'') FROM channels WHERE id=$1", channelID).Scan(&workspaceID); err != nil {
		writeError(w, http.StatusNotFound, "channel tidak ditemukan")
		return
	}
	allowAIGeneratedMedia := request.AllowAIGeneratedMedia != nil && *request.AllowAIGeneratedMedia
	allowAutonomousLearning := *request.Enabled && *request.AutoGenerate
	if workspaceID != "" && s.engine != nil && s.engine.enabled() {
		approvalRequired := !(*request.Enabled && *request.AutoGenerate && *request.AutoPublish)
		if err := s.engine.updateWorkspaceAutomationPolicy(r.Context(), workspaceID, approvalRequired, request.PublishPrivacy, allowAIGeneratedMedia, allowAutonomousLearning); err != nil {
			writeError(w, http.StatusBadGateway, "gagal menerapkan autonomous policy pada workspace engine: "+err.Error())
			return
		}
	}
	var policy channelAutomationPolicy
	err := s.db.QueryRow(r.Context(), `INSERT INTO channel_automation_policies
		(channel_id, enabled, auto_research, auto_generate, auto_publish, publish_privacy, max_daily_uploads, require_fact_check, allow_ai_generated_media)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (channel_id) DO UPDATE SET enabled=EXCLUDED.enabled,
		auto_research=EXCLUDED.auto_research, auto_generate=EXCLUDED.auto_generate,
		auto_publish=EXCLUDED.auto_publish, publish_privacy=EXCLUDED.publish_privacy,
		max_daily_uploads=EXCLUDED.max_daily_uploads, require_fact_check=EXCLUDED.require_fact_check,
		allow_ai_generated_media=EXCLUDED.allow_ai_generated_media, updated_at=NOW()
		RETURNING channel_id::text, enabled, auto_research, auto_generate, auto_publish,
		publish_privacy, max_daily_uploads, require_fact_check, allow_ai_generated_media, updated_at`,
		channelID, *request.Enabled, *request.AutoResearch, *request.AutoGenerate,
		*request.AutoPublish, request.PublishPrivacy, request.MaxDailyUploads, *request.RequireFactCheck, allowAIGeneratedMedia).Scan(
		&policy.ChannelID, &policy.Enabled, &policy.AutoResearch, &policy.AutoGenerate,
		&policy.AutoPublish, &policy.PublishPrivacy, &policy.MaxDailyUploads,
		&policy.RequireFactCheck, &policy.AllowAIGeneratedMedia, &policy.UpdatedAt)
	if err != nil {
		writeError(w, http.StatusNotFound, "channel tidak ditemukan atau policy gagal disimpan")
		return
	}
	writeJSON(w, http.StatusOK, policy)
}
