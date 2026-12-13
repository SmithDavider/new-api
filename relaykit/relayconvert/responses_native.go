package relayconvert

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/QuantumNous/new-api/relaykit/dto"
	kitutil "github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
)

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
	if !normalizeResponsesInputItems(items) {
		return false
	}
	encoded, err := kitutil.Marshal(items)
	if err != nil {
		return false
	}
	req.Input = encoded
	return true
}

// NormalizeResponsesBody applies the same normalisation to a raw Responses
// request body, for pass-through channels that bypass request conversion.
func NormalizeResponsesBody(raw []byte) ([]byte, bool) {
	if len(raw) == 0 || !bytes.Contains(raw, []byte(`"output"`)) {
		return raw, false
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		return raw, false
	}
	input, ok := body["input"].([]any)
	if !ok {
		return raw, false
	}
	if !normalizeResponsesInputItems(input) {
		return raw, false
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return raw, false
	}
	return encoded, true
}

func normalizeResponsesInputItems(items []any) bool {
	changed := false
	for _, rawItem := range items {
		item, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		itemType := strings.TrimSpace(kitutil.Interface2String(item["type"]))
		switch itemType {
		case "function_call":
			if normalizeResponsesStringField(item, "arguments") {
				changed = true
			}
		case "custom_tool_call":
			if normalizeResponsesStringField(item, "input") {
				changed = true
			}
		case "computer_call_output":
			// Computer outputs legitimately carry an object payload.
			continue
		}
		// Any other item carrying an `output` field is a tool result whose
		// payload must be a string or a content-part array. Codex has emitted
		// `local_shell_call_output`, `mcp_call` and similar item types over
		// time, so match on the field rather than on an allow-list of types.
		if _, hasOutput := item["output"]; hasOutput {
			if normalizeResponsesToolOutputField(item) {
				changed = true
			}
		}
	}
	return changed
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
			replacement, partChanged := normalizeResponsesToolPart(rawPart)
			if partChanged {
				typed[index] = replacement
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

// normalizeResponsesToolPart validates one element of a tool-result content
// array. Parts outside the Responses schema are wrapped as input_text so the
// whole request keeps validating without losing data.
func normalizeResponsesToolPart(rawPart any) (any, bool) {
	part, ok := rawPart.(map[string]any)
	if !ok {
		return map[string]any{"type": "input_text", "text": marshalResponsesCompact(rawPart)}, true
	}
	partType := strings.TrimSpace(kitutil.Interface2String(part["type"]))
	switch partType {
	case "input_text", "output_text", "text":
		normalized := make(map[string]any, len(part))
		for key, value := range part {
			normalized[key] = value
		}
		normalized["type"] = "input_text"
		if _, ok := normalized["text"].(string); ok {
			return normalized, partType != "input_text"
		}
		normalized["text"] = marshalResponsesCompact(normalized["text"])
		return normalized, true
	case "input_image":
		normalized := make(map[string]any, len(part))
		for key, value := range part {
			normalized[key] = value
		}
		if url, ok := normalized["image_url"].(map[string]any); ok {
			if flat := kitutil.Interface2String(url["url"]); flat != "" {
				normalized["image_url"] = flat
				if _, hasDetail := normalized["detail"]; !hasDetail {
					if detail := kitutil.Interface2String(url["detail"]); detail != "" {
						normalized["detail"] = detail
					}
				}
				return normalized, true
			}
		}
		if imageURL, ok := normalized["image_url"].(string); ok && imageURL != "" {
			return normalized, false
		}
		if fileID, ok := normalized["file_id"].(string); ok && fileID != "" {
			return normalized, false
		}
		return map[string]any{"type": "input_text", "text": marshalResponsesCompact(part)}, true
	case "input_file":
		if fileID, ok := part["file_id"].(string); ok && fileID != "" {
			return part, false
		}
		if fileData, ok := part["file_data"].(string); ok && fileData != "" {
			return part, false
		}
		return map[string]any{"type": "input_text", "text": marshalResponsesCompact(part)}, true
	case "input_audio":
		if _, ok := part["input_audio"].(map[string]any); ok {
			return part, false
		}
		return map[string]any{"type": "input_text", "text": marshalResponsesCompact(part)}, true
	default:
		return map[string]any{"type": "input_text", "text": marshalResponsesCompact(part)}, true
	}
}

func marshalResponsesCompact(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return kitutil.Interface2String(value)
	}
	return string(encoded)
}
