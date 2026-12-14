package openai

import (
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"

	"github.com/gin-gonic/gin"
)

type bufferedResponsesEvent struct {
	response dto.ResponsesStreamResponse
	data     string
}

type responsesToolBuffer struct {
	events []bufferedResponsesEvent
	args   strings.Builder
}

type responsesSafetyGuard struct {
	c        *gin.Context
	info     *relaycommon.RelayInfo
	text     *service.SafetyStreamGuard
	tools    map[string]*responsesToolBuffer
	audited  map[string]struct{}
	textSeen bool
	blocked  bool
}

func newResponsesSafetyGuard(c *gin.Context, info *relaycommon.RelayInfo) *responsesSafetyGuard {
	if !setting.SafetyPolicyConfig.Enabled {
		return nil
	}
	return &responsesSafetyGuard{
		c: c, info: info, text: service.NewSafetyStreamGuard(info, setting.SafetyDirectionOutput),
		tools: make(map[string]*responsesToolBuffer), audited: make(map[string]struct{}),
	}
}

func (g *responsesSafetyGuard) Handle(streamResponse *dto.ResponsesStreamResponse, data string, sr *helper.StreamResult) bool {
	if g == nil || streamResponse == nil {
		return false
	}
	switch streamResponse.Type {
	case "response.output_text.delta":
		g.textSeen = true
		emit, decision := g.text.Feed(streamResponse.Delta, false)
		if g.handleDecision(decision, sr) {
			return true
		}
		if emit == "" {
			return true
		}
		streamResponse.Delta = emit
		encoded, err := common.Marshal(streamResponse)
		if err != nil {
			sr.Error(err)
			return true
		}
		sendResponsesStreamData(g.c, *streamResponse, string(encoded))
		return true
	case "response.output_text.done":
		return g.finishText(streamResponse, data, sr)
	case "response.function_call_arguments.delta", "response.custom_tool_call_input.delta", "response.tool_search_call.arguments.delta":
		key := responsesToolKey(streamResponse)
		buffer := g.tools[key]
		if buffer == nil {
			buffer = &responsesToolBuffer{}
			g.tools[key] = buffer
		}
		buffer.events = append(buffer.events, bufferedResponsesEvent{response: *streamResponse, data: data})
		buffer.args.WriteString(streamResponse.Delta)
		return true
	case "response.function_call_arguments.done", "response.custom_tool_call_input.done", "response.tool_search_call.arguments.done":
		key := responsesToolKey(streamResponse)
		buffer := g.tools[key]
		if buffer == nil {
			buffer = &responsesToolBuffer{}
			g.tools[key] = buffer
		}
		if buffer.args.Len() == 0 {
			buffer.args.WriteString(streamResponse.Arguments)
			buffer.args.WriteString(streamResponse.Input)
		}
		return g.finishTool(key, buffer, streamResponse, data, sr)
	case dto.ResponsesOutputTypeItemDone:
		if streamResponse.Item == nil || !isResponsesToolItem(streamResponse.Item.Type) {
			return false
		}
		key := responsesToolKey(streamResponse)
		buffer := g.tools[key]
		if buffer == nil {
			buffer = &responsesToolBuffer{}
			g.tools[key] = buffer
		}
		if buffer.args.Len() == 0 {
			buffer.args.WriteString(streamResponse.Item.ArgumentsString())
			buffer.args.WriteString(streamResponse.Item.Input)
		}
		return g.finishTool(key, buffer, streamResponse, data, sr)
	case "response.completed", "response.done":
		if g.finishPendingText(sr) {
			return true
		}
		for key, buffer := range g.tools {
			if g.finishTool(key, buffer, nil, "", sr) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func (g *responsesSafetyGuard) finishText(streamResponse *dto.ResponsesStreamResponse, data string, sr *helper.StreamResult) bool {
	if !g.textSeen && streamResponse.Text != "" {
		emit, decision := g.text.Feed(streamResponse.Text, true)
		if g.handleDecision(decision, sr) {
			return true
		}
		if emit != "" {
			delta := *streamResponse
			delta.Type = "response.output_text.delta"
			delta.Text = ""
			delta.Delta = emit
			encoded, err := common.Marshal(delta)
			if err != nil {
				sr.Error(err)
				return true
			}
			sendResponsesStreamData(g.c, delta, string(encoded))
		}
	} else if g.finishPendingText(sr) {
		return true
	}
	decision := service.EvaluateSafety(g.info, setting.SafetyDirectionOutput, streamResponse.Text, 0)
	if g.handleDecision(decision, sr) {
		return true
	}
	if decision.Action == setting.SafetyModeRedact && decision.Matched {
		streamResponse.Text = decision.Sanitized
		encoded, err := common.Marshal(streamResponse)
		if err != nil {
			sr.Error(err)
			return true
		}
		sendResponsesStreamData(g.c, *streamResponse, string(encoded))
		return true
	}
	sendResponsesStreamData(g.c, *streamResponse, data)
	return true
}

func (g *responsesSafetyGuard) finishPendingText(sr *helper.StreamResult) bool {
	pending, decision := g.text.Flush()
	if g.handleDecision(decision, sr) {
		return true
	}
	if pending == "" {
		return false
	}
	encoded, err := common.Marshal(dto.ResponsesStreamResponse{Type: "response.output_text.delta", Delta: pending})
	if err != nil {
		sr.Error(err)
		return true
	}
	sendResponsesStreamData(g.c, dto.ResponsesStreamResponse{Type: "response.output_text.delta", Delta: pending}, string(encoded))
	return false
}

func (g *responsesSafetyGuard) finishTool(key string, buffer *responsesToolBuffer, done *dto.ResponsesStreamResponse, data string, sr *helper.StreamResult) bool {
	if buffer == nil {
		return false
	}
	decision := service.EvaluateSafety(g.info, setting.SafetyDirectionOutput, buffer.args.String(), 0)
	if decision.Matched && decision.Action == setting.SafetyModeRedact {
		decision.Action = setting.SafetyModeBlock
		decision.Blocked = true
	}
	if g.handleDecision(decision, sr) {
		return true
	}
	for _, event := range buffer.events {
		sendResponsesStreamData(g.c, event.response, event.data)
	}
	if done != nil {
		sendResponsesStreamData(g.c, *done, data)
	}
	delete(g.tools, key)
	return done != nil
}

func (g *responsesSafetyGuard) handleDecision(decision service.SafetyDecision, sr *helper.StreamResult) bool {
	if !decision.Matched {
		return false
	}
	key := decision.Action + ":" + findingsKey(decision.Findings)
	if _, seen := g.audited[key]; !seen {
		g.audited[key] = struct{}{}
		service.RecordSafetyDecision(g.c, g.info, decision, setting.SafetyDirectionOutput)
	}
	if !decision.Blocked {
		return false
	}
	g.blocked = true
	g.sendFailure()
	sr.Stop(service.SafetyBlockedError(decision))
	return true
}

func (g *responsesSafetyGuard) sendFailure() {
	payload := map[string]any{
		"type": "response.failed",
		"response": map[string]any{
			"id": "safety-blocked", "object": "response", "status": "failed",
			"error": map[string]any{
				"type": "dangerous_command_blocked", "code": "dangerous_command_blocked",
				"message": "The response was blocked by the safety policy.",
			},
		},
	}
	encoded, err := common.Marshal(payload)
	if err != nil {
		return
	}
	sendResponsesStreamData(g.c, dto.ResponsesStreamResponse{Type: "response.failed"}, string(encoded))
}

func findingsKey(findings []service.SafetyFinding) string {
	parts := make([]string, 0, len(findings))
	for _, finding := range findings {
		parts = append(parts, finding.RuleID)
	}
	return strings.Join(parts, ",")
}

func responsesToolKey(response *dto.ResponsesStreamResponse) string {
	if response.ItemID != "" {
		return response.ItemID
	}
	if response.OutputIndex != nil {
		return fmt.Sprintf("output:%d", *response.OutputIndex)
	}
	return "tool:" + response.Type
}

func isResponsesToolItem(itemType string) bool {
	return itemType == dto.BuildInCallFunctionCall || itemType == "custom_tool_call" || itemType == "tool_search_call"
}
