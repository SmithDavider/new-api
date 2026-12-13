package relayconvert

import (
	"encoding/json"
	"strings"

	"github.com/QuantumNous/new-api/relaykit/dto"
	kitutil "github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
)

var responsesToolOutputItemTypes = map[string]bool{
	"function_call_output":  true,
	"custom_tool_call_output": true,
	"tool_search_output":    true,
}

// NormalizeResponsesToolFields rewrites tool payload fields that strict
// Responses gateways reject. Codex (and other clients) sometimes emit JSON
// objects where the protocol requires a string or an array of content parts,
// e.g. a function_call_output produced by a client-side or MCP tool:
//
//	input[28].output: must be string / must be array / must match anyOf
//
// The rewrite keeps the data (objects are serialized to JSON text) so the
// upstream can validate the request. It only touches native Responses bodies;
// the chat conversion path already serializes these fields itself.
func NormalizeResponsesToolFields(req *dto.OpenAIResponsesRequest) bool {
	if req == nil || len(req.Input) == 0 {
		return false
	}
	if kitutil.GetJsonType(req.Input) != "array" {
		return false
	}
	var items []any
	if err := kitutil.Unmarshal(req.Input, &items); err != nil {
		return false
	}

	changed := false
	for _, rawItem := range items {
		item, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		itemType := strings.TrimSpace(kitutil.Interface2String(item["type"]))
		switch {
		case itemType == "function_call":
			if normalizeResponsesStringField(item, "arguments") {
				changed = true
			}
		case itemType == "custom_tool_call":
			if normalizeResponsesStringField(item, "input") {
				changed = true
			}
		case responsesToolOutputItemTypes[itemType]:
			if normalizeResponsesToolOutputField(item) {
				changed = true
			}
		}
	}
	if !changed {
		return false
	}
	encoded, err := kitutil.Marshal(items)
	if err != nil {
		return false
	}
	req.Input = encoded
	return true
}

func normalizeResponsesStringField(item map[string]any, key string) bool {
	value, exists := item[key]
	if !exists {
		return false
	}
	switch typed := value.(type) {
	case nil:
		item[key] = ""
		return true
	case string:
		return false
	default:
		item[key] = marshalResponsesCompact(typed)
		return true
	}
}

func normalizeResponsesToolOutputField(item map[string]any) bool {
	value, exists := item["output"]
	if !exists || value == nil {
		item["output"] = ""
		return true
	}
	switch typed := value.(type) {
	case string:
		return false
	case []any:
		changed := false
		for index, rawPart := range typed {
			part, ok := rawPart.(map[string]any)
			if !ok {
				typed[index] = map[string]any{"type": "input_text", "text": marshalResponsesCompact(rawPart)}
				changed = true
				continue
			}
			if !isResponsesToolContentPart(part) {
				typed[index] = map[string]any{"type": "input_text", "text": marshalResponsesCompact(part)}
				changed = true
			}
		}
		if changed {
			item["output"] = typed
		}
		return changed
	default:
		item["output"] = marshalResponsesCompact(typed)
		return true
	}
}

func isResponsesToolContentPart(part map[string]any) bool {
	switch strings.TrimSpace(kitutil.Interface2String(part["type"])) {
	case "input_text", "input_image", "input_file", "input_audio":
		return true
	}
	return false
}

func marshalResponsesCompact(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return kitutil.Interface2String(value)
	}
	return string(encoded)
}
