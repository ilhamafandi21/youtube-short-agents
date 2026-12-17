package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"
)

type engineJobRecord struct {
	ID string
	EngineID string
	WorkspaceID string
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
	rows, err := s.db.Query(ctx, `SELECT id::text, input->>'engine_job_id', COALESCE(input->>'engine_workspace_id','default')
		FROM jobs
		WHERE input ? 'engine_job_id'
		  AND (status IN ('dispatched', 'queued', 'running', 'cancelling')
		    OR (status='succeeded' AND (
		      COALESCE(input->>'artifact_available', 'false') <> 'true'
		      OR (input->>'auto_publish'='true' AND COALESCE(input->>'publish_state','')=''))))`)
	if err != nil {
		log.Printf("engine status poll query gagal: %v", err)
		return
	}
	jobs := make([]engineJobRecord, 0)
	for rows.Next() {
		var job engineJobRecord
		if err := rows.Scan(&job.ID, &job.EngineID, &job.WorkspaceID); err != nil {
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
		status, mapped, err := s.syncEngineStatus(ctx, job.ID, job.EngineID, job.WorkspaceID)
		if err != nil {
			log.Printf("sinkronisasi status engine gagal untuk job %s: %v", job.ID, err)
			continue
		}
		if mapped == "succeeded" && status.ProductionID != "" {
			if err := s.ensureEngineArtifact(ctx, job.ID, status.ProductionID, job.WorkspaceID); err != nil {
				log.Printf("sinkronisasi video gagal untuk job %s: %v", job.ID, err)
			} else {
				s.processAutonomousPublish(ctx, job.ID)
			}
		}
	}
}

func (s *server) syncEngineStatus(ctx context.Context, platformJobID, engineJobID, workspaceID string) (engineJobStatus, string, error) {
	status, err := s.engine.getStatus(ctx, engineJobID, workspaceID)
	if err != nil { return engineJobStatus{}, "", err }
	mapped, ok := platformJobStatus(status.Status, status.CancelRequested)
	if !ok { return status, "", nil }
	patchValues := map[string]any{
		"engine_status": status.Status,
		"engine_stage": status.Stage,
		"engine_progress": status.Progress,
		"engine_title": status.Title,
		"engine_error": status.Error,
		"cancel_requested": status.CancelRequested,
	}
	if status.ProductionID != "" {
		patchValues["production_id"] = status.ProductionID
	}
	patch, err := json.Marshal(patchValues)
	if err != nil { return engineJobStatus{}, "", err }
	_, err = s.db.Exec(ctx,
		"UPDATE jobs SET status=$1, input=input || $2::jsonb WHERE id=$3",
		mapped, string(patch), platformJobID)
	if err != nil { return engineJobStatus{}, "", err }
	return status, mapped, nil
}

func (s *server) ensureEngineArtifact(ctx context.Context, platformJobID, productionID, workspaceID string) error {
	if err := os.MkdirAll(s.artifactDir, 0750); err != nil { return err }
	finalPath := filepath.Join(s.artifactDir, platformJobID+".mp4")
	if info, err := os.Stat(finalPath); err == nil && info.Size() > 0 {
		return s.markArtifactAvailable(ctx, platformJobID, info.Size(), "video/mp4")
	}
	temp, err := os.CreateTemp(s.artifactDir, ".artifact-*.tmp")
	if err != nil { return err }
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	size, contentType, downloadErr := s.engine.downloadVideo(ctx, productionID, workspaceID, temp)
	closeErr := temp.Close()
	if downloadErr != nil { return downloadErr }
	if closeErr != nil { return closeErr }
	if err := os.Rename(tempPath, finalPath); err != nil { return err }
	return s.markArtifactAvailable(ctx, platformJobID, size, contentType)
}

func (s *server) markArtifactAvailable(ctx context.Context, platformJobID string, size int64, contentType string) error {
	patch, err := json.Marshal(map[string]any{
		"artifact_available": true,
		"artifact_size": size,
		"artifact_content_type": contentType,
		"artifact_filename": platformJobID + ".mp4",
	})
	if err != nil { return err }
	_, err = s.db.Exec(ctx, "UPDATE jobs SET input=input || $1::jsonb WHERE id=$2", string(patch), platformJobID)
	return err
}
