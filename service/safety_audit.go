package service

import (
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting"

	"github.com/gin-gonic/gin"
)

func RecordSafetyDecision(c *gin.Context, info *relaycommon.RelayInfo, decision SafetyDecision, direction string) {
	if info == nil {
		return
	}
	event := map[string]interface{}{
		"direction":        direction,
		"action":           decision.Action,
		"blocked":          decision.Blocked,
		"findings":         decision.Findings,
		"media_unreviewed": decision.MediaUnreviewed,
	}
	if decision.ProviderError != "" {
		event["provider_error"] = decision.ProviderError
	}
	model.RecordSafetyAuditLog(c, model.RecordSafetyAuditLogParams{
		UserId: info.UserId, ChannelId: info.ChannelId, ModelName: info.OriginModelName,
		TokenName: c.GetString("token_name"), TokenId: info.TokenId,
		IsStream: info.IsStream, Group: info.UsingGroup, Event: event,
	})
}

func SafetyDirectionForOutput() string { return setting.SafetyDirectionOutput }
