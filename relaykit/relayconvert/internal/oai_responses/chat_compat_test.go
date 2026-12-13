package oairesponses

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"

	"github.com/QuantumNous/new-api/relaykit/dto"
)

// codexTools mirrors the tool list Codex 0.174 sends when the model catalog
// advertises the classic (proxy) tool profile: plain functions, one freeform
// custom tool, tool_search and the hosted web_search.
func codexTools() []map[string]any {
	return []map[string]any{
		{
			"type":        "function",
			"name":        "exec_command",
			"description": "Runs a command.",
			"parameters": map[string]any{
				"type":       "object",
				"properties": map[string]any{"cmd": map[string]any{"type": "string"}},
				"required":   []any{"cmd"},
			},
		},
		{
			"type":        "custom",
			"name":        "apply_patch",
			"description": "Applies a patch.",
			"format": map[string]any{
				"type":       "grammar",
				"syntax":     "lark",
				"definition": "start: begin_patch hunk+ end_patch",
			},
		},
		{"type": "tool_search"},
		{"type": "web_search"},
	}
}

func TestCodexRequestConvertsHostedAndCustomTools(t *testing.T) {
	stream := true
	req := &dto.OpenAIResponsesRequest{
		Model:             "glm-5.3-flash",
		Stream:            &stream,
		Tools:             mustRawMessage(t, codexTools()),
		ToolChoice:        mustRawMessage(t, "auto"),
		ParallelToolCalls: mustRawMessage(t, true),
		Reasoning:         &dto.Reasoning{Effort: "high"},
		Input: mustRawMessage(t, []map[string]any{
			{"type": "message", "role": "developer", "content": []map[string]any{{"type": "input_text", "text": "You are Codex."}}},
			{"type": "message", "role": "user", "content": []map[string]any{{"type": "input_text", "text": "list files"}}},
		}),
	}

	got, err := ResponsesRequestToChatCompletionsRequest(req)
	require.NoError(t, err)

	// web_search has no chat equivalent and must not reach the upstream.
	require.Len(t, got.Tools, 3)
	names := make([]string, 0, len(got.Tools))
	for _, tool := range got.Tools {
		assert.Equal(t, "function", tool.Type)
		names = append(names, tool.Function.Name)
		require.NotNil(t, tool.Function.Parameters)
	}
	assert.ElementsMatch(t, []string{"exec_command", "apply_patch", "tool_search"}, names)

	var customTool *dto.ToolCallRequest
	for i := range got.Tools {
		if got.Tools[i].Function.Name == "apply_patch" {
			customTool = &got.Tools[i]
		}
	}
	require.NotNil(t, customTool)
	properties := gjson.Get(canonicalJSONString(customTool.Function.Parameters), "properties")
	assert.True(t, properties.Get("input").Exists())
	assert.Equal(t, "string", properties.Get("input.type").String())
	assert.Contains(t, customTool.Function.Description, "Original tool definition:")
	assert.Contains(t, customTool.Function.Description, "begin_patch")

	// Developer instructions are hoisted into a single leading system message.
	require.Len(t, got.Messages, 2)
	assert.Equal(t, "system", got.Messages[0].Role)
	assert.Contains(t, got.Messages[0].Content, "You are Codex.")
	assert.Equal(t, "user", got.Messages[1].Role)

	assert.Equal(t, "high", got.ReasoningEffort)
	assert.Equal(t, "auto", got.ToolChoice)
	require.NotNil(t, got.ParallelTooCalls)
	assert.True(t, *got.ParallelTooCalls)
	require.NotNil(t, got.StreamOptions)
	assert.True(t, got.StreamOptions.IncludeUsage)
	assert.Nil(t, got.MaxCompletionTokens)

	plan := BuildChatToolPlan(req)
	assert.Equal(t, "apply_patch", plan.CustomTools["apply_patch"])
	assert.Equal(t, "tool_search", plan.ToolSearchName)
	assert.Equal(t, "web_search", plan.OriginalName("web_search"))
	assert.NotContains(t, plan.CustomTools, "exec_command")
}

func TestResponsesHistoryReplaysToolsAndReasoning(t *testing.T) {
	req := &dto.OpenAIResponsesRequest{
		Model: "glm-5.3-flash",
		Tools: mustRawMessage(t, codexTools()),
		Input: mustRawMessage(t, []map[string]any{
			{"type": "message", "role": "developer", "content": []map[string]any{{"type": "input_text", "text": "system prompt"}}},
			{"type": "message", "role": "user", "content": []map[string]any{{"type": "input_text", "text": "run it"}}},
			{"type": "reasoning", "summary": []map[string]any{{"type": "summary_text", "text": "thinking"}}},
			{"type": "function_call", "name": "exec_command", "call_id": "call_1", "arguments": `{"cmd":"ls"}`},
			{"type": "function_call_output", "call_id": "call_1", "output": "a.txt"},
			{"type": "custom_tool_call", "name": "apply_patch", "call_id": "call_2", "input": "*** Begin Patch"},
			{"type": "custom_tool_call_output", "call_id": "call_2", "output": "Success"},
			{"type": "function_call_output", "call_id": "call_orphan", "output": "lost result"},
			{"type": "message", "role": "user", "content": []map[string]any{{"type": "input_text", "text": "continue"}}},
			{"type": "message", "role": "developer", "content": []map[string]any{{"type": "input_text", "text": "<command_sessions>1</command_sessions>"}}},
		}),
	}

	got, err := ResponsesRequestToChatCompletionsRequest(req)
	require.NoError(t, err)
	require.NotEmpty(t, got.Messages)
	assert.Equal(t, "system", got.Messages[0].Role)

	var assistantCalls []dto.Message
	var toolMessages []dto.Message
	var userMessages []dto.Message
	for _, message := range got.Messages {
		switch message.Role {
		case "assistant":
			assistantCalls = append(assistantCalls, message)
		case "tool":
			toolMessages = append(toolMessages, message)
		case "user":
			userMessages = append(userMessages, message)
		}
	}

	require.Len(t, assistantCalls, 2)
	firstCalls := assistantCalls[0].ParseToolCalls()
	require.Len(t, firstCalls, 1)
	assert.Equal(t, "function", firstCalls[0].Type)
	assert.Equal(t, "exec_command", firstCalls[0].Function.Name)
	require.NotNil(t, assistantCalls[0].ReasoningContent)
	assert.Equal(t, "thinking", *assistantCalls[0].ReasoningContent)

	secondCalls := assistantCalls[1].ParseToolCalls()
	require.Len(t, secondCalls, 1)
	assert.Equal(t, "function", secondCalls[0].Type)
	assert.Equal(t, "apply_patch", secondCalls[0].Function.Name)
	assert.Equal(t, `{"input":"*** Begin Patch"}`, secondCalls[0].Function.Arguments)

	require.Len(t, toolMessages, 2)
	assert.Equal(t, "call_1", toolMessages[0].ToolCallId)
	assert.Equal(t, "call_2", toolMessages[1].ToolCallId)

	// The orphan result is downgraded to a user message with a marker, and
	// every user message carries real content. Codex's command snapshot stays
	// in place as a user message rather than being folded into the system
	// prompt, which would invalidate the upstream prompt cache.
	require.Len(t, userMessages, 4)
	assert.Equal(t, "run it", userMessages[0].Content)
	assert.Contains(t, userMessages[1].Content, orphanToolOutputMarker)
	assert.Contains(t, userMessages[1].Content, "lost result")
	assert.Equal(t, "continue", userMessages[2].Content)
	assert.Contains(t, userMessages[3].Content, "<command_sessions>")
}

func TestResponsesHistoryDropsEmptyMessagesAndKeepsSnapshot(t *testing.T) {
	req := &dto.OpenAIResponsesRequest{
		Model: "glm-5.3-flash",
		Input: mustRawMessage(t, []map[string]any{
			{"type": "message", "role": "developer", "content": []map[string]any{{"type": "input_text", "text": "sys"}}},
			{"type": "message", "role": "user", "content": []map[string]any{{"type": "input_text", "text": "  "}}},
			{"type": "message", "role": "user", "content": []map[string]any{{"type": "input_text", "text": "first"}}},
			{"type": "message", "role": "assistant", "content": []map[string]any{{"type": "output_text", "text": "answer"}}},
			{"type": "message", "role": "developer", "content": []map[string]any{{"type": "input_text", "text": "<command_sessions>run</command_sessions>"}}},
			{"type": "message", "role": "user", "content": []map[string]any{{"type": "input_text", "text": "second"}}},
		}),
	}

	got, err := ResponsesRequestToChatCompletionsRequest(req)
	require.NoError(t, err)
	require.Len(t, got.Messages, 5)
	assert.Equal(t, "system", got.Messages[0].Role)
	assert.Equal(t, "user", got.Messages[1].Role)
	assert.Equal(t, "first", got.Messages[1].Content)
	assert.Equal(t, "assistant", got.Messages[2].Role)
	// The snapshot sits between the assistant answer and the next user turn so
	// the upstream prompt cache prefix stays intact.
	assert.Equal(t, "user", got.Messages[3].Role)
	assert.Contains(t, got.Messages[3].Content, "<command_sessions>")
	assert.Equal(t, "second", got.Messages[4].Content)
}

func TestResponsesMaxOutputTokensUsesLegacyField(t *testing.T) {
	maxTokens := uint(2048)
	got, err := ResponsesRequestToChatCompletionsRequest(&dto.OpenAIResponsesRequest{
		Model:           "glm-5.3-flash",
		MaxOutputTokens: &maxTokens,
	})
	require.NoError(t, err)
	require.NotNil(t, got.MaxTokens)
	assert.Equal(t, maxTokens, *got.MaxTokens)
	assert.Nil(t, got.MaxCompletionTokens)

	got, err = ResponsesRequestToChatCompletionsRequest(&dto.OpenAIResponsesRequest{
		Model:           "o4-mini",
		MaxOutputTokens: &maxTokens,
	})
	require.NoError(t, err)
	assert.Nil(t, got.MaxTokens)
	require.NotNil(t, got.MaxCompletionTokens)
	assert.Equal(t, maxTokens, *got.MaxCompletionTokens)
}

func TestToolChoiceFallsBackWhenHostedToolDropped(t *testing.T) {
	req := &dto.OpenAIResponsesRequest{
		Model:      "glm-5.3-flash",
		Tools:      mustRawMessage(t, codexTools()),
		ToolChoice: mustRawMessage(t, map[string]any{"type": "custom", "name": "apply_patch"}),
	}
	got, err := ResponsesRequestToChatCompletionsRequest(req)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"type": "function", "function": map[string]any{"name": "apply_patch"}}, got.ToolChoice)

	req.ToolChoice = mustRawMessage(t, map[string]any{"type": "web_search"})
	got, err = ResponsesRequestToChatCompletionsRequest(req)
	require.NoError(t, err)
	assert.Equal(t, "auto", got.ToolChoice)
}

func TestNamespaceToolsAreFlattened(t *testing.T) {
	req := &dto.OpenAIResponsesRequest{
		Model: "glm-5.3-flash",
		Tools: mustRawMessage(t, []map[string]any{
			{"type": "function", "name": "exec_command", "parameters": map[string]any{"type": "object", "properties": map[string]any{}}},
			{
				"type": "namespace", "name": "mcp__probe", "description": "probe tools",
				"tools": []map[string]any{
					{"type": "function", "name": "echo", "description": "Echo text",
						"parameters": map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}, "required": []any{"text"}}},
				},
			},
			{
				"type": "namespace", "name": "multi_agent_v1",
				"tools": []map[string]any{
					{"type": "function", "name": "spawn_agent", "parameters": map[string]any{"type": "object", "properties": map[string]any{}}},
				},
			},
			{"type": "web_search"},
		}),
		Input: mustRawMessage(t, []map[string]any{
			{"type": "message", "role": "user", "content": []map[string]any{{"type": "input_text", "text": "go"}}},
			{"type": "function_call", "name": "echo", "namespace": "mcp__probe", "call_id": "c1", "arguments": `{"text":"hi"}`},
			{"type": "function_call_output", "call_id": "c1", "output": "ok"},
		}),
	}

	got, err := ResponsesRequestToChatCompletionsRequest(req)
	require.NoError(t, err)

	names := make([]string, 0, len(got.Tools))
	for _, tool := range got.Tools {
		assert.Equal(t, "function", tool.Type)
		names = append(names, tool.Function.Name)
	}
	assert.ElementsMatch(t, []string{"exec_command", "mcp__probe__echo", "multi_agent_v1__spawn_agent"}, names)

	// The replayed namespaced call resolves to the flattened function name.
	var callName string
	for _, message := range got.Messages {
		for _, call := range message.ParseToolCalls() {
			callName = call.Function.Name
		}
	}
	assert.Equal(t, "mcp__probe__echo", callName)

	plan := BuildChatToolPlan(req)
	entry, ok := plan.Namespaced("mcp__probe__echo")
	require.True(t, ok)
	assert.Equal(t, "mcp__probe", entry.Namespace)
	assert.Equal(t, "echo", entry.Name)
	// The chat-side name keeps the namespace prefix; the Responses-side name is
	// the bare child tool name and the namespace travels separately.
	assert.Equal(t, "echo", plan.OriginalName("mcp__probe__echo"))
}

func TestToolOutputMediaMovedToUserMessage(t *testing.T) {
	req := &dto.OpenAIResponsesRequest{
		Model: "glm-5.3-flash",
		Tools: mustRawMessage(t, []map[string]any{
			{"type": "function", "name": "view_image", "parameters": map[string]any{"type": "object", "properties": map[string]any{}}},
		}),
		Input: mustRawMessage(t, []map[string]any{
			{"type": "message", "role": "user", "content": []map[string]any{{"type": "input_text", "text": "look"}}},
			{"type": "function_call", "name": "view_image", "call_id": "c1", "arguments": `{"path":"pic.png"}`},
			{"type": "function_call_output", "call_id": "c1", "output": []map[string]any{
				{"type": "input_image", "image_url": "data:image/png;base64,AAAA", "detail": "high"},
			}},
		}),
	}

	got, err := ResponsesRequestToChatCompletionsRequest(req)
	require.NoError(t, err)
	require.Len(t, got.Messages, 4)

	toolMessage := got.Messages[2]
	assert.Equal(t, "tool", toolMessage.Role)
	text, ok := toolMessage.Content.(string)
	require.True(t, ok)
	assert.Contains(t, text, chatToolMediaMarker)
	assert.NotContains(t, text, "base64")

	mediaMessage := got.Messages[3]
	assert.Equal(t, "user", mediaMessage.Role)
	parts, ok := mediaMessage.Content.([]any)
	require.True(t, ok)
	require.Len(t, parts, 1)
	part, ok := parts[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "image_url", part["type"])
	imageURL, ok := part["image_url"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "data:image/png;base64,AAAA", imageURL["url"])
	assert.Equal(t, "high", imageURL["detail"])
}
