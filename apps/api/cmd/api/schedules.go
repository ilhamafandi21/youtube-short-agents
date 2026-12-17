package main

import (
	"database/sql"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

type scheduleRecord struct {
	ID string `json:"id"`
	ChannelID string `json:"channel_id"`
	ChannelName string `json:"channel_name"`
	IntervalMinutes int `json:"interval_minutes"`
	Enabled bool `json:"enabled"`
	Input map[string]any `json:"input"`
	NextRunAt time.Time `json:"next_run_at"`
	LastRunAt *time.Time `json:"last_run_at,omitempty"`
	LastJobID *string `json:"last_job_id,omitempty"`
	LastError string `json:"last_error,omitempty"`
}

type scheduleRequest struct {
	ChannelID string `json:"channel_id"`
	IntervalMinutes int `json:"interval_minutes"`
	Enabled bool `json:"enabled"`
	Input map[string]any `json:"input"`
}

func validScheduleInterval(minutes int) bool {
	return minutes >= 120 && minutes <= 43200
}

func (s *server) listSchedules(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `SELECT sc.id::text, sc.channel_id::text, ch.name, sc.interval_minutes,
		sc.enabled, sc.input, sc.next_run_at, sc.last_run_at, sc.last_job_id::text, COALESCE(sc.last_error,'')
		FROM schedules sc JOIN channels ch ON ch.id=sc.channel_id
		ORDER BY sc.created_at DESC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "gagal mengambil jadwal")
		return
	}
	defer rows.Close()
	result := make([]scheduleRecord, 0)
	for rows.Next() {
		var item scheduleRecord
		var raw []byte
		var lastRun sql.NullTime
		var lastJob sql.NullString
		if err := rows.Scan(&item.ID, &item.ChannelID, &item.ChannelName, &item.IntervalMinutes,
			&item.Enabled, &raw, &item.NextRunAt, &lastRun, &lastJob, &item.LastError); err != nil {
			writeError(w, http.StatusInternalServerError, "gagal membaca jadwal")
			return
		}
		if err := json.Unmarshal(raw, &item.Input); err != nil {
			writeError(w, http.StatusInternalServerError, "data input jadwal tidak valid")
			return
		}
		if lastRun.Valid { item.LastRunAt = &lastRun.Time }
		if lastJob.Valid { item.LastJobID = &lastJob.String }
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal membaca daftar jadwal")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *server) createSchedule(w http.ResponseWriter, r *http.Request) {
	var request scheduleRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	request.ChannelID = strings.TrimSpace(request.ChannelID)
	if request.ChannelID == "" || !validScheduleInterval(request.IntervalMinutes) {
		writeError(w, http.StatusBadRequest, "channel_id wajib diisi dan interval harus 120 sampai 43200 menit")
		return
	}
	if request.Input == nil { request.Input = map[string]any{} }
	if requestedLength := strings.ToLower(strings.TrimSpace(stringValue(request.Input, "length"))); requestedLength != "" && requestedLength != "short" {
		writeError(w, http.StatusBadRequest, "jadwal YouTube Shorts hanya mendukung length=short")
		return
	}
	request.Input["length"] = "short"
	if strings.TrimSpace(stringValue(request.Input, "topic")) == "" && !s.channelAutoResearchEnabled(r.Context(), request.ChannelID) {
		writeError(w, http.StatusBadRequest, "input.topic wajib diisi kecuali auto_research aktif pada channel")
		return
	}
	var channelStatus, workspaceStatus string
	if err := s.db.QueryRow(r.Context(), "SELECT status, engine_workspace_status FROM channels WHERE id=$1",
		request.ChannelID).Scan(&channelStatus, &workspaceStatus); err != nil {
		writeError(w, http.StatusNotFound, "channel tidak ditemukan")
		return
	}
	if channelStatus != "active" || workspaceStatus != "ready" {
		writeError(w, http.StatusConflict, "jadwal hanya dapat dibuat untuk channel aktif dengan workspace engine siap")
		return
	}
	raw, err := json.Marshal(request.Input)
	if err != nil {
		writeError(w, http.StatusBadRequest, "input jadwal tidak dapat diproses")
		return
	}
	var id string
	err = s.db.QueryRow(r.Context(), `INSERT INTO schedules (channel_id, interval_minutes, enabled, input, next_run_at)
		VALUES ($1,$2,$3,$4::jsonb,NOW()+make_interval(mins => $2))
		RETURNING id::text`, request.ChannelID, request.IntervalMinutes, request.Enabled, string(raw)).Scan(&id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "gagal menyimpan jadwal")
		return
	}
	item, err := s.getSchedule(r, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "jadwal tersimpan tetapi gagal dibaca kembali")
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *server) updateSchedule(w http.ResponseWriter, r *http.Request) {
	var request struct {
		IntervalMinutes *int `json:"interval_minutes"`
		Enabled *bool `json:"enabled"`
		Input map[string]any `json:"input"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	if request.IntervalMinutes == nil || !validScheduleInterval(*request.IntervalMinutes) || request.Enabled == nil {
		writeError(w, http.StatusBadRequest, "interval_minutes (120-43200) dan enabled wajib diisi")
		return
	}
	if request.Input == nil {
		writeError(w, http.StatusBadRequest, "input.topic wajib diisi")
		return
	}
	if requestedLength := strings.ToLower(strings.TrimSpace(stringValue(request.Input, "length"))); requestedLength != "" && requestedLength != "short" {
		writeError(w, http.StatusBadRequest, "jadwal YouTube Shorts hanya mendukung length=short")
		return
	}
	request.Input["length"] = "short"
	var channelID string
	if err := s.db.QueryRow(r.Context(), "SELECT channel_id::text FROM schedules WHERE id=$1", r.PathValue("id")).Scan(&channelID); err != nil {
		writeError(w, http.StatusNotFound, "jadwal tidak ditemukan")
		return
	}
	if strings.TrimSpace(stringValue(request.Input, "topic")) == "" && !s.channelAutoResearchEnabled(r.Context(), channelID) {
		writeError(w, http.StatusBadRequest, "input.topic wajib diisi kecuali auto_research aktif pada channel")
		return
	}
	raw, err := json.Marshal(request.Input)
	if err != nil {
		writeError(w, http.StatusBadRequest, "input jadwal tidak dapat diproses")
		return
	}
	tag, err := s.db.Exec(r.Context(), `UPDATE schedules SET interval_minutes=$1, enabled=$2, input=$3::jsonb,
		next_run_at=NOW()+make_interval(mins => $1), last_error=NULL, updated_at=NOW()
		WHERE id=$4`, *request.IntervalMinutes, *request.Enabled, string(raw), r.PathValue("id"))
	if err != nil || tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "jadwal tidak ditemukan atau gagal diperbarui")
		return
	}
	item, err := s.getSchedule(r, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "jadwal diperbarui tetapi gagal dibaca kembali")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *server) deleteSchedule(w http.ResponseWriter, r *http.Request) {
	tag, err := s.db.Exec(r.Context(), "DELETE FROM schedules WHERE id=$1", r.PathValue("id"))
	if err != nil || tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "jadwal tidak ditemukan")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) getSchedule(r *http.Request, id string) (scheduleRecord, error) {
	var item scheduleRecord
	var raw []byte
	var lastRun sql.NullTime
	var lastJob sql.NullString
	err := s.db.QueryRow(r.Context(), `SELECT sc.id::text, sc.channel_id::text, ch.name, sc.interval_minutes,
		sc.enabled, sc.input, sc.next_run_at, sc.last_run_at, sc.last_job_id::text, COALESCE(sc.last_error,'')
		FROM schedules sc JOIN channels ch ON ch.id=sc.channel_id WHERE sc.id=$1`, id).Scan(
		&item.ID, &item.ChannelID, &item.ChannelName, &item.IntervalMinutes, &item.Enabled,
		&raw, &item.NextRunAt, &lastRun, &lastJob, &item.LastError)
	if err != nil { return item, err }
	if err := json.Unmarshal(raw, &item.Input); err != nil { return item, err }
	if lastRun.Valid { item.LastRunAt = &lastRun.Time }
	if lastJob.Valid { item.LastJobID = &lastJob.String }
	return item, nil
}

func (s *server) channelAutoResearchEnabled(ctx context.Context, channelID string) bool {
	var enabled bool
	err := s.db.QueryRow(ctx, `SELECT enabled AND auto_research AND auto_generate FROM channel_automation_policies WHERE channel_id=$1`, channelID).Scan(&enabled)
	return err == nil && enabled
}
