package oaichat

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/relayconvert/convmeta"
)

func codexToolPlan() convmeta.ResponsesChatToolPlan {
	return convmeta.ResponsesChatToolPlan{
		ChatNames: map[string]string{
			"apply_patch": "apply_patch",
			"tool_search": "tool_search",
		},
		OriginalNames: map[string]string{
			"apply_patch": "apply_patch",
			"tool_search": "tool_search",
		},
		CustomTools:    map[string]string{"apply_patch": "apply_patch"},
		ToolSearchName: "tool_search",
	}
}

func chatToolCalls(t *testing.T, calls ...dto.ToolCallRequest) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(calls)
	require.NoError(t, err)
	return raw
}

func TestChatResponseRestoresCodexToolItems(t *testing.T) {
	reasoning := "need to patch"
	resp := &dto.OpenAITextResponse{
		Id:    "chatcmpl-1",
		Model: "glm-5.3-flash",
		Choices: []dto.OpenAITextResponseChoice{
			{
				Message: dto.Message{
					Content:          "done",
					ReasoningContent: &reasoning,
					ToolCalls: chatToolCalls(t,
						dto.ToolCallRequest{ID: "call_1", Type: "function", Function: dto.FunctionRequest{Name: "apply_patch", Arguments: `{"input":"*** Begin Patch"}`}},
						dto.ToolCallRequest{ID: "call_2", Type: "function", Function: dto.FunctionRequest{Name: "tool_search", Arguments: `{"query":"browser","limit":2}`}},
						dto.ToolCallRequest{ID: "call_3", Type: "function", Function: dto.FunctionRequest{Name: "exec_command", Arguments: `{"cmd":"ls"}`}},
					),
				},
			},
		},
	}

	out, _, err := ChatCompletionsResponseToResponsesResponseWithToolPlan(resp, "resp_1", codexToolPlan())
	require.NoError(t, err)
	require.Len(t, out.Output, 5)

	assert.Equal(t, "message", out.Output[0].Type)
	assert.Equal(t, "done", out.Output[0].Content[0].Text)

	require.Equal(t, "reasoning", out.Output[1].Type)
	require.Len(t, out.Output[1].Summary, 1)
	assert.Equal(t, "summary_text", out.Output[1].Summary[0].Type)
	assert.Equal(t, reasoning, out.Output[1].Summary[0].Text)

	assert.Equal(t, "custom_tool_call", out.Output[2].Type)
	assert.Equal(t, "apply_patch", out.Output[2].Name)
	assert.Equal(t, "*** Begin Patch", out.Output[2].Input)
	assert.Equal(t, "call_1", out.Output[2].CallId)

	assert.Equal(t, "tool_search_call", out.Output[3].Type)
	assert.Equal(t, "client", out.Output[3].Execution)
	assert.Equal(t, "browser", jsonField(t, out.Output[3].Arguments, "query"))

	assert.Equal(t, "function_call", out.Output[4].Type)
	assert.Equal(t, "exec_command", out.Output[4].Name)
}

func TestChatStreamRestoresCustomToolInputEvents(t *testing.T) {
	state := NewChatToResponsesStreamStateWithToolPlan("resp_1", "glm-5.3-flash", codexToolPlan())

	content := "hello"
	reasoning := "thinking"
	index := 0
	chunks := []dto.ChatCompletionsStreamResponse{
		{Id: "chatcmpl-1", Model: "glm-5.3-flash", Choices: []dto.ChatCompletionsStreamResponseChoice{{Delta: dto.ChatCompletionsStreamResponseChoiceDelta{Content: &content, ReasoningContent: &reasoning}}}},
		{Id: "chatcmpl-1", Choices: []dto.ChatCompletionsStreamResponseChoice{{Delta: dto.ChatCompletionsStreamResponseChoiceDelta{ToolCalls: []dto.ToolCallResponse{{Index: &index, ID: "call_1", Function: dto.FunctionResponse{Name: "apply_patch", Arguments: `{"input":"*** Begin`}}}}}}},
		{Id: "chatcmpl-1", Choices: []dto.ChatCompletionsStreamResponseChoice{{Delta: dto.ChatCompletionsStreamResponseChoiceDelta{ToolCalls: []dto.ToolCallResponse{{Index: &index, Function: dto.FunctionResponse{Arguments: ` Patch"}`}}}}}}},
	}
	finish := "tool_calls"
	chunks = append(chunks, dto.ChatCompletionsStreamResponse{
		Id:      "chatcmpl-1",
		Choices: []dto.ChatCompletionsStreamResponseChoice{{FinishReason: &finish}},
		Usage:   &dto.Usage{PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15},
	})

	var events []ChatToResponsesStreamEvent
	for i := range chunks {
		batch, err := ChatCompletionsStreamChunkToResponsesEvents(&chunks[i], state)
		require.NoError(t, err)
		events = append(events, batch...)
	}
	events = append(events, FinalizeChatCompletionsStreamToResponses(state)...)

	var sawCustomDelta, sawCustomDone, sawTextDone bool
	var completed *dto.OpenAIResponsesResponse
	for _, event := range events {
		switch event.Type {
		case responsesEventCustomInputDelta:
			sawCustomDelta = true
			assert.Equal(t, "*** Begin Patch", event.Payload.Delta)
		case responsesEventCustomInputDone:
			sawCustomDone = true
			assert.Equal(t, "*** Begin Patch", event.Payload.Input)
		case responsesEventOutputTextDone:
			sawTextDone = true
			assert.Equal(t, "hello", event.Payload.Text)
		case responsesEventCompleted:
			completed = event.Payload.Response
		}
	}
	assert.True(t, sawCustomDelta)
	assert.True(t, sawCustomDone)
	assert.True(t, sawTextDone)
	require.NotNil(t, completed)
	require.NotNil(t, completed.Usage)
	assert.Equal(t, 15, completed.Usage.TotalTokens)

	var customItem *dto.ResponsesOutput
	for i := range completed.Output {
		if completed.Output[i].Type == responsesOutputTypeCustomToolCall {
			customItem = &completed.Output[i]
		}
	}
	require.NotNil(t, customItem)
	assert.Equal(t, "apply_patch", customItem.Name)
	assert.Equal(t, "*** Begin Patch", customItem.Input)
	assert.Equal(t, "call_1", customItem.CallId)
}

func TestChatStreamKeepsFunctionCallsAsFunctions(t *testing.T) {
	state := NewChatToResponsesStreamStateWithToolPlan("resp_2", "glm-5.3-flash", codexToolPlan())
	index := 0
	chunk := &dto.ChatCompletionsStreamResponse{
		Id: "chatcmpl-2",
		Choices: []dto.ChatCompletionsStreamResponseChoice{{
			Delta: dto.ChatCompletionsStreamResponseChoiceDelta{ToolCalls: []dto.ToolCallResponse{{Index: &index, ID: "call_9", Function: dto.FunctionResponse{Name: "exec_command", Arguments: `{"cmd":"ls"}`}}}},
		}},
	}
	events, err := ChatCompletionsStreamChunkToResponsesEvents(chunk, state)
	require.NoError(t, err)
	finish := "tool_calls"
	chunk.Choices = []dto.ChatCompletionsStreamResponseChoice{{FinishReason: &finish}}
	more, err := ChatCompletionsStreamChunkToResponsesEvents(chunk, state)
	require.NoError(t, err)
	events = append(events, more...)
	events = append(events, FinalizeChatCompletionsStreamToResponses(state)...)

	var done *dto.ResponsesOutput
	for _, event := range events {
		if event.Type == responsesEventOutputItemDone && event.Payload.Item != nil && event.Payload.Item.Type == responsesOutputTypeFunctionCall {
			done = event.Payload.Item
		}
	}
	require.NotNil(t, done)
	assert.Equal(t, "exec_command", done.Name)
}

func jsonField(t *testing.T, raw json.RawMessage, field string) any {
	t.Helper()
	var payload map[string]any
	require.NoError(t, json.Unmarshal(raw, &payload))
	return payload[field]
}

func TestChatResponseRestoresNamespace(t *testing.T) {
	plan := convmeta.ResponsesChatToolPlan{
		OriginalNames:   map[string]string{"mcp__probe__echo": "echo"},
		NamespacedNames: map[string]convmeta.ResponsesNamespacedTool{"mcp__probe__echo": {Namespace: "mcp__probe", Name: "echo"}},
	}
	resp := &dto.OpenAITextResponse{
		Id: "chatcmpl-3",
		Choices: []dto.OpenAITextResponseChoice{{
			Message: dto.Message{ToolCalls: chatToolCalls(t,
				dto.ToolCallRequest{ID: "call_ns", Type: "function", Function: dto.FunctionRequest{Name: "mcp__probe__echo", Arguments: `{"text":"hi"}`}},
			)},
		}},
	}

	out, _, err := ChatCompletionsResponseToResponsesResponseWithToolPlan(resp, "resp_3", plan)
	require.NoError(t, err)
	require.Len(t, out.Output, 1)
	assert.Equal(t, responsesOutputTypeFunctionCall, out.Output[0].Type)
	assert.Equal(t, "echo", out.Output[0].Name)
	assert.Equal(t, "mcp__probe", out.Output[0].Namespace)
}
