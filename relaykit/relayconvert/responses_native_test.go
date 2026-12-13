package relayconvert

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/QuantumNous/new-api/relaykit/dto"
)

func TestNormalizeResponsesToolFields(t *testing.T) {
	input := []any{
		map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "go"}}},
		map[string]any{"type": "function_call", "name": "exec_command", "call_id": "c1", "arguments": map[string]any{"cmd": "ls"}},
		map[string]any{"type": "function_call_output", "call_id": "c1", "output": map[string]any{"stdout": "a"}},
		map[string]any{"type": "function_call_output", "call_id": "c2", "output": nil},
		map[string]any{"type": "custom_tool_call", "name": "apply_patch", "call_id": "c3", "input": map[string]any{"patch": "x"}},
		map[string]any{"type": "custom_tool_call_output", "call_id": "c3", "output": []any{
			map[string]any{"type": "input_text", "text": "ok"},
			map[string]any{"weird": true},
		}},
	}
	raw, err := json.Marshal(input)
	require.NoError(t, err)
	req := &dto.OpenAIResponsesRequest{Model: "m", Input: raw}

	require.True(t, NormalizeResponsesToolFields(req))

	var items []map[string]any
	require.NoError(t, json.Unmarshal(req.Input, &items))
	assert.Equal(t, `{"cmd":"ls"}`, items[1]["arguments"])
	assert.Equal(t, `{"stdout":"a"}`, items[2]["output"])
	assert.Equal(t, "", items[3]["output"])
	assert.Equal(t, `{"patch":"x"}`, items[4]["input"])

	parts, ok := items[5]["output"].([]any)
	require.True(t, ok)
	require.Len(t, parts, 2)
	second, ok := parts[1].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "input_text", second["type"])
	assert.Contains(t, second["text"], "weird")
}

func TestNormalizeResponsesToolFieldsLeavesValidInputAlone(t *testing.T) {
	raw := json.RawMessage(`[{"type":"function_call_output","call_id":"c1","output":"ok"}]`)
	req := &dto.OpenAIResponsesRequest{Model: "m", Input: raw}
	assert.False(t, NormalizeResponsesToolFields(req))
	assert.JSONEq(t, string(raw), string(req.Input))
}
