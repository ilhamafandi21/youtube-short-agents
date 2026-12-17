package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type server struct {
	db *pgxpool.Pool
	engine *engineClient
	artifactDir string
	oauthClientID string
	oauthClientSecret string
	oauthRedirectURL string
	oauthHTTPClient *http.Client
	googleTokenURL string
	googleChannelsURL string
	localAIBaseURL string
	localAIModel string
	localTTSURL string
	localTTSVoice string
	localTTSModel string
}

type jobRequest struct {
	Kind      string         `json:"kind"`
	ChannelID string         `json:"channel_id"`
	Input     map[string]any `json:"input"`
}

type jobResponse struct {
	ID          string         `json:"id"`
	Kind        string         `json:"kind"`
	Status      string         `json:"status"`
	Input       map[string]any `json:"input"`
	CreatedAt   time.Time      `json:"created_at"`
	EngineStatus string        `json:"engine_status,omitempty"`
	Stage       string         `json:"stage,omitempty"`
	Progress    *int           `json:"progress,omitempty"`
	Title       string         `json:"title,omitempty"`
	Error       string         `json:"error,omitempty"`
	EngineSyncError string     `json:"engine_sync_error,omitempty"`
	ArtifactAvailable bool     `json:"artifact_available,omitempty"`
	ArtifactURL string         `json:"artifact_url,omitempty"`
}

var allowedJobKinds = map[string]bool{
	"research": true, "strategy": true, "script": true,
	"visual": true, "production": true, "seo": true, "analytics": true,
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		resp, err := http.Get("http://127.0.0.1:8080/healthz")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		_ = resp.Body.Close()
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL wajib diisi")
	}

	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		log.Fatalf("gagal membuat koneksi database: %v", err)
	}
	defer db.Close()
	if err := waitForDatabase(ctx, db); err != nil {
		log.Fatalf("database tidak siap: %v", err)
	}
	if err := migrate(ctx, db); err != nil {
		log.Fatalf("migrasi database gagal: %v", err)
	}

	localTTSURL := strings.TrimSpace(os.Getenv("KOKORO_TTS_URL"))
	if localTTSURL == "" { localTTSURL = strings.TrimSpace(os.Getenv("LOCAL_TTS_URL")) }
	oauthRedirectURL := strings.TrimSpace(os.Getenv("GOOGLE_OAUTH_REDIRECT_URL"))
	if oauthRedirectURL == "" {
		oauthRedirectURL = "http://localhost:3000/api/v1/oauth/google/callback"
	}
	s := &server{
		db: db,
		engine: newEngineClient(os.Getenv("YOUTUBE_AGENT_URL"), os.Getenv("YOUTUBE_AGENT_API_KEY")),
		artifactDir: strings.TrimSpace(os.Getenv("ARTIFACTS_DIR")),
		oauthClientID: strings.TrimSpace(os.Getenv("GOOGLE_OAUTH_CLIENT_ID")),
		oauthClientSecret: strings.TrimSpace(os.Getenv("GOOGLE_OAUTH_CLIENT_SECRET")),
		oauthRedirectURL: oauthRedirectURL,
		oauthHTTPClient: &http.Client{Timeout: 20 * time.Second},
		googleTokenURL: "https://oauth2.googleapis.com/token",
		googleChannelsURL: "https://www.googleapis.com/youtube/v3/channels",
		localAIBaseURL: strings.TrimSpace(os.Getenv("LOCAL_AI_BASE_URL")),
		localAIModel: strings.TrimSpace(os.Getenv("LOCAL_AI_MODEL")),
		localTTSURL: localTTSURL,
		localTTSVoice: strings.TrimSpace(os.Getenv("LOCAL_TTS_VOICE")),
		localTTSModel: strings.TrimSpace(os.Getenv("LOCAL_TTS_MODEL")),
	}
	if s.artifactDir == "" { s.artifactDir = "/var/lib/youtube-short-agents/artifacts" }
	schedulerInterval := 30 * time.Second
	if configured := strings.TrimSpace(os.Getenv("PLATFORM_SCHEDULER_INTERVAL")); configured != "" {
		if parsed, parseErr := time.ParseDuration(configured); parseErr == nil && parsed > 0 {
			schedulerInterval = parsed
		} else {
			log.Printf("PLATFORM_SCHEDULER_INTERVAL tidak valid; menggunakan default %s", schedulerInterval)
		}
	}
	go s.runPlatformScheduler(ctx, schedulerInterval)
	if s.engine.enabled() {
		pollInterval := 15 * time.Second
		if configured := strings.TrimSpace(os.Getenv("ENGINE_STATUS_POLL_INTERVAL")); configured != "" {
			if parsed, parseErr := time.ParseDuration(configured); parseErr == nil && parsed > 0 {
				pollInterval = parsed
			} else {
				log.Printf("ENGINE_STATUS_POLL_INTERVAL tidak valid; menggunakan default %s", pollInterval)
			}
		}
		go s.runEngineStatusPoller(ctx, pollInterval)
		analyticsInterval := 6 * time.Hour
		if configured := strings.TrimSpace(os.Getenv("ANALYTICS_COLLECTION_INTERVAL")); configured != "" {
			if parsed, parseErr := time.ParseDuration(configured); parseErr == nil && parsed > 0 {
				analyticsInterval = parsed
			} else {
				log.Printf("ANALYTICS_COLLECTION_INTERVAL tidak valid; menggunakan default %s", analyticsInterval)
			}
		}
		go s.runAnalyticsCollector(ctx, analyticsInterval)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /api/v1/system/status", s.systemStatus)
	mux.HandleFunc("GET /api/v1/orchestrator", s.getOrchestrator)
	mux.HandleFunc("PUT /api/v1/orchestrator", s.updateOrchestrator)
	mux.HandleFunc("GET /api/v1/channels", s.listChannels)
	mux.HandleFunc("POST /api/v1/channels", s.createChannel)
	mux.HandleFunc("PUT /api/v1/channels/{id}", s.updateChannel)
	mux.HandleFunc("GET /api/v1/channels/{id}/analytics", s.getChannelAnalytics)
	mux.HandleFunc("GET /api/v1/channels/{id}/analytics/videos", s.getChannelVideoAnalytics)
	mux.HandleFunc("GET /api/v1/channels/{id}/analytics/videos/history", s.getChannelVideoAnalyticsHistory)
	mux.HandleFunc("GET /api/v1/channels/{id}/automation/cadence/history", s.getAdaptiveCadenceHistory)
	mux.HandleFunc("GET /api/v1/channels/{id}/analytics/history", s.getChannelAnalyticsHistory)
	mux.HandleFunc("GET /api/v1/channels/{id}/strategy", s.getChannelStrategy)
	mux.HandleFunc("GET /api/v1/channels/{id}/automation-policy", s.getChannelAutomationPolicy)
	mux.HandleFunc("PUT /api/v1/channels/{id}/automation-policy", s.updateChannelAutomationPolicy)
	mux.HandleFunc("PUT /api/v1/channels/{id}/strategy", s.saveChannelStrategy)
	mux.HandleFunc("GET /api/v1/channels/{id}/ideas", s.listChannelIdeas)
	mux.HandleFunc("POST /api/v1/channels/{id}/ideas", s.createChannelIdea)
	mux.HandleFunc("PATCH /api/v1/channels/{id}/ideas/{ideaID}", s.updateChannelIdea)
	mux.HandleFunc("POST /api/v1/channels/{id}/ideas/{ideaID}/generate", s.generateChannelIdea)
	mux.HandleFunc("POST /api/v1/channels/{id}/provision", s.provisionChannel)
	mux.HandleFunc("POST /api/v1/channels/{id}/oauth/start", s.startYouTubeOAuth)
	mux.HandleFunc("GET /api/v1/oauth/google/callback", s.googleOAuthCallback)
	mux.HandleFunc("GET /api/v1/jobs", s.listJobs)
	mux.HandleFunc("GET /api/v1/jobs/{id}", s.getJob)
	mux.HandleFunc("GET /api/v1/jobs/{id}/artifact", s.getJobArtifact)
	mux.HandleFunc("GET /api/v1/jobs/{id}/content", s.getJobContent)
	mux.HandleFunc("POST /api/v1/jobs/{id}/approve", s.approveJob)
	mux.HandleFunc("POST /api/v1/jobs/{id}/publish", s.publishJob)
	mux.HandleFunc("POST /api/v1/jobs/{id}/resume", s.resumeJob)
	mux.HandleFunc("POST /api/v1/jobs/{id}/cancel", s.cancelJob)
	mux.HandleFunc("POST /api/v1/jobs", s.createJob)
	mux.HandleFunc("GET /api/v1/schedules", s.listSchedules)
	mux.HandleFunc("POST /api/v1/schedules", s.createSchedule)
	mux.HandleFunc("PUT /api/v1/schedules/{id}", s.updateSchedule)
	mux.HandleFunc("DELETE /api/v1/schedules/{id}", s.deleteSchedule)

	httpServer := &http.Server{
		Addr: ":8080", Handler: cors(requireAPIToken(mux, os.Getenv("API_AUTH_TOKEN")), os.Getenv("CORS_ALLOWED_ORIGINS")),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		log.Printf("Go control API berjalan pada %s", httpServer.Addr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP server gagal: %v", err)
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown API: %v", err)
	}
}

func waitForDatabase(ctx context.Context, db *pgxpool.Pool) error {
	for attempt := 1; attempt <= 30; attempt++ {
		if err := db.Ping(ctx); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return errors.New("batas waktu koneksi database terlampaui")
}

func migrate(ctx context.Context, db *pgxpool.Pool) error {
	statements := []string{
		"CREATE EXTENSION IF NOT EXISTS pgcrypto",
		`CREATE TABLE IF NOT EXISTS app_settings (
			key TEXT PRIMARY KEY,
			value JSONB NOT NULL,
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS jobs (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			kind TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'queued',
			input JSONB NOT NULL DEFAULT '{}'::jsonb,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS channels (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			name TEXT NOT NULL,
			youtube_channel_id TEXT UNIQUE,
			niche TEXT,
			language TEXT NOT NULL DEFAULT 'id',
			timezone TEXT NOT NULL DEFAULT 'Asia/Jakarta',
			status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','active','paused','archived')),
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`ALTER TABLE channels ADD COLUMN IF NOT EXISTS engine_workspace_id TEXT`,
		`ALTER TABLE channels ADD COLUMN IF NOT EXISTS engine_workspace_status TEXT NOT NULL DEFAULT 'not_configured'`,
		`CREATE TABLE IF NOT EXISTS channel_analytics_snapshots (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			channel_id UUID NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
			captured_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			channel_views BIGINT,
			subscribers BIGINT,
			subscribers_hidden BOOLEAN NOT NULL DEFAULT false,
			video_count BIGINT,
			recent_views BIGINT,
			watch_hours NUMERIC(14,2),
			subscribers_gained BIGINT,
			subscribers_lost BIGINT,
			net_subscribers BIGINT,
			recent_available BOOLEAN NOT NULL DEFAULT false,
			recent_reason TEXT,
			source JSONB NOT NULL DEFAULT '{}'::jsonb
		)`,
		`CREATE INDEX IF NOT EXISTS channel_analytics_history_idx ON channel_analytics_snapshots (channel_id, captured_at DESC)`,
		`CREATE TABLE IF NOT EXISTS video_analytics_snapshots (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			channel_id UUID NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
			video_id TEXT NOT NULL,
			title TEXT,
			published_at TIMESTAMPTZ,
			reporting_start DATE NOT NULL,
			reporting_end DATE NOT NULL CHECK (reporting_end >= reporting_start),
			collected_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			analyzed_at TIMESTAMPTZ,
			views BIGINT,
			impressions BIGINT,
			average_ctr NUMERIC(12,6),
			total_watch_time_minutes NUMERIC(16,2),
			average_view_duration_seconds NUMERIC(14,3),
			average_view_percentage NUMERIC(12,6),
			engagement_rate NUMERIC(12,6),
			likes BIGINT,
			comments BIGINT,
			subscribers_gained BIGINT,
			subscribers_lost BIGINT,
			net_subscribers BIGINT,
			performance_score NUMERIC(8,3),
			learning_status TEXT NOT NULL DEFAULT 'pending' CHECK (learning_status IN ('pending','running','failed','completed')),
			learning_attempts INTEGER NOT NULL DEFAULT 0,
			learning_last_attempt_at TIMESTAMPTZ,
			learning_last_error TEXT,
			raw_payload JSONB NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			UNIQUE (channel_id, video_id, reporting_start, reporting_end)
		)`,
		`CREATE INDEX IF NOT EXISTS video_analytics_history_idx ON video_analytics_snapshots (channel_id, reporting_end DESC, collected_at DESC)`,
		`ALTER TABLE video_analytics_snapshots ADD COLUMN IF NOT EXISTS learning_status TEXT NOT NULL DEFAULT 'pending'`,
		`ALTER TABLE video_analytics_snapshots ADD COLUMN IF NOT EXISTS learning_attempts INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE video_analytics_snapshots ADD COLUMN IF NOT EXISTS learning_last_attempt_at TIMESTAMPTZ`,
		`ALTER TABLE video_analytics_snapshots ADD COLUMN IF NOT EXISTS learning_last_error TEXT`,
		`CREATE TABLE IF NOT EXISTS oauth_states (
			state_hash TEXT PRIMARY KEY,
			channel_id UUID NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
			expires_at TIMESTAMPTZ NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS schedules (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			channel_id UUID NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
			kind TEXT NOT NULL DEFAULT 'production' CHECK (kind='production'),
			input JSONB NOT NULL DEFAULT '{}'::jsonb,
			interval_minutes INTEGER NOT NULL CHECK (interval_minutes >= 120),
			enabled BOOLEAN NOT NULL DEFAULT false,
			next_run_at TIMESTAMPTZ NOT NULL,
			last_run_at TIMESTAMPTZ,
			last_job_id UUID REFERENCES jobs(id) ON DELETE SET NULL,
			last_error TEXT,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS schedules_due_idx ON schedules (enabled, next_run_at)`,
		`CREATE TABLE IF NOT EXISTS adaptive_cadence_adjustments (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			channel_id UUID NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
			schedule_id UUID NOT NULL REFERENCES schedules(id) ON DELETE CASCADE,
			previous_interval_minutes INTEGER NOT NULL,
			new_interval_minutes INTEGER NOT NULL,
			previous_median_score NUMERIC(8,3) NOT NULL,
			current_median_score NUMERIC(8,3) NOT NULL,
			sample_count INTEGER NOT NULL CHECK (sample_count >= 3),
			previous_reporting_start DATE NOT NULL,
			previous_reporting_end DATE NOT NULL,
			current_reporting_start DATE NOT NULL,
			current_reporting_end DATE NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			UNIQUE (schedule_id, previous_reporting_start, previous_reporting_end, current_reporting_start, current_reporting_end)
		)`,
		`CREATE INDEX IF NOT EXISTS adaptive_cadence_channel_history_idx ON adaptive_cadence_adjustments (channel_id, created_at DESC)`,
		`CREATE TABLE IF NOT EXISTS channel_automation_policies (
			channel_id UUID PRIMARY KEY REFERENCES channels(id) ON DELETE CASCADE,
			enabled BOOLEAN NOT NULL DEFAULT false,
			auto_research BOOLEAN NOT NULL DEFAULT true,
			auto_generate BOOLEAN NOT NULL DEFAULT true,
			auto_publish BOOLEAN NOT NULL DEFAULT true,
			publish_privacy TEXT NOT NULL DEFAULT 'private' CHECK (publish_privacy IN ('private','unlisted','public')),
			max_daily_uploads INTEGER NOT NULL DEFAULT 3 CHECK (max_daily_uploads BETWEEN 1 AND 20),
			require_fact_check BOOLEAN NOT NULL DEFAULT true,
			allow_ai_generated_media BOOLEAN NOT NULL DEFAULT false,
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`ALTER TABLE channel_automation_policies ADD COLUMN IF NOT EXISTS allow_ai_generated_media BOOLEAN NOT NULL DEFAULT false`,
		`INSERT INTO app_settings (key, value)
			VALUES ('orchestrator', '{"enabled": false}'::jsonb)
			ON CONFLICT (key) DO NOTHING`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.db.Ping(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unhealthy"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "control-api"})
}

func (s *server) systemStatus(w http.ResponseWriter, r *http.Request) {
	var raw []byte
	if err := s.db.QueryRow(r.Context(), "SELECT value FROM app_settings WHERE key='orchestrator'").Scan(&raw); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal membaca status orchestrator")
		return
	}
	var config struct{ Enabled bool `json:"enabled"` }
	if err := json.Unmarshal(raw, &config); err != nil {
		writeError(w, http.StatusInternalServerError, "konfigurasi orchestrator tidak valid")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"api": "ok", "database": "ok", "orchestrator_enabled": config.Enabled,
		"execution_service": map[bool]string{true: "configured", false: "not_configured"}[s.engine.enabled()], "queue": "not_connected",
	})
}

func (s *server) getOrchestrator(w http.ResponseWriter, r *http.Request) {
	var raw []byte
	if err := s.db.QueryRow(r.Context(), "SELECT value FROM app_settings WHERE key='orchestrator'").Scan(&raw); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal membaca konfigurasi")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *server) updateOrchestrator(w http.ResponseWriter, r *http.Request) {
	var request struct{ Enabled *bool `json:"enabled"` }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil || request.Enabled == nil {
		writeError(w, http.StatusBadRequest, "field enabled wajib berupa boolean")
		return
	}
	payload, _ := json.Marshal(map[string]bool{"enabled": *request.Enabled})
	_, err := s.db.Exec(r.Context(),
		"UPDATE app_settings SET value=$1::jsonb, updated_at=NOW() WHERE key='orchestrator'", string(payload))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "gagal menyimpan konfigurasi")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": *request.Enabled})
}

func (s *server) createJob(w http.ResponseWriter, r *http.Request) {
	var request jobRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	request.Kind = strings.ToLower(strings.TrimSpace(request.Kind))
	if !allowedJobKinds[request.Kind] {
		writeError(w, http.StatusBadRequest, "jenis job tidak dikenal")
		return
	}
	if request.Input == nil { request.Input = map[string]any{} }
	if request.Kind == "production" && strings.TrimSpace(request.ChannelID) == "" {
		writeError(w, http.StatusBadRequest, "channel_id wajib diisi untuk job production")
		return
	}

	// Lock the orchestrator setting until dispatch is accepted/rejected. OFF cannot
	// race between the policy check and the outbound engine request.
	tx, err := s.db.Begin(r.Context())
	if err != nil { writeError(w, http.StatusInternalServerError, "gagal memulai transaksi job"); return }
	defer tx.Rollback(r.Context())
	var enabled bool
	if err := tx.QueryRow(r.Context(),
		"SELECT (value->>'enabled')::boolean FROM app_settings WHERE key='orchestrator' FOR UPDATE").Scan(&enabled); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal membaca status orchestrator"); return
	}
	if !enabled { writeError(w, http.StatusConflict, "Master Orchestrator sedang OFF"); return }

	workspaceID := ""
	if request.Kind == "production" {
		var channelStatus, workspaceStatus string
		if err := tx.QueryRow(r.Context(), `SELECT status, COALESCE(engine_workspace_id,''), engine_workspace_status FROM channels WHERE id=$1`, request.ChannelID).Scan(&channelStatus, &workspaceID, &workspaceStatus); err != nil {
			writeError(w, http.StatusNotFound, "channel tidak ditemukan")
			return
		}
		if channelStatus != "active" {
			writeError(w, http.StatusConflict, "channel harus berstatus active sebelum produksi")
			return
		}
		if workspaceID == "" || workspaceStatus != "ready" {
			writeError(w, http.StatusConflict, "workspace engine channel belum siap; jalankan engine POC dan daftarkan ulang channel")
			return
		}
		request.Input["channel_id"] = request.ChannelID
		request.Input["engine_workspace_id"] = workspaceID
	}
	if request.Kind == "production" {
		if request.Input == nil { request.Input = map[string]any{} }
		if requestedLength := strings.ToLower(strings.TrimSpace(stringValue(request.Input, "length"))); requestedLength != "" && requestedLength != "short" {
			writeError(w, http.StatusBadRequest, "YouTube Short production hanya mendukung length=short")
			return
		}
		request.Input["length"] = "short"
	}
	input, err := json.Marshal(request.Input)
	if err != nil { writeError(w, http.StatusBadRequest, "input job tidak dapat diproses"); return }

	var job jobResponse
	var raw []byte
	err = tx.QueryRow(r.Context(),
		"INSERT INTO jobs (kind, input) VALUES ($1, $2::jsonb) RETURNING id::text, kind, status, input, created_at",
		request.Kind, string(input)).Scan(&job.ID, &job.Kind, &job.Status, &raw, &job.CreatedAt)
	if err != nil { writeError(w, http.StatusInternalServerError, "gagal membuat job"); return }
	_ = json.Unmarshal(raw, &job.Input)

	// The upstream engine currently exposes a single content-generation operation.
	// Other platform job kinds remain recorded but are not falsely marked dispatched.
	if request.Kind == "production" {
		if !s.engine.enabled() {
			_, _ = tx.Exec(r.Context(), "UPDATE jobs SET status='blocked_engine_unconfigured' WHERE id=$1", job.ID)
			job.Status = "blocked_engine_unconfigured"
		} else {
			engineJobID, dispatchErr := s.engine.submit(r.Context(), request.Input, workspaceID)
			if dispatchErr != nil {
				_, _ = tx.Exec(r.Context(), "UPDATE jobs SET status='dispatch_failed' WHERE id=$1", job.ID)
				job.Status = "dispatch_failed"
			} else {
				_, _ = tx.Exec(r.Context(), "UPDATE jobs SET status='dispatched', input=jsonb_set(input, '{engine_job_id}', to_jsonb($2::text), true) WHERE id=$1", job.ID, engineJobID)
				job.Status = "dispatched"
				job.Input["engine_job_id"] = engineJobID
			}
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal menyimpan status job"); return
	}
	status := http.StatusCreated
	if job.Status == "dispatch_failed" { status = http.StatusBadGateway }
	writeJSON(w, status, job)
}

func (s *server) resumeJob(w http.ResponseWriter, r *http.Request) {
	var request struct { Stage string `json:"stage"` }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	request.Stage = strings.TrimSpace(request.Stage)

	tx, err := s.db.Begin(r.Context())
	if err != nil { writeError(w, http.StatusInternalServerError, "gagal memulai transaksi"); return }
	defer tx.Rollback(r.Context())
	var enabled bool
	if err := tx.QueryRow(r.Context(), "SELECT (value->>'enabled')::boolean FROM app_settings WHERE key='orchestrator' FOR UPDATE").Scan(&enabled); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal membaca status orchestrator"); return
	}
	if !enabled { writeError(w, http.StatusConflict, "Master Orchestrator sedang OFF; resume diblokir"); return }
	var inputRaw []byte
	var kind string
	if err := tx.QueryRow(r.Context(), "SELECT kind, input FROM jobs WHERE id=$1", r.PathValue("id")).Scan(&kind, &inputRaw); err != nil {
		writeError(w, http.StatusNotFound, "job tidak ditemukan"); return
	}
	var input map[string]any
	if err := json.Unmarshal(inputRaw, &input); err != nil { writeError(w, http.StatusInternalServerError, "input job tidak valid"); return }
	engineJobID := stringValue(input, "engine_job_id")
	if kind != "production" || engineJobID == "" || !s.engine.enabled() {
		writeError(w, http.StatusConflict, "job tidak terhubung ke engine produksi"); return
	}
	if err := s.engine.resume(r.Context(), engineJobID, request.Stage, stringValue(input, "engine_workspace_id")); err != nil {
		writeError(w, http.StatusBadGateway, "engine gagal menerima permintaan resume: "+err.Error()); return
	}
	_, err = tx.Exec(r.Context(), "UPDATE jobs SET status='queued', input=input || '{\"cancel_requested\":false}'::jsonb WHERE id=$1", r.PathValue("id"))
	if err != nil { writeError(w, http.StatusInternalServerError, "gagal memperbarui status job"); return }
	if err := tx.Commit(r.Context()); err != nil { writeError(w, http.StatusInternalServerError, "gagal menyimpan status resume"); return }
	writeJSON(w, http.StatusAccepted, map[string]string{"id": r.PathValue("id"), "status": "queued"})
}

func (s *server) cancelJob(w http.ResponseWriter, r *http.Request) {
	var request struct { Reason string `json:"reason"` }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	var inputRaw []byte
	var kind string
	if err := s.db.QueryRow(r.Context(), "SELECT kind, input FROM jobs WHERE id=$1", r.PathValue("id")).Scan(&kind, &inputRaw); err != nil {
		writeError(w, http.StatusNotFound, "job tidak ditemukan"); return
	}
	var input map[string]any
	if err := json.Unmarshal(inputRaw, &input); err != nil { writeError(w, http.StatusInternalServerError, "input job tidak valid"); return }
	engineJobID := stringValue(input, "engine_job_id")
	if kind != "production" || engineJobID == "" || !s.engine.enabled() {
		writeError(w, http.StatusConflict, "job tidak terhubung ke engine produksi"); return
	}
	if err := s.engine.cancel(r.Context(), engineJobID, strings.TrimSpace(request.Reason), stringValue(input, "engine_workspace_id")); err != nil {
		writeError(w, http.StatusBadGateway, "engine gagal menerima permintaan cancel: "+err.Error()); return
	}
	_, err := s.db.Exec(r.Context(), "UPDATE jobs SET status='cancelling', input=input || '{\"cancel_requested\":true}'::jsonb WHERE id=$1", r.PathValue("id"))
	if err != nil { writeError(w, http.StatusInternalServerError, "gagal memperbarui status job"); return }
	writeJSON(w, http.StatusOK, map[string]string{"id": r.PathValue("id"), "status": "cancelling"})
}

func (s *server) getJob(w http.ResponseWriter, r *http.Request) {
	var job jobResponse
	var raw []byte
	err := s.db.QueryRow(r.Context(),
		"SELECT id::text, kind, status, input, created_at FROM jobs WHERE id=$1",
		r.PathValue("id")).Scan(&job.ID, &job.Kind, &job.Status, &raw, &job.CreatedAt)
	if err != nil {
		writeError(w, http.StatusNotFound, "job tidak ditemukan")
		return
	}
	if err := json.Unmarshal(raw, &job.Input); err != nil {
		writeError(w, http.StatusInternalServerError, "data input job tidak valid")
		return
	}
	engineJobID := stringValue(job.Input, "engine_job_id")
	job.ArtifactAvailable, _ = job.Input["artifact_available"].(bool)
	if job.ArtifactAvailable { job.ArtifactURL = "/api/v1/jobs/" + job.ID + "/artifact" }
	if engineJobID != "" && s.engine.enabled() {
		engineStatus, mapped, syncErr := s.syncEngineStatus(r.Context(), job.ID, engineJobID, stringValue(job.Input, "engine_workspace_id"))
		if syncErr != nil {
			job.EngineSyncError = "status engine belum dapat disinkronkan"
		} else {
			job.EngineStatus = engineStatus.Status
			job.Stage = engineStatus.Stage
			job.Progress = engineStatus.Progress
			job.Title = engineStatus.Title
			job.Error = engineStatus.Error
			if engineStatus.ProductionID != "" {
				job.Input["production_id"] = engineStatus.ProductionID
			}
			if mapped != "" { job.Status = mapped }
		}
	}
	writeJSON(w, http.StatusOK, job)
}

func platformJobStatus(engineStatus string, cancelRequested ...bool) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(engineStatus)) {
	case "queued", "running":
		if len(cancelRequested) > 0 && cancelRequested[0] { return "cancelling", true }
		if strings.EqualFold(strings.TrimSpace(engineStatus), "running") { return "running", true }
		return "queued", true
	case "completed":
		return "succeeded", true
	case "failed":
		return "failed", true
	case "interrupted":
		return "interrupted", true
	case "cancelled", "canceled":
		return "cancelled", true
	default:
		return "", false
	}
}

func (s *server) getJobArtifact(w http.ResponseWriter, r *http.Request) {
	var jobID string
	var inputRaw []byte
	if err := s.db.QueryRow(r.Context(), "SELECT id::text, input FROM jobs WHERE id=$1", r.PathValue("id")).Scan(&jobID, &inputRaw); err != nil {
		writeError(w, http.StatusNotFound, "job tidak ditemukan")
		return
	}
	var input map[string]any
	if err := json.Unmarshal(inputRaw, &input); err != nil {
		writeError(w, http.StatusInternalServerError, "data job tidak valid")
		return
	}
	available, _ := input["artifact_available"].(bool)
	if !available {
		writeError(w, http.StatusNotFound, "video hasil produksi belum tersedia")
		return
	}
	filePath := filepath.Join(s.artifactDir, jobID+".mp4")
	if _, err := os.Stat(filePath); err != nil {
		writeError(w, http.StatusNotFound, "file video tidak ditemukan")
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Content-Disposition", "attachment; filename=\"youtube-short-"+jobID+".mp4\"")
	http.ServeFile(w, r, filePath)
}

func (s *server) listJobs(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(),
		"SELECT id::text, kind, status, input, created_at FROM jobs ORDER BY created_at DESC LIMIT 50")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "gagal mengambil daftar job")
		return
	}
	defer rows.Close()
	jobs := make([]jobResponse, 0)
	for rows.Next() {
		var job jobResponse
		var raw []byte
		if err := rows.Scan(&job.ID, &job.Kind, &job.Status, &raw, &job.CreatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "gagal membaca data job")
			return
		}
		_ = json.Unmarshal(raw, &job.Input)
		jobs = append(jobs, job)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "gagal membaca daftar job")
		return
	}
	writeJSON(w, http.StatusOK, jobs)
}

func cors(next http.Handler, allowed string) http.Handler {
	origins := strings.Split(allowed, ",")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		for _, candidate := range origins {
			if origin != "" && origin == strings.TrimSpace(candidate) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				break
			}
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
