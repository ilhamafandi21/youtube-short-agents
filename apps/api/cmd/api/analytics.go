package main

import (
	"net/http"
	"strings"
)

func (s *server) getChannelAnalytics(w http.ResponseWriter, r *http.Request) {
	var channelStatus, workspaceStatus, workspaceID, youtubeChannelID string
	err := s.db.QueryRow(r.Context(), `SELECT status, engine_workspace_status,
		COALESCE(engine_workspace_id,''), COALESCE(youtube_channel_id,'')
		FROM channels WHERE id=$1`, r.PathValue("id")).Scan(
		&channelStatus, &workspaceStatus, &workspaceID, &youtubeChannelID)
	if err != nil {
		writeError(w, http.StatusNotFound, "channel tidak ditemukan")
		return
	}
	if channelStatus == "archived" || workspaceStatus != "ready" || workspaceID == "" ||
		youtubeChannelID == "" || s.engine == nil || !s.engine.enabled() {
		writeError(w, http.StatusConflict, "channel harus terhubung ke YouTube dan workspace engine harus siap")
		return
	}
	refresh := strings.TrimSpace(r.URL.Query().Get("refresh")) == "1"
	result, err := s.engine.getWorkspaceChannelAnalytics(r.Context(), workspaceID, refresh)
	if err != nil {
		writeError(w, http.StatusBadGateway, "gagal mengambil analytics channel dari YouTube")
		return
	}
	if err := s.storeChannelAnalyticsSnapshot(r, r.PathValue("id"), result); err != nil {
		writeError(w, http.StatusInternalServerError, "analytics berhasil diambil tetapi gagal disimpan sebagai snapshot")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(result)
}

func (s *server) getChannelVideoAnalytics(w http.ResponseWriter, r *http.Request) {
	var channelStatus, workspaceStatus, workspaceID, youtubeChannelID string
	err := s.db.QueryRow(r.Context(), `SELECT status, engine_workspace_status,
		COALESCE(engine_workspace_id,''), COALESCE(youtube_channel_id,'')
		FROM channels WHERE id=$1`, r.PathValue("id")).Scan(
		&channelStatus, &workspaceStatus, &workspaceID, &youtubeChannelID)
	if err != nil {
		writeError(w, http.StatusNotFound, "channel tidak ditemukan")
		return
	}
	if channelStatus == "archived" || workspaceStatus != "ready" || workspaceID == "" ||
		youtubeChannelID == "" || s.engine == nil || !s.engine.enabled() {
		writeError(w, http.StatusConflict, "channel harus terhubung ke YouTube dan workspace engine harus siap")
		return
	}
	result, err := s.engine.getWorkspaceVideoAnalytics(r.Context(), workspaceID, true)
	if err != nil {
		writeError(w, http.StatusBadGateway, "gagal mengambil performa video dari workspace channel")
		return
	}
	validated, validationErr := validateVideoAnalyticsPayload(result)
	if validationErr != nil {
		writeError(w, http.StatusBadGateway, "format analytics video dari engine tidak valid: "+validationErr.Error())
		return
	}
	result = validated
	if err := s.storeVideoAnalyticsSnapshots(r, r.PathValue("id"), result); err != nil {
		writeError(w, http.StatusInternalServerError, "analytics video berhasil diambil tetapi gagal disimpan")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(result)
}
