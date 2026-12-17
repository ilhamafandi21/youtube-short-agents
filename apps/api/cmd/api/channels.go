package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

type channelRecord struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	YouTubeChannelID string    `json:"youtube_channel_id,omitempty"`
	Niche            string    `json:"niche,omitempty"`
	Language         string    `json:"language"`
	Timezone         string    `json:"timezone"`
	Status           string    `json:"status"`
	EngineWorkspaceID string   `json:"engine_workspace_id,omitempty"`
	EngineWorkspaceStatus string `json:"engine_workspace_status"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type channelRequest struct {
	Name             string `json:"name"`
	YouTubeChannelID string `json:"youtube_channel_id"`
	Niche            string `json:"niche"`
	Language         string `json:"language"`
	Timezone         string `json:"timezone"`
	Status           string `json:"status"`
}

func normalizeChannelRequest(request *channelRequest) bool {
	request.Name = strings.TrimSpace(request.Name)
	request.YouTubeChannelID = strings.TrimSpace(request.YouTubeChannelID)
	request.Niche = strings.TrimSpace(request.Niche)
	request.Language = strings.ToLower(strings.TrimSpace(request.Language))
	request.Timezone = strings.TrimSpace(request.Timezone)
	request.Status = strings.ToLower(strings.TrimSpace(request.Status))
	if request.Name == "" {
		return false
	}
	if request.Language == "" {
		request.Language = "id"
	}
	if request.Timezone == "" {
		request.Timezone = "Asia/Jakarta"
	}
	if request.Status == "" {
		request.Status = "draft"
	}
	return request.Status == "draft" || request.Status == "active" || request.Status == "paused" || request.Status == "archived"
}

func (s *server) listChannels(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT id::text, name, COALESCE(youtube_channel_id,''), COALESCE(niche,''),
		language, timezone, status, COALESCE(engine_workspace_id,''), engine_workspace_status, created_at, updated_at
		FROM channels ORDER BY created_at DESC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "gagal mengambil daftar channel")
		return
	}
	defer rows.Close()
	channels := make([]channelRecord, 0)
	for rows.Next() {
		var channel channelRecord
		if err := rows.Scan(&channel.ID, &channel.Name, &channel.YouTubeChannelID, &channel.Niche,
			&channel.Language, &channel.Timezone, &channel.Status, &channel.EngineWorkspaceID, &channel.EngineWorkspaceStatus, &channel.CreatedAt, &channel.UpdatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "gagal membaca data channel")
			return
		}
		channels = append(channels, channel)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal membaca daftar channel")
		return
	}
	writeJSON(w, http.StatusOK, channels)
}

func (s *server) createChannel(w http.ResponseWriter, r *http.Request) {
	var request channelRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	if !normalizeChannelRequest(&request) {
		writeError(w, http.StatusBadRequest, "name wajib diisi dan status harus draft, active, paused, atau archived")
		return
	}
	engineWorkspaceID := ""
	engineWorkspaceStatus := "not_configured"
	if s.engine != nil && s.engine.enabled() {
		createdID, provisionErr := s.engine.createWorkspace(r.Context(), request.Name, request.Timezone, s.localAIBaseURL, s.localAIModel, s.localTTSURL, s.localTTSVoice, s.localTTSModel)
		if provisionErr != nil {
			writeError(w, http.StatusBadGateway, "gagal membuat workspace terisolasi pada engine: "+provisionErr.Error())
			return
		}
		engineWorkspaceID = createdID
		engineWorkspaceStatus = "ready"
	}
	var channel channelRecord
	err := s.db.QueryRow(r.Context(), `INSERT INTO channels
		(name, youtube_channel_id, niche, language, timezone, status, engine_workspace_id, engine_workspace_status)
		VALUES ($1, NULLIF($2,''), NULLIF($3,''), $4, $5, $6, NULLIF($7,''), $8)
		RETURNING id::text, name, COALESCE(youtube_channel_id,''), COALESCE(niche,''),
		language, timezone, status, COALESCE(engine_workspace_id,''), engine_workspace_status, created_at, updated_at`,
		request.Name, request.YouTubeChannelID, request.Niche, request.Language, request.Timezone,
		request.Status, engineWorkspaceID, engineWorkspaceStatus).Scan(
		&channel.ID, &channel.Name, &channel.YouTubeChannelID, &channel.Niche, &channel.Language,
		&channel.Timezone, &channel.Status, &channel.EngineWorkspaceID, &channel.EngineWorkspaceStatus,
		&channel.CreatedAt, &channel.UpdatedAt)
	if err != nil {
		writeError(w, http.StatusConflict, "channel gagal dibuat; periksa apakah YouTube Channel ID sudah terdaftar")
		return
	}
	writeJSON(w, http.StatusCreated, channel)
}

func (s *server) updateChannel(w http.ResponseWriter, r *http.Request) {
	var request channelRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	if !normalizeChannelRequest(&request) {
		writeError(w, http.StatusBadRequest, "name wajib diisi dan status harus draft, active, paused, atau archived")
		return
	}
	var channel channelRecord
	err := s.db.QueryRow(r.Context(), `UPDATE channels SET name=$1, youtube_channel_id=NULLIF($2,''),
		niche=NULLIF($3,''), language=$4, timezone=$5, status=$6, updated_at=NOW()
		WHERE id=$7
		RETURNING id::text, name, COALESCE(youtube_channel_id,''), COALESCE(niche,''),
		language, timezone, status, COALESCE(engine_workspace_id,''), engine_workspace_status, created_at, updated_at`,
		request.Name, request.YouTubeChannelID, request.Niche, request.Language, request.Timezone,
		request.Status, r.PathValue("id")).Scan(
		&channel.ID, &channel.Name, &channel.YouTubeChannelID, &channel.Niche, &channel.Language,
		&channel.Timezone, &channel.Status, &channel.EngineWorkspaceID, &channel.EngineWorkspaceStatus, &channel.CreatedAt, &channel.UpdatedAt)
	if err != nil {
		writeError(w, http.StatusNotFound, "channel tidak ditemukan atau YouTube Channel ID sudah digunakan")
		return
	}
	writeJSON(w, http.StatusOK, channel)
}

func (s *server) provisionChannel(w http.ResponseWriter, r *http.Request) {
	if s.engine == nil || !s.engine.enabled() {
		writeError(w, http.StatusServiceUnavailable, "YouTube engine belum dikonfigurasi atau belum aktif")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "gagal memulai transaksi provisioning")
		return
	}
	defer tx.Rollback(r.Context())

	var channel channelRecord
	err = tx.QueryRow(r.Context(), `SELECT id::text, name, COALESCE(youtube_channel_id,''), COALESCE(niche,''),
		language, timezone, status, COALESCE(engine_workspace_id,''), engine_workspace_status, created_at, updated_at
		FROM channels WHERE id=$1 FOR UPDATE`, r.PathValue("id")).Scan(
		&channel.ID, &channel.Name, &channel.YouTubeChannelID, &channel.Niche, &channel.Language,
		&channel.Timezone, &channel.Status, &channel.EngineWorkspaceID, &channel.EngineWorkspaceStatus,
		&channel.CreatedAt, &channel.UpdatedAt)
	if err != nil {
		writeError(w, http.StatusNotFound, "channel tidak ditemukan")
		return
	}
	if channel.EngineWorkspaceID != "" && channel.EngineWorkspaceStatus == "ready" {
		if err := tx.Commit(r.Context()); err != nil {
			writeError(w, http.StatusInternalServerError, "gagal menyimpan status channel")
			return
		}
		writeJSON(w, http.StatusOK, channel)
		return
	}
	workspaceID, err := s.engine.createWorkspace(r.Context(), channel.Name, channel.Timezone, s.localAIBaseURL, s.localAIModel, s.localTTSURL, s.localTTSVoice, s.localTTSModel)
	if err != nil {
		writeError(w, http.StatusBadGateway, "gagal membuat workspace engine: "+err.Error())
		return
	}
	err = tx.QueryRow(r.Context(), `UPDATE channels SET engine_workspace_id=$1, engine_workspace_status='ready', updated_at=NOW()
		WHERE id=$2
		RETURNING id::text, name, COALESCE(youtube_channel_id,''), COALESCE(niche,''),
		language, timezone, status, COALESCE(engine_workspace_id,''), engine_workspace_status, created_at, updated_at`,
		workspaceID, channel.ID).Scan(
		&channel.ID, &channel.Name, &channel.YouTubeChannelID, &channel.Niche, &channel.Language,
		&channel.Timezone, &channel.Status, &channel.EngineWorkspaceID, &channel.EngineWorkspaceStatus,
		&channel.CreatedAt, &channel.UpdatedAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "gagal menyimpan mapping workspace channel")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal menyimpan provisioning channel")
		return
	}
	writeJSON(w, http.StatusOK, channel)
}
