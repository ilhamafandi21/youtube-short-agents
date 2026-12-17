package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

)

// processAutonomousPublish handles one job only after the platform scheduler has
// explicitly carried auto_publish=true into it. Uploads are reserved before the
// external side effect; uncertain outcomes are never retried automatically.
func (s *server) processAutonomousPublish(ctx context.Context, jobID string) {
	if s.engine == nil || !s.engine.enabled() { return }
	tx, err := s.db.Begin(ctx)
	if err != nil { return }
	defer tx.Rollback(ctx)

	var masterEnabled bool
	if err := tx.QueryRow(ctx, "SELECT (value->>'enabled')::boolean FROM app_settings WHERE key='orchestrator' FOR UPDATE").Scan(&masterEnabled); err != nil || !masterEnabled {
		return
	}
	var status, channelID, workspaceID, productionID string
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT status, input, COALESCE(input->>'channel_id',''),
		COALESCE(input->>'engine_workspace_id',''), COALESCE(input->>'production_id','')
		FROM jobs WHERE id=$1 FOR UPDATE`, jobID).Scan(&status, &raw, &channelID, &workspaceID, &productionID); err != nil {
		return
	}
	if status != "succeeded" || channelID == "" || workspaceID == "" || productionID == "" { return }
	var input map[string]any
	if json.Unmarshal(raw, &input) != nil { return }
	autoPublish, _ := input["auto_publish"].(bool)
	published, _ := input["published"].(bool)
	if !autoPublish || published || stringValue(input, "publish_state") != "" { return }

	var channelStatus, workspaceStatus, youtubeChannelID, channelWorkspaceID, privacy string
	var policyEnabled, policyAutoPublish, requireFactCheck, allowAIGeneratedMedia bool
	var maxDailyUploads int
	if err := tx.QueryRow(ctx, `SELECT ch.status, ch.engine_workspace_status,
		COALESCE(ch.youtube_channel_id,''), COALESCE(ch.engine_workspace_id,''),
		COALESCE(p.enabled,false), COALESCE(p.auto_publish,false),
		COALESCE(p.publish_privacy,'private'), COALESCE(p.max_daily_uploads,3),
		COALESCE(p.require_fact_check,true), COALESCE(p.allow_ai_generated_media,false)
		FROM channels ch LEFT JOIN channel_automation_policies p ON p.channel_id=ch.id
		WHERE ch.id=$1 FOR UPDATE OF ch`, channelID).Scan(
		&channelStatus, &workspaceStatus, &youtubeChannelID, &channelWorkspaceID,
		&policyEnabled, &policyAutoPublish, &privacy, &maxDailyUploads, &requireFactCheck, &allowAIGeneratedMedia); err != nil {
		return
	}
	if !policyEnabled || !policyAutoPublish || channelStatus != "active" ||
		workspaceStatus != "ready" || youtubeChannelID == "" || channelWorkspaceID != workspaceID ||
		(privacy != "private" && privacy != "unlisted" && privacy != "public") {
		return
	}
	var publishedToday int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM jobs
		WHERE input->>'channel_id'=$1 AND input->>'published'='true'
		AND COALESCE((input->>'published_at')::timestamptz, created_at) >= date_trunc('day', NOW())`,
		channelID).Scan(&publishedToday); err != nil || publishedToday >= maxDailyUploads {
		return
	}
	input["publish_state"] = "publishing"
	input["publish_started_at"] = time.Now().UTC().Format(time.RFC3339)
	patch, err := json.Marshal(input)
	if err != nil { return }
	if _, err := tx.Exec(ctx, "UPDATE jobs SET input=$1::jsonb WHERE id=$2", string(patch), jobID); err != nil { return }
	if err := tx.Commit(ctx); err != nil { return }

	content, err := s.engine.getContent(ctx, productionID, workspaceID)
	if err != nil {
		s.markAutonomousPublishFailure(ctx, jobID, "reconciliation_required", "gagal membaca content bundle: "+err.Error())
		return
	}
	approved, factCheckRequired, unverifiedClaims, err := autonomousContentPublishable(content)
	if err != nil || !approved || !requireFactCheck || factCheckRequired || unverifiedClaims > 0 {
		reason := "content belum berstatus ready/approved atau masih berupa simulated output"
		if err != nil { reason = "content bundle tidak valid: " + err.Error() }
		if factCheckRequired || unverifiedClaims > 0 { reason = "content memiliki klaim yang memerlukan fact-check" }
		s.markAutonomousPublishFailure(ctx, jobID, "blocked_review", reason)
		return
	}
	rightsVerified, rightsReason := autonomousMediaRightsVerified(content, allowAIGeneratedMedia)
	if !rightsVerified {
		s.markAutonomousPublishFailure(ctx, jobID, "blocked_review", rightsReason)
		return
	}

	result, publishErr := s.engine.publishContent(ctx, productionID, workspaceID, privacy)
	if publishErr == nil { publishErr = checkEngineSuccess(result) }
	if publishErr != nil {
		s.markAutonomousPublishFailure(ctx, jobID, "reconciliation_required", "hasil upload tidak pasti: "+publishErr.Error())
		return
	}
	var publishResult any
	_ = json.Unmarshal(result, &publishResult)
	publishedPatch, _ := json.Marshal(map[string]any{
		"published": true, "publish_state": "published", "published_privacy": privacy,
		"published_at": time.Now().UTC().Format(time.RFC3339), "publish_result": publishResult,
		"platform_approved": true, "approval_mode": "autonomous_quality_gate",
	})
	if _, err := s.db.Exec(ctx, "UPDATE jobs SET input=input || $1::jsonb WHERE id=$2 AND input->>'publish_state'='publishing'", string(publishedPatch), jobID); err != nil {
		s.markAutonomousPublishFailure(ctx, jobID, "reconciliation_required", "upload berhasil tetapi status platform gagal disimpan; jangan unggah ulang")
	}
}

func autonomousContentPublishable(raw json.RawMessage) (approved, factCheckRequired bool, unverifiedClaims int, err error) {
	var bundle struct {
		Status string `json:"status"`
		ReviewStatus string `json:"review_status"`
		ReviewStatusCamel string `json:"reviewStatus"`
		Assets struct {
			FinalVideo struct {
				Simulated bool `json:"simulated"`
			} `json:"finalVideo"`
		} `json:"assets"`
		Script struct {
			FactCheckRequired bool `json:"factCheckRequired"`
			UnverifiedClaimCount int `json:"unverifiedClaimCount"`
		} `json:"script"`
	}
	if !json.Valid(raw) { return false, false, 0, errors.New("invalid JSON") }
	if err := json.Unmarshal(raw, &bundle); err != nil { return false, false, 0, err }
	status := bundle.ReviewStatus
	if status == "" { status = bundle.ReviewStatusCamel }
	return bundle.Status == "ready" && status == "approved" && !bundle.Assets.FinalVideo.Simulated, bundle.Script.FactCheckRequired,
		bundle.Script.UnverifiedClaimCount, nil
}

func (s *server) markAutonomousPublishFailure(ctx context.Context, jobID, state, reason string) {
	patch, err := json.Marshal(map[string]any{"publish_state": state, "publish_error": reason})
	if err != nil { return }
	if _, err := s.db.Exec(ctx, "UPDATE jobs SET input=input || $1::jsonb WHERE id=$2 AND input->>'publish_state'='publishing'", string(patch), jobID); err != nil {
		fmt.Printf("failed to persist autonomous publishing state for job %s: %v\n", jobID, err)
	}
}
