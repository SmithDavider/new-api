package controller

import (
	"fmt"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"

	"github.com/gin-gonic/gin"
)

func checkSafetyInput(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	policy := setting.SafetyPolicySnapshot()
	if !setting.SafetyPolicyActive() {
		return nil
	}
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return nil
	}
	raw, err := storage.Bytes()
	if err != nil {
		return nil
	}
	content := service.ExtractSafetyCurrentInputFromJSON(raw)
	mediaCount := len(content.Media)

	moderationDecision := service.SafetyDecision{}
	if policy.Moderation.Enabled {
		result, reviewErr := service.ReviewSafetyModeration(c.Request.Context(), content)
		if reviewErr != nil {
			moderationDecision.Matched = true
			moderationDecision.ProviderError = reviewErr.Error()
			moderationDecision.Action = policy.DefaultMode
			moderationDecision.Findings = append(moderationDecision.Findings, service.SafetyFinding{
				RuleID: "moderation-provider-error", Scope: setting.SafetyScopeGlobal,
				Direction: setting.SafetyDirectionInput, Action: policy.DefaultMode,
				Pattern: "provider_unavailable",
			})
		} else {
			moderationDecision = result
			mediaCount = 0
		}
	}

	decision := service.EvaluateSafety(info, setting.SafetyDirectionInput, content.Text, mediaCount)
	decision = service.MergeSafetyDecisions(decision, moderationDecision)
	if content.ScanTruncated {
		decision.Matched = true
		decision.Action = setting.SafetyModeBlock
		decision.Findings = append(decision.Findings, service.SafetyFinding{
			RuleID: "input-scan-truncated", Scope: setting.SafetyScopeGlobal,
			Direction: setting.SafetyDirectionInput, Action: setting.SafetyModeBlock,
			Pattern: "input_exceeds_scan_limit",
		})
		decision.Blocked = true
	}
	if decision.Action == setting.SafetyModeRedact && decision.Matched {
		// Input rewriting is intentionally not attempted for tool calls or
		// structured payloads. Treat input redaction as block.
		decision.Action = setting.SafetyModeBlock
		decision.Blocked = true
	}
	if decision.Matched {
		service.RecordSafetyDecision(c, info, decision, setting.SafetyDirectionInput)
	}
	if !decision.Blocked {
		return nil
	}
	logger.LogWarn(c, fmt.Sprintf("safety policy blocked input: user=%d token=%d model=%s channel=%d findings=%d",
		info.UserId, info.TokenId, info.OriginModelName, info.ChannelId, len(decision.Findings)))
	return types.NewErrorWithStatusCode(
		service.SafetyBlockedError(decision),
		types.ErrorCodeDangerousCommandBlocked,
		http.StatusBadRequest,
		types.ErrOptionWithSkipRetry(),
	)
}
