package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/setting"
)

type safetyModerationResult struct {
	Flagged    bool            `json:"flagged"`
	Categories map[string]bool `json:"categories"`
}

type safetyModerationResponse struct {
	Results []safetyModerationResult `json:"results"`
}

// ReviewSafetyModeration sends extracted text and media references to an
// OpenAI-compatible moderation endpoint. It is optional; media is fail-closed
// by EvaluateSafety when no provider is enabled.
func ReviewSafetyModeration(ctx context.Context, content SafetyExtractedContent) (SafetyDecision, error) {
	policy := setting.SafetyPolicyConfig
	provider := policy.Moderation
	decision := SafetyDecision{}
	if !provider.Enabled {
		return decision, nil
	}
	if strings.TrimSpace(provider.Endpoint) == "" || strings.TrimSpace(provider.Model) == "" {
		return decision, fmt.Errorf("safety moderation endpoint and model are required")
	}

	parts := make([]any, 0, len(content.Media)+1)
	if strings.TrimSpace(content.Text) != "" {
		parts = append(parts, map[string]any{"type": "text", "text": content.Text})
	}
	for _, media := range content.Media {
		switch media.Type {
		case "image":
			if media.URL != "" {
				parts = append(parts, map[string]any{
					"type":      "image_url",
					"image_url": map[string]any{"url": media.URL},
				})
			}
		case "file":
			part := map[string]any{"type": "input_file"}
			if media.URL != "" {
				part["file_url"] = media.URL
			}
			if media.Data != "" {
				part["file_data"] = media.Data
			}
			if media.FileName != "" {
				part["filename"] = media.FileName
			}
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return decision, nil
	}

	payload := map[string]any{"model": provider.Model, "input": parts}
	body, err := json.Marshal(payload)
	if err != nil {
		return decision, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, provider.Endpoint, bytes.NewReader(body))
	if err != nil {
		return decision, err
	}
	req.Header.Set("Content-Type", "application/json")
	if provider.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+provider.APIKey)
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return decision, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return decision, fmt.Errorf("safety moderation returned HTTP %d", resp.StatusCode)
	}
	var result safetyModerationResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return decision, err
	}
	for _, item := range result.Results {
		if !item.Flagged {
			continue
		}
		decision.Matched = true
		decision.Action = strongerSafetyAction(decision.Action, policy.DefaultMode)
		for category, flagged := range item.Categories {
			if flagged {
				decision.Findings = append(decision.Findings, SafetyFinding{
					RuleID: "moderation-provider", Scope: setting.SafetyScopeGlobal,
					Direction: setting.SafetyDirectionInput, Action: policy.DefaultMode,
					Pattern: category,
				})
			}
		}
	}
	decision.Blocked = decision.Action == setting.SafetyModeBlock
	return decision, nil
}
