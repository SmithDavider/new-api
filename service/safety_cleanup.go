package service

import (
	"context"
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
)

type safetyAuditCleanupHandler struct{}

type safetyAuditCleanupPayload struct {
	RetentionDays int `json:"retention_days"`
}

func (safetyAuditCleanupHandler) Type() string { return model.SystemTaskTypeSafetyAuditCleanup }

func (safetyAuditCleanupHandler) Enabled() bool {
	return setting.SafetyPolicyConfig.Enabled && setting.SafetyPolicyConfig.AuditRetentionDays > 0
}

func (safetyAuditCleanupHandler) Interval() time.Duration { return 6 * time.Hour }

func (safetyAuditCleanupHandler) NewPayload() any {
	return safetyAuditCleanupPayload{RetentionDays: setting.SafetyPolicyConfig.AuditRetentionDays}
}

func (h safetyAuditCleanupHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	var payload safetyAuditCleanupPayload
	if err := task.DecodePayload(&payload); err != nil {
		failSystemTask(task, runnerID, fmt.Errorf("decode safety audit cleanup payload: %w", err))
		return
	}
	if payload.RetentionDays <= 0 {
		payload.RetentionDays = setting.SafetyPolicyConfig.AuditRetentionDays
	}
	if payload.RetentionDays <= 0 {
		failSystemTask(task, runnerID, fmt.Errorf("safety audit retention must be positive"))
		return
	}
	cutoff := time.Now().Add(-time.Duration(payload.RetentionDays) * 24 * time.Hour).Unix()
	var deleted int64
	for {
		n, err := model.DeleteOldSafetyAuditBatch(ctx, cutoff, 500)
		if err != nil {
			failSystemTask(task, runnerID, err)
			return
		}
		deleted += n
		if n == 0 {
			break
		}
	}
	if err := model.FinishSystemTask(task.TaskID, runnerID, model.SystemTaskStatusSucceeded, map[string]any{
		"deleted_count": deleted, "retention_days": payload.RetentionDays,
	}, ""); err != nil {
		logSystemTaskLockError(ctx, task, err)
	}
}

func init() {
	RegisterSystemTaskHandler(safetyAuditCleanupHandler{})
}
