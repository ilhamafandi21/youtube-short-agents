package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

type channelEngineWorkspace struct {
	Status string
	WorkspaceStatus string
	WorkspaceID string
}

func (s *server) channelEngineWorkspace(r *http.Request, channelID string) (channelEngineWorkspace, error) {
	var channel channelEngineWorkspace
	err := s.db.QueryRow(r.Context(), `SELECT status, engine_workspace_status, COALESCE(engine_workspace_id,'')
		FROM channels WHERE id=$1`, channelID).Scan(&channel.Status, &channel.WorkspaceStatus, &channel.WorkspaceID)
	return channel, err
}

func (s *server) listChannelIdeas(w http.ResponseWriter, r *http.Request) {
	channelID := r.PathValue("id")
	channel, err := s.channelEngineWorkspace(r, channelID)
	if err != nil {
		writeError(w, http.StatusNotFound, "channel tidak ditemukan")
		return
	}
	if channel.Status == "archived" || channel.WorkspaceStatus != "ready" || channel.WorkspaceID == "" || s.engine == nil || !s.engine.enabled() {
		writeError(w, http.StatusConflict, "workspace engine channel belum siap")
		return
	}
	dashboard, err := s.engine.getWorkspaceDashboard(r.Context(), channel.WorkspaceID)
	if err != nil {
		writeError(w, http.StatusBadGateway, "gagal mengambil ide dari workspace channel")
		return
	}
	var payload struct {
		Ideas json.RawMessage `json:"ideas"`
	}
	if err := json.Unmarshal(dashboard, &payload); err != nil {
		writeError(w, http.StatusBadGateway, "format dashboard engine tidak valid")
		return
	}
	if len(payload.Ideas) == 0 || string(payload.Ideas) == "null" {
		payload.Ideas = json.RawMessage("[]")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload.Ideas)
}

func (s *server) createChannelIdea(w http.ResponseWriter, r *http.Request) {
	channelID := r.PathValue("id")
	channel, err := s.channelEngineWorkspace(r, channelID)
	if err != nil {
		writeError(w, http.StatusNotFound, "channel tidak ditemukan")
		return
	}
	if channel.Status == "archived" || channel.WorkspaceStatus != "ready" || channel.WorkspaceID == "" || s.engine == nil || !s.engine.enabled() {
		writeError(w, http.StatusConflict, "workspace engine channel belum siap")
		return
	}
	var input map[string]any
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	topic := strings.TrimSpace(stringValue(input, "topic"))
	if topic == "" || len([]rune(topic)) > 200 {
		writeError(w, http.StatusBadRequest, "topic wajib diisi dan maksimal 200 karakter")
		return
	}
	input["topic"] = topic
	result, err := s.engine.createWorkspaceIdea(r.Context(), channel.WorkspaceID, input)
	if err != nil {
		writeError(w, http.StatusBadGateway, "engine gagal menyimpan ide channel")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write(result)
}

func (s *server) updateChannelIdea(w http.ResponseWriter, r *http.Request) {
	channelID := r.PathValue("id")
	channel, err := s.channelEngineWorkspace(r, channelID)
	if err != nil {
		writeError(w, http.StatusNotFound, "channel tidak ditemukan")
		return
	}
	if channel.Status == "archived" || channel.WorkspaceStatus != "ready" || channel.WorkspaceID == "" || s.engine == nil || !s.engine.enabled() {
		writeError(w, http.StatusConflict, "workspace engine channel belum siap")
		return
	}
	var input map[string]any
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	if topic, ok := input["topic"]; ok {
		value, valid := topic.(string)
		if !valid || strings.TrimSpace(value) == "" || len([]rune(strings.TrimSpace(value))) > 200 {
			writeError(w, http.StatusBadRequest, "topic harus berupa teks dengan panjang 1 sampai 200 karakter")
			return
		}
		input["topic"] = strings.TrimSpace(value)
	}
	result, err := s.engine.updateWorkspaceIdea(r.Context(), channel.WorkspaceID, r.PathValue("ideaID"), input)
	if err != nil {
		writeError(w, http.StatusBadGateway, "engine gagal memperbarui ide channel")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(result)
}

func (s *server) generateChannelIdea(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Length string `json:"length"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil && !errors.Is(err, http.ErrBodyReadAfterClose) {
		writeError(w, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	request.Length = strings.ToLower(strings.TrimSpace(request.Length))
	if request.Length == "" { request.Length = "medium" }
	if request.Length != "short" && request.Length != "medium" && request.Length != "long" {
		writeError(w, http.StatusBadRequest, "length harus short, medium, atau long")
		return
	}

	tx, err := s.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "gagal memulai transaksi")
		return
	}
	defer tx.Rollback(r.Context())
	var enabled bool
	if err := tx.QueryRow(r.Context(), "SELECT (value->>'enabled')::boolean FROM app_settings WHERE key='orchestrator' FOR UPDATE").Scan(&enabled); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal membaca status Master Orchestrator")
		return
	}
	if !enabled {
		writeError(w, http.StatusConflict, "Master Orchestrator sedang OFF; pembuatan job diblokir")
		return
	}
	var channelStatus, workspaceStatus, workspaceID string
	if err := tx.QueryRow(r.Context(), `SELECT status, engine_workspace_status, COALESCE(engine_workspace_id,'')
		FROM channels WHERE id=$1`, r.PathValue("id")).Scan(&channelStatus, &workspaceStatus, &workspaceID); err != nil {
		writeError(w, http.StatusNotFound, "channel tidak ditemukan")
		return
	}
	if channelStatus != "active" || workspaceStatus != "ready" || workspaceID == "" || s.engine == nil || !s.engine.enabled() {
		writeError(w, http.StatusConflict, "channel harus aktif dan workspace engine harus siap")
		return
	}
	result, err := s.engine.generateWorkspaceIdea(r.Context(), workspaceID, r.PathValue("ideaID"), request.Length)
	if err != nil {
		writeError(w, http.StatusBadGateway, "engine gagal memulai produksi dari ide")
		return
	}
	var envelope struct {
		Success bool `json:"success"`
		Error string `json:"error"`
		Result struct {
			ID string `json:"id"`
			JobID string `json:"jobId"`
		} `json:"result"`
	}
	if err := json.Unmarshal(result, &envelope); err != nil || !envelope.Success {
		writeError(w, http.StatusBadGateway, "respons engine untuk job ide tidak valid")
		return
	}
	engineJobID := strings.TrimSpace(envelope.Result.ID)
	if engineJobID == "" { engineJobID = strings.TrimSpace(envelope.Result.JobID) }
	if engineJobID == "" {
		writeError(w, http.StatusBadGateway, "engine tidak mengembalikan job ID")
		return
	}
	input, _ := json.Marshal(map[string]any{
		"channel_id": r.PathValue("id"),
		"engine_workspace_id": workspaceID,
		"engine_job_id": engineJobID,
		"idea_id": r.PathValue("ideaID"),
		"source": "idea",
		"length": request.Length,
	})
	var job jobResponse
	var raw []byte
	if err := tx.QueryRow(r.Context(), `INSERT INTO jobs (kind,status,input)
		VALUES ('production','dispatched',$1::jsonb)
		RETURNING id::text, kind, status, input, created_at`, string(input)).Scan(
		&job.ID, &job.Kind, &job.Status, &raw, &job.CreatedAt); err != nil {
		writeError(w, http.StatusInternalServerError, "engine menerima job tetapi platform gagal mencatatnya")
		return
	}
	_ = json.Unmarshal(raw, &job.Input)
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "job diterima engine tetapi transaksi platform gagal disimpan")
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func parseIdeaList(payload json.RawMessage) ([]json.RawMessage, error) {
	var result struct { Ideas []json.RawMessage `json:"ideas"` }
	if err := json.Unmarshal(payload, &result); err != nil { return nil, err }
	if result.Ideas == nil { result.Ideas = []json.RawMessage{} }
	return result.Ideas, nil
}

var _ = time.Time{}
