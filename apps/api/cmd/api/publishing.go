package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

type productionJob struct {
	ID string
	Kind string
	Status string
	Input map[string]any
}

func (s *server) loadProductionJob(w http.ResponseWriter, r *http.Request) (productionJob, bool) {
	var job productionJob
	var raw []byte
	err := s.db.QueryRow(r.Context(), "SELECT id::text, kind, status, input FROM jobs WHERE id=$1",
		r.PathValue("id")).Scan(&job.ID, &job.Kind, &job.Status, &raw)
	if err != nil {
		writeError(w, http.StatusNotFound, "job tidak ditemukan")
		return job, false
	}
	if err := json.Unmarshal(raw, &job.Input); err != nil {
		writeError(w, http.StatusInternalServerError, "data input job tidak valid")
		return job, false
	}
	if job.Kind != "production" {
		writeError(w, http.StatusConflict, "job ini bukan job produksi")
		return job, false
	}
	return job, true
}

func (s *server) getJobContent(w http.ResponseWriter, r *http.Request) {
	job, ok := s.loadProductionJob(w, r)
	if !ok { return }
	productionID := stringValue(job.Input, "production_id")
	workspaceID := stringValue(job.Input, "engine_workspace_id")
	if productionID == "" || workspaceID == "" {
		writeError(w, http.StatusConflict, "hasil produksi belum tersedia")
		return
	}
	content, err := s.engine.getContent(r.Context(), productionID, workspaceID)
	if err != nil {
		writeError(w, http.StatusBadGateway, "gagal mengambil konten untuk review: "+err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}

func (s *server) approveJob(w http.ResponseWriter, r *http.Request) {
	var request struct { Notes string `json:"notes"` }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	job, ok := s.loadProductionJob(w, r)
	if !ok { return }
	if job.Status != "succeeded" {
		writeError(w, http.StatusConflict, "job harus selesai sebelum dapat disetujui")
		return
	}
	productionID := stringValue(job.Input, "production_id")
	workspaceID := stringValue(job.Input, "engine_workspace_id")
	if productionID == "" || workspaceID == "" {
		writeError(w, http.StatusConflict, "hasil produksi belum tersedia")
		return
	}
	result, err := s.engine.approveContent(r.Context(), productionID, workspaceID, strings.TrimSpace(request.Notes))
	if err != nil {
		writeError(w, http.StatusBadGateway, "engine menolak approval: "+err.Error())
		return
	}
	if err := checkEngineSuccess(result); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	job.Input["platform_approved"] = true
	job.Input["approval_notes"] = strings.TrimSpace(request.Notes)
	job.Input["approved_at"] = time.Now().UTC().Format(time.RFC3339)
	patch, _ := json.Marshal(job.Input)
	if _, err := s.db.Exec(r.Context(), "UPDATE jobs SET input=$1::jsonb WHERE id=$2", string(patch), job.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal menyimpan approval platform")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": job.ID, "approved": true, "engine_result": result})
}

func (s *server) publishJob(w http.ResponseWriter, r *http.Request) {
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "gagal memulai transaksi upload")
		return
	}
	defer tx.Rollback(r.Context())

	var orchestratorEnabled bool
	if err := tx.QueryRow(r.Context(), "SELECT (value->>'enabled')::boolean FROM app_settings WHERE key='orchestrator' FOR UPDATE").Scan(&orchestratorEnabled); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal membaca status Master Orchestrator")
		return
	}
	if !orchestratorEnabled {
		writeError(w, http.StatusConflict, "Master Orchestrator sedang OFF; upload baru diblokir")
		return
	}

	var job productionJob
	var raw []byte
	if err := tx.QueryRow(r.Context(), "SELECT id::text, kind, status, input FROM jobs WHERE id=$1", r.PathValue("id")).Scan(
		&job.ID, &job.Kind, &job.Status, &raw); err != nil {
		writeError(w, http.StatusNotFound, "job tidak ditemukan")
		return
	}
	if err := json.Unmarshal(raw, &job.Input); err != nil {
		writeError(w, http.StatusInternalServerError, "data input job tidak valid")
		return
	}
	if job.Kind != "production" {
		writeError(w, http.StatusConflict, "job ini bukan job produksi")
		return
	}
	if job.Status != "succeeded" {
		writeError(w, http.StatusConflict, "job harus selesai sebelum upload")
		return
	}
	if approved, _ := job.Input["platform_approved"].(bool); !approved {
		writeError(w, http.StatusConflict, "approval manusia wajib dilakukan sebelum upload")
		return
	}
	if published, _ := job.Input["published"].(bool); published {
		writeError(w, http.StatusConflict, "konten ini sudah diunggah")
		return
	}
	publishState := stringValue(job.Input, "publish_state")
	if publishState == "publishing" || publishState == "reconciliation_required" {
		writeError(w, http.StatusConflict, "status upload sebelumnya belum direkonsiliasi; upload ulang diblokir untuk mencegah duplikasi")
		return
	}
	channelID := stringValue(job.Input, "channel_id")
	workspaceID := stringValue(job.Input, "engine_workspace_id")
	productionID := stringValue(job.Input, "production_id")
	if channelID == "" || workspaceID == "" || productionID == "" {
		writeError(w, http.StatusConflict, "metadata channel atau hasil produksi belum lengkap")
		return
	}
	var channelStatus, workspaceStatus, youtubeChannelID, channelWorkspaceID string
	if err := tx.QueryRow(r.Context(), `SELECT status, engine_workspace_status, COALESCE(youtube_channel_id,''),
		COALESCE(engine_workspace_id,'') FROM channels WHERE id=$1`, channelID).Scan(
		&channelStatus, &workspaceStatus, &youtubeChannelID, &channelWorkspaceID); err != nil {
		writeError(w, http.StatusNotFound, "channel tidak ditemukan")
		return
	}
	if channelStatus != "active" || workspaceStatus != "ready" || youtubeChannelID == "" || channelWorkspaceID != workspaceID {
		writeError(w, http.StatusConflict, "channel harus aktif, terhubung ke YouTube, dan memakai workspace yang sesuai")
		return
	}

	// Persist a one-way publishing reservation before the external side effect.
	// If the process stops mid-upload, require reconciliation instead of risking duplicates.
	job.Input["publish_state"] = "publishing"
	job.Input["publish_started_at"] = time.Now().UTC().Format(time.RFC3339)
	patch, _ := json.Marshal(job.Input)
	if _, err := tx.Exec(r.Context(), "UPDATE jobs SET input=$1::jsonb WHERE id=$2", string(patch), job.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal mengunci status upload")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal mengunci status upload")
		return
	}

	privacy := stringValue(job.Input, "publish_privacy")
	if privacy != "private" && privacy != "unlisted" && privacy != "public" { privacy = "private" }
	result, publishErr := s.engine.publishContent(r.Context(), productionID, workspaceID, privacy)
	if publishErr == nil {
		publishErr = checkEngineSuccess(result)
	}
	if publishErr != nil {
		job.Input["publish_state"] = "reconciliation_required"
		job.Input["publish_error"] = publishErr.Error()
		failedPatch, _ := json.Marshal(job.Input)
		_, _ = s.db.Exec(r.Context(), "UPDATE jobs SET input=$1::jsonb WHERE id=$2", string(failedPatch), job.ID)
		writeError(w, http.StatusBadGateway, "status upload tidak pasti; rekonsiliasi manual diperlukan sebelum mencoba lagi")
		return
	}

	job.Input["published"] = true
	job.Input["publish_state"] = "published"
	job.Input["published_privacy"] = "private"
	job.Input["published_at"] = time.Now().UTC().Format(time.RFC3339)
	job.Input["publish_result"] = result
	patch, _ = json.Marshal(job.Input)
	if _, err := s.db.Exec(r.Context(), "UPDATE jobs SET input=$1::jsonb WHERE id=$2", string(patch), job.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "upload berhasil tetapi status platform gagal disimpan; jangan unggah ulang")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": job.ID, "published": true, "privacy": "private", "engine_result": result})
}

func checkEngineSuccess(raw json.RawMessage) error {
	var envelope struct {
		Success *bool `json:"success"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil { return err }
	if envelope.Success != nil && !*envelope.Success {
		if envelope.Error == "" { envelope.Error = "engine operation failed" }
		return errors.New(envelope.Error)
	}
	return nil
}
