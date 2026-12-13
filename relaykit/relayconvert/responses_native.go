package relayconvert

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/QuantumNous/new-api/relaykit/dto"
	kitutil "github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
)

const responsesToolMediaMarker = "[tool result media moved to the following message]"

// NormalizeResponsesToolFields rewrites tool payload fields that strict
// Responses gateways reject. Codex (and other clients) sometimes emit JSON
// objects or content-part arrays where a gateway only accepts a plain string:
//
//	input[28].output: must be string / must be array / must match anyOf
//
// The rewrite keeps the data: objects are serialized to JSON text, text parts
// are joined, and media parts are moved to a following user message (where
// Responses gateways accept images). It only touches native Responses bodies;
// the chat conversion path already handles these shapes itself.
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
	normalizedItems, changed := normalizeResponsesInputItems(items)
	if !changed {
		return false
	}
	encoded, err := kitutil.Marshal(normalizedItems)
	if err != nil {
		return false
	}
	req.Input = encoded
	return true
}

// NormalizeResponsesBody applies the same normalisation to a raw Responses
// request body, for pass-through channels that bypass request conversion.
func NormalizeResponsesBody(raw []byte) ([]byte, bool) {
	if len(raw) == 0 {
		return raw, false
	}
	if !bytes.Contains(raw, []byte(`"output"`)) && !bytes.Contains(raw, []byte(`"tool_search"`)) {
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
	normalizedInput, changed := normalizeResponsesInputItems(input)
	if !changed {
		return raw, false
	}
	body["input"] = normalizedInput
	encoded, err := json.Marshal(body)
	if err != nil {
		return raw, false
	}
	return encoded, true
}

func normalizeResponsesInputItems(items []any) ([]any, bool) {
	out := make([]any, 0, len(items))
	changed := false
	for _, rawItem := range items {
		item, ok := rawItem.(map[string]any)
		if !ok {
			out = append(out, rawItem)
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
		case "tool_search_call":
			// Strict gateways only accept a string `arguments` and trip over the
			// private tool_search item type; replay it as a plain function call.
			item = rewriteToolSearchCall(item)
			changed = true
		case "tool_search_output":
			item = rewriteToolSearchOutput(item)
			changed = true
		}
		if itemType == "computer_call_output" {
			// Computer outputs legitimately carry an object payload.
			out = append(out, item)
			continue
		}
		if _, hasOutput := item["output"]; hasOutput {
			media, outputChanged := normalizeResponsesToolOutputToString(item)
			if outputChanged {
				changed = true
			}
			out = append(out, item)
			if len(media) > 0 {
				out = append(out, responsesToolMediaMessage(media))
				changed = true
			}
			continue
		}
		out = append(out, item)
	}
	return out, changed
}

// rewriteToolSearchCall turns a private tool_search_call item into a plain
// function_call so gateways that reject the extension item type still accept
// the replayed history.
func rewriteToolSearchCall(item map[string]any) map[string]any {
	arguments := item["arguments"]
	argumentText := "{}"
	if text, ok := arguments.(string); ok && strings.TrimSpace(text) != "" {
		argumentText = text
	} else if arguments != nil {
		argumentText = marshalResponsesCompact(arguments)
	}
	rewritten := map[string]any{
		"type":      "function_call",
		"name":      "tool_search",
		"call_id":   responsesItemCallID(item),
		"arguments": argumentText,
	}
	if id := strings.TrimSpace(kitutil.Interface2String(item["id"])); id != "" {
		rewritten["id"] = id
	}
	return rewritten
}

// rewriteToolSearchOutput turns a private tool_search_output item into a plain
// function_call_output; the payload is serialised to a string when needed.
func rewriteToolSearchOutput(item map[string]any) map[string]any {
	payload := item["output"]
	if payload == nil {
		payload = item["tools"]
	}
	output := ""
	switch typed := payload.(type) {
	case nil:
	case string:
		output = typed
	default:
		output = marshalResponsesCompact(typed)
	}
	rewritten := map[string]any{
		"type":    "function_call_output",
		"call_id": responsesItemCallID(item),
		"output":  output,
	}
	if id := strings.TrimSpace(kitutil.Interface2String(item["id"])); id != "" {
		rewritten["id"] = id
	}
	return rewritten
}

func responsesItemCallID(item map[string]any) string {
	callID := strings.TrimSpace(kitutil.Interface2String(item["call_id"]))
	if callID != "" {
		return callID
	}
	return strings.TrimSpace(kitutil.Interface2String(item["id"]))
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

// normalizeResponsesToolOutputToString collapses a tool result into the string
// form every strict gateway accepts. Media parts are returned separately so the
// caller can attach them as a following user message; text parts are joined and
// unknown parts are embedded as JSON text.
func normalizeResponsesToolOutputToString(item map[string]any) ([]any, bool) {
	value, exists := item["output"]
	if !exists || value == nil {
		item["output"] = ""
		return nil, true
	}
	switch typed := value.(type) {
	case string:
		return nil, false
	case []any:
		texts := make([]string, 0, len(typed))
		media := make([]any, 0, len(typed))
		for _, rawPart := range typed {
			part, ok := rawPart.(map[string]any)
			if !ok {
				texts = append(texts, marshalResponsesCompact(rawPart))
				continue
			}
			partType := strings.TrimSpace(kitutil.Interface2String(part["type"]))
			switch partType {
			case "input_text", "output_text", "text":
				texts = append(texts, kitutil.Interface2String(part["text"]))
			case "input_image":
				if normalized, ok := normalizeResponsesImagePart(part); ok {
					media = append(media, normalized)
				} else {
					texts = append(texts, marshalResponsesCompact(part))
				}
			case "input_file":
				media = append(media, part)
			case "input_audio":
				media = append(media, part)
			default:
				texts = append(texts, marshalResponsesCompact(part))
			}
		}
		text := ""
		if len(media) > 0 {
			text = responsesToolMediaMarker
		}
		if joined := strings.TrimSpace(strings.Join(texts, "\n")); joined != "" {
			if text != "" {
				text += "\n"
			}
			text += joined
		}
		item["output"] = text
		return media, true
	default:
		item["output"] = marshalResponsesCompact(typed)
		return nil, true
	}
}

func normalizeResponsesImagePart(part map[string]any) (map[string]any, bool) {
	normalized := make(map[string]any, len(part))
	for key, value := range part {
		normalized[key] = value
	}
	normalized["type"] = "input_image"
	if url, ok := normalized["image_url"].(map[string]any); ok {
		flat := kitutil.Interface2String(url["url"])
		if flat == "" {
			return nil, false
		}
		normalized["image_url"] = flat
		if _, hasDetail := normalized["detail"]; !hasDetail {
			if detail := kitutil.Interface2String(url["detail"]); detail != "" {
				normalized["detail"] = detail
			}
		}
		return normalized, true
	}
	if imageURL, ok := normalized["image_url"].(string); ok && imageURL != "" {
		return normalized, false
	}
	if fileID, ok := normalized["file_id"].(string); ok && fileID != "" {
		return normalized, false
	}
	return nil, false
}

func responsesToolMediaMessage(media []any) map[string]any {
	content := make([]any, 0, len(media)+1)
	content = append(content, map[string]any{
		"type": "input_text",
		"text": "[tool result media attached]",
	})
	content = append(content, media...)
	return map[string]any{
		"type":    "message",
		"role":    "user",
		"content": content,
	}
}

func marshalResponsesCompact(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return kitutil.Interface2String(value)
	}
	return string(encoded)
}
