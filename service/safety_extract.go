package service

import (
	"encoding/json"
	"strings"
)

type SafetyMedia struct {
	Type     string `json:"type"`
	URL      string `json:"url,omitempty"`
	FileName string `json:"file_name,omitempty"`
	Data     string `json:"data,omitempty"`
}

type SafetyExtractedContent struct {
	Text          string
	Media         []SafetyMedia
	ScanTruncated bool
}

const safetyScanTextLimit = 2 << 20

var safetyMetadataKeys = map[string]struct{}{
	"id": {}, "model": {}, "type": {}, "role": {}, "name": {}, "call_id": {},
	"tool_call_id": {}, "item_id": {}, "event_id": {}, "response_id": {}, "output_index": {},
	"content_index": {}, "summary_index": {}, "mime_type": {}, "file_name": {}, "filename": {},
	"format": {}, "url": {}, "data": {}, "image_url": {}, "file_url": {}, "file_data": {},
	"encoding": {}, "sha256": {}, "detail": {}, "status": {}, "object": {}, "created_at": {},
	"logprobs": {}, "annotations": {},
}

func extractSafetyJSON(value any, key string, parentType string, out *SafetyExtractedContent) {
	switch typed := value.(type) {
	case string:
		if _, skip := safetyMetadataKeys[key]; skip {
			return
		}
		if len(out.Text) >= safetyScanTextLimit {
			out.ScanTruncated = true
			return
		}
		remaining := safetyScanTextLimit - len(out.Text)
		if len(typed) > remaining {
			typed = typed[:remaining]
			out.ScanTruncated = true
		}
		if typed != "" {
			if out.Text != "" {
				out.Text += "\n"
			}
			out.Text += typed
		}
	case []any:
		for _, item := range typed {
			extractSafetyJSON(item, key, parentType, out)
		}
	case map[string]any:
		itemType, _ := typed["type"].(string)
		if itemType == "" {
			itemType = parentType
		}
		switch itemType {
		case "input_image", "image_url":
			media := SafetyMedia{Type: "image"}
			if imageURL, ok := typed["image_url"].(string); ok {
				media.URL = imageURL
			} else if imageURL, ok := typed["image_url"].(map[string]any); ok {
				media.URL, _ = imageURL["url"].(string)
			}
			if media.URL != "" {
				out.Media = append(out.Media, media)
			}
		case "input_file", "file":
			media := SafetyMedia{Type: "file"}
			if fileURL, ok := typed["file_url"].(string); ok {
				media.URL = fileURL
			} else if fileURL, ok := typed["file_url"].(map[string]any); ok {
				media.URL, _ = fileURL["url"].(string)
			}
			if fileData, ok := typed["file_data"].(string); ok {
				media.Data = fileData
			}
			if fileName, ok := typed["filename"].(string); ok {
				media.FileName = fileName
			}
			if media.URL != "" || media.Data != "" || media.FileName != "" {
				out.Media = append(out.Media, media)
			}
		}
		for childKey, childValue := range typed {
			extractSafetyJSON(childValue, childKey, itemType, out)
		}
	}
}

// ExtractSafetyContentFromJSON walks the original request body so fields not
// represented by typed DTOs (tool output, custom tool input, files) are covered.
func ExtractSafetyContentFromJSON(raw []byte) SafetyExtractedContent {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return SafetyExtractedContent{Text: string(raw), ScanTruncated: len(raw) > safetyScanTextLimit}
	}
	out := SafetyExtractedContent{}
	extractSafetyJSON(value, "", "", &out)
	return out
}

// ExtractSafetyCurrentInputFromJSON extracts the current user turn instead of
// replaying every historical message. Codex sends the full conversation on each
// request; scanning all history would repeatedly block on old examples.
func ExtractSafetyCurrentInputFromJSON(raw []byte) SafetyExtractedContent {
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		return ExtractSafetyContentFromJSON(raw)
	}
	for _, key := range []string{"input", "messages"} {
		items, ok := value[key].([]any)
		if !ok {
			continue
		}
		start := -1
		for i, item := range items {
			m, ok := item.(map[string]any)
			if ok && strings.EqualFold(strings.TrimSpace(stringValue(m["role"])), "user") {
				start = i
			}
		}
		if start < 0 && len(items) > 0 {
			start = len(items) - 1
		}
		if start >= 0 {
			out := SafetyExtractedContent{}
			extractSafetyJSON(items[start:], key, "", &out)
			return out
		}
	}
	return ExtractSafetyContentFromJSON(raw)
}

func stringValue(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	return ""
}

func extractSafetyText(raw []byte) string {
	out := ExtractSafetyContentFromJSON(raw)
	return strings.TrimSpace(out.Text)
}
