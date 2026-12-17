package main

import (
	"context"
	"encoding/json"
	"log"
	"time"
)

type engineJobRecord struct {
	ID string
	EngineID string
}

func (s *server) runEngineStatusPoller(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	log.Printf("engine status poller aktif; interval=%s", interval)
	s.pollEngineStatuses(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.pollEngineStatuses(ctx)
		}
	}
}

func (s *server) pollEngineStatuses(ctx context.Context) {
	rows, err := s.db.Query(ctx, `SELECT id::text, input->>'engine_job_id'
		FROM jobs
		WHERE input ? 'engine_job_id'
		  AND status IN ('dispatched', 'queued', 'running', 'cancelling')`)
	if err != nil {
		log.Printf("engine status poll query gagal: %v", err)
		return
	}
	jobs := make([]engineJobRecord, 0)
	for rows.Next() {
		var job engineJobRecord
		if err := rows.Scan(&job.ID, &job.EngineID); err != nil {
			log.Printf("engine status poll scan gagal: %v", err)
			rows.Close()
			return
		}
		if job.ID != "" && job.EngineID != "" { jobs = append(jobs, job) }
	}
	rowsErr := rows.Err()
	rows.Close()
	if rowsErr != nil {
		log.Printf("engine status poll rows gagal: %v", rowsErr)
		return
	}
	for _, job := range jobs {
		if ctx.Err() != nil { return }
		if _, _, err := s.syncEngineStatus(ctx, job.ID, job.EngineID); err != nil {
			log.Printf("sinkronisasi status engine gagal untuk job %s: %v", job.ID, err)
		}
	}
}

func (s *server) syncEngineStatus(ctx context.Context, platformJobID, engineJobID string) (engineJobStatus, string, error) {
	status, err := s.engine.getStatus(ctx, engineJobID)
	if err != nil { return engineJobStatus{}, "", err }
	mapped, ok := platformJobStatus(status.Status, status.CancelRequested)
	if !ok { return status, "", nil }
	patch, err := json.Marshal(map[string]any{
		"engine_status": status.Status,
		"engine_stage": status.Stage,
		"engine_progress": status.Progress,
		"engine_title": status.Title,
		"engine_error": status.Error,
		"cancel_requested": status.CancelRequested,
	})
	if err != nil { return engineJobStatus{}, "", err }
	_, err = s.db.Exec(ctx,
		"UPDATE jobs SET status=$1, input=input || $2::jsonb WHERE id=$3",
		mapped, string(patch), platformJobID)
	if err != nil { return engineJobStatus{}, "", err }
	return status, mapped, nil
}
