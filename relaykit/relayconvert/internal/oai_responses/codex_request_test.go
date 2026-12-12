package oairesponses

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/QuantumNous/new-api/relaykit/dto"
)

// TestRealCodexRequestConvertsCleanly replays a request captured from
// codex-cli 0.174 (dashboard session, classic tool profile) and checks that the
// converted chat request satisfies the invariants strict OpenAI-compatible
// upstreams enforce.
func TestRealCodexRequestConvertsCleanly(t *testing.T) {
	raw, err := os.ReadFile("testdata/codex-request.json")
	require.NoError(t, err)

	var req dto.OpenAIResponsesRequest
	require.NoError(t, json.Unmarshal(raw, &req))

	chat, err := ResponsesRequestToChatCompletionsRequest(&req)
	require.NoError(t, err)

	seenTools := map[string]bool{}
	for _, tool := range chat.Tools {
		assert.Equal(t, "function", tool.Type)
		assert.NotEmpty(t, tool.Function.Name)
		assert.False(t, seenTools[tool.Function.Name], "duplicate tool name %q", tool.Function.Name)
		seenTools[tool.Function.Name] = true
		assert.NotNil(t, tool.Function.Parameters)
	}
	// The freeform apply_patch and tool_search survive, web_search does not.
	assert.True(t, seenTools["apply_patch"])
	assert.True(t, seenTools["tool_search"])
	assert.False(t, seenTools["web_search"])

	require.NotEmpty(t, chat.Messages)
	assert.Equal(t, "system", chat.Messages[0].Role)

	openToolCalls := map[string]bool{}
	for index, message := range chat.Messages {
		assert.NotEqual(t, "developer", message.Role)
		switch message.Role {
		case "system":
			assert.Equal(t, 0, index, "system message must stay at the head")
			assert.NotEmpty(t, strings.TrimSpace(chatContentText(message.Content)))
		case "assistant":
			text := strings.TrimSpace(chatContentText(message.Content))
			calls := message.ParseToolCalls()
			assert.True(t, text != "" || len(calls) > 0, "empty assistant message at %d", index)
			for _, call := range calls {
				openToolCalls[call.ID] = true
			}
		case "tool":
			assert.NotEmpty(t, message.ToolCallId)
			assert.True(t, openToolCalls[message.ToolCallId], "tool result without a preceding call at %d", index)
		case "user":
			assert.NotEmpty(t, strings.TrimSpace(chatContentText(message.Content)))
		default:
			t.Fatalf("unexpected role %q at %d", message.Role, index)
		}
	}

	assert.Equal(t, "high", chat.ReasoningEffort)
	require.NotNil(t, chat.StreamOptions)
	assert.True(t, chat.StreamOptions.IncludeUsage)
	assert.Equal(t, "auto", chat.ToolChoice)

	plan := BuildChatToolPlan(&req)
	assert.Equal(t, "apply_patch", plan.CustomTools["apply_patch"])
	assert.Equal(t, "tool_search", plan.ToolSearchName)
}
