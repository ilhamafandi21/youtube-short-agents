package main

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
)

type dueSchedule struct {
	ID string
	ChannelID string
	IntervalMinutes int
	Input map[string]any
}

func (s *server) runPlatformScheduler(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	log.Printf("platform scheduler aktif; interval=%s", interval)
	if err := s.dispatchDueSchedules(ctx); err != nil {
		log.Printf("platform scheduler: %v", err)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.dispatchDueSchedules(ctx); err != nil {
				log.Printf("platform scheduler: %v", err)
			}
		}
	}
}

func (s *server) dispatchDueSchedules(ctx context.Context) error {
	tx, err := s.db.Begin(ctx)
	if err != nil { return err }
	defer tx.Rollback(ctx)

	var enabled bool
	if err := tx.QueryRow(ctx, "SELECT (value->>'enabled')::boolean FROM app_settings WHERE key='orchestrator' FOR UPDATE").Scan(&enabled); err != nil {
		return err
	}
	if !enabled {
		return tx.Commit(ctx)
	}

	rows, err := tx.Query(ctx, `SELECT id::text, channel_id::text, interval_minutes, input
		FROM schedules WHERE enabled=true AND next_run_at <= NOW()
		ORDER BY next_run_at LIMIT 10 FOR UPDATE SKIP LOCKED`)
	if err != nil { return err }
	schedules := make([]dueSchedule, 0)
	for rows.Next() {
		var item dueSchedule
		var raw []byte
		if err := rows.Scan(&item.ID, &item.ChannelID, &item.IntervalMinutes, &raw); err != nil {
			rows.Close()
			return err
		}
		if err := json.Unmarshal(raw, &item.Input); err != nil {
			rows.Close()
			return err
		}
		schedules = append(schedules, item)
	}
	rowsErr := rows.Err()
	rows.Close()
	if rowsErr != nil { return rowsErr }

	for _, item := range schedules {
		if ctx.Err() != nil { return ctx.Err() }
		var channelStatus, workspaceStatus, workspaceID, publishPrivacy string
		var automationEnabled, autoResearch, autoGenerate, autoPublish, requireFactCheck bool
		var maxDailyUploads int
		err := tx.QueryRow(ctx, `SELECT ch.status, ch.engine_workspace_status, COALESCE(ch.engine_workspace_id,''),
			COALESCE(p.enabled,false), COALESCE(p.auto_research,false), COALESCE(p.auto_generate,false),
			COALESCE(p.auto_publish,false), COALESCE(p.publish_privacy,'private'),
			COALESCE(p.max_daily_uploads,3), COALESCE(p.require_fact_check,true)
			FROM channels ch LEFT JOIN channel_automation_policies p ON p.channel_id=ch.id WHERE ch.id=$1`,
			item.ChannelID).Scan(&channelStatus, &workspaceStatus, &workspaceID, &automationEnabled,
			&autoResearch, &autoGenerate, &autoPublish, &publishPrivacy, &maxDailyUploads, &requireFactCheck)
		if err != nil {
			if updateErr := s.deferSchedule(ctx, tx, item, "channel tidak ditemukan"); updateErr != nil { return updateErr }
			continue
		}
		if !automationEnabled || !autoGenerate {
			if updateErr := s.deferSchedule(ctx, tx, item, "autonomous policy channel belum aktif atau auto_generate nonaktif"); updateErr != nil { return updateErr }
			continue
		}
		if autoPublish {
			var publishedToday int
			if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM jobs
				WHERE input->>'channel_id'=$1 AND input->>'published'='true'
				AND COALESCE((input->>'published_at')::timestamptz, created_at) >= date_trunc('day', NOW())`,
				item.ChannelID).Scan(&publishedToday); err != nil { return err }
			if publishedToday >= maxDailyUploads {
				if updateErr := s.deferSchedule(ctx, tx, item, "batas upload harian pada autonomous policy telah tercapai"); updateErr != nil { return updateErr }
				continue
			}
		}
		if channelStatus != "active" || workspaceStatus != "ready" || workspaceID == "" {
			if updateErr := s.deferSchedule(ctx, tx, item, "channel tidak aktif atau workspace engine belum siap"); updateErr != nil { return updateErr }
			continue
		}
		if s.engine == nil || !s.engine.enabled() {
			if updateErr := s.deferSchedule(ctx, tx, item, "YouTube engine belum dikonfigurasi"); updateErr != nil { return updateErr }
			continue
		}
		item.Input["length"] = "short"
		item.Input["channel_id"] = item.ChannelID
		item.Input["engine_workspace_id"] = workspaceID
		item.Input["schedule_id"] = item.ID
		item.Input["auto_research"] = autoResearch
		item.Input["auto_generate"] = autoGenerate
		item.Input["auto_publish"] = autoPublish
		item.Input["publish_privacy"] = publishPrivacy
		item.Input["max_daily_uploads"] = maxDailyUploads
		item.Input["require_fact_check"] = requireFactCheck
		rawInput, err := json.Marshal(item.Input)
		if err != nil { return err }
		var platformJobID string
		if err := tx.QueryRow(ctx, "INSERT INTO jobs (kind,status,input) VALUES ('production','queued',$1::jsonb) RETURNING id::text",
			string(rawInput)).Scan(&platformJobID); err != nil {
			return err
		}
		engineJobID, dispatchErr := s.engine.submit(ctx, item.Input, workspaceID)
		if dispatchErr != nil {
			if _, err := tx.Exec(ctx, "UPDATE jobs SET status='dispatch_failed' WHERE id=$1", platformJobID); err != nil { return err }
			if err := s.deferSchedule(ctx, tx, item, "dispatch gagal: "+dispatchErr.Error()); err != nil { return err }
			continue
		}
		item.Input["engine_job_id"] = engineJobID
		updatedInput, err := json.Marshal(item.Input)
		if err != nil { return err }
		if _, err := tx.Exec(ctx, "UPDATE jobs SET status='dispatched', input=$1::jsonb WHERE id=$2", string(updatedInput), platformJobID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE schedules SET last_run_at=NOW(), next_run_at=NOW()+make_interval(mins => $1),
			last_job_id=$2, last_error=NULL, updated_at=NOW() WHERE id=$3`,
			item.IntervalMinutes, platformJobID, item.ID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *server) deferSchedule(ctx context.Context, tx pgx.Tx, item dueSchedule, reason string) error {
	_, err := tx.Exec(ctx, `UPDATE schedules SET next_run_at=NOW()+make_interval(mins => $1),
		last_error=$2, updated_at=NOW()
		WHERE id=$3`, item.IntervalMinutes, reason, item.ID)
	return err
}
