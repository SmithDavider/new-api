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
	require.Len(t, items, 6)
	assert.Equal(t, `{"cmd":"ls"}`, items[1]["arguments"])
	assert.Equal(t, `{"stdout":"a"}`, items[2]["output"])
	assert.Equal(t, "", items[3]["output"])
	assert.Equal(t, `{"patch":"x"}`, items[4]["input"])
	assert.Equal(t, "ok\n{\"weird\":true}", items[5]["output"])
}

func TestNormalizeResponsesToolFieldsLeavesValidInputAlone(t *testing.T) {
	raw := json.RawMessage(`[{"type":"function_call_output","call_id":"c1","output":"ok"}]`)
	req := &dto.OpenAIResponsesRequest{Model: "m", Input: raw}
	assert.False(t, NormalizeResponsesToolFields(req))
	assert.JSONEq(t, string(raw), string(req.Input))
}

func TestNormalizeResponsesToolFieldsUnknownItemType(t *testing.T) {
	raw := json.RawMessage(`[{"type":"local_shell_call_output","call_id":"c1","output":{"stdout":"a"}}]`)
	req := &dto.OpenAIResponsesRequest{Model: "m", Input: raw}
	require.True(t, NormalizeResponsesToolFields(req))
	var items []map[string]any
	require.NoError(t, json.Unmarshal(req.Input, &items))
	assert.Equal(t, `{"stdout":"a"}`, items[0]["output"])
}

func TestNormalizeResponsesToolFieldsHoistsImage(t *testing.T) {
	raw := json.RawMessage(`[{"type":"function_call_output","call_id":"c1","output":[{"type":"input_image","image_url":{"url":"https://x/y.png","detail":"high"}}]}]`)
	req := &dto.OpenAIResponsesRequest{Model: "m", Input: raw}
	require.True(t, NormalizeResponsesToolFields(req))

	var items []map[string]any
	require.NoError(t, json.Unmarshal(req.Input, &items))
	require.Len(t, items, 2)
	assert.Equal(t, responsesToolMediaMarker, items[0]["output"])

	require.Equal(t, "message", items[1]["type"])
	assert.Equal(t, "user", items[1]["role"])
	content := items[1]["content"].([]any)
	require.Len(t, content, 2)
	part := content[1].(map[string]any)
	assert.Equal(t, "input_image", part["type"])
	assert.Equal(t, "https://x/y.png", part["image_url"])
	assert.Equal(t, "high", part["detail"])
}

func TestNormalizeResponsesBody(t *testing.T) {
	raw := []byte(`{"model":"m","stream":true,"input":[{"type":"mcp_call","call_id":"c1","output":{"a":1}}]}`)
	out, changed := NormalizeResponsesBody(raw)
	require.True(t, changed)
	var body map[string]any
	require.NoError(t, json.Unmarshal(out, &body))
	item := body["input"].([]any)[0].(map[string]any)
	assert.Equal(t, `{"a":1}`, item["output"])
	assert.Equal(t, true, body["stream"])
}

func TestNormalizeResponsesToolFieldsRewritesToolSearch(t *testing.T) {
	raw := json.RawMessage(`[
		{"type":"tool_search_call","call_id":"c1","arguments":{"query":"browser"}},
		{"type":"tool_search_output","call_id":"c1","output":{"tools":["a"]}}
	]`)
	req := &dto.OpenAIResponsesRequest{Model: "m", Input: raw}
	require.True(t, NormalizeResponsesToolFields(req))

	var items []map[string]any
	require.NoError(t, json.Unmarshal(req.Input, &items))
	require.Len(t, items, 2)
	assert.Equal(t, "function_call", items[0]["type"])
	assert.Equal(t, "tool_search", items[0]["name"])
	assert.Equal(t, `{"query":"browser"}`, items[0]["arguments"])
	assert.Equal(t, "function_call_output", items[1]["type"])
	assert.Equal(t, `{"tools":["a"]}`, items[1]["output"])

	// A second pass must be a no-op.
	assert.False(t, NormalizeResponsesToolFields(req))
}
