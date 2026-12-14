package setting

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	SafetyModeAudit  = "audit"
	SafetyModeRedact = "redact"
	SafetyModeBlock  = "block"

	SafetyDirectionInput  = "input"
	SafetyDirectionOutput = "output"
	SafetyDirectionBoth   = "both"

	SafetyScopeGlobal  = "global"
	SafetyScopeUser    = "user"
	SafetyScopeToken   = "token"
	SafetyScopeModel   = "model"
	SafetyScopeChannel = "channel"

	SafetyMediaPolicyBlockIfUnscanned = "block_if_unscanned"
	SafetyMediaPolicyAudit            = "audit"
)

const DefaultSafetyPolicyJSON = `{
  "enabled": true,
  "default_mode": "audit",
  "dangerous_command_mode": "block",
  "stream_window_bytes": 4096,
  "audit_retention_days": 30,
  "media_policy": "block_if_unscanned",
  "rules": [],
  "moderation": {
    "enabled": false,
    "endpoint": "",
    "api_key": "",
    "model": ""
  }
}`

type SafetyRule struct {
	ID        string `json:"id"`
	Scope     string `json:"scope"`
	Value     string `json:"value"`
	Direction string `json:"direction"`
	Action    string `json:"action"`
	Pattern   string `json:"pattern"`
	Regex     bool   `json:"regex"`
}

type SafetyModerationConfig struct {
	Enabled  bool   `json:"enabled"`
	Endpoint string `json:"endpoint"`
	APIKey   string `json:"api_key"`
	Model    string `json:"model"`
}

type SafetyPolicy struct {
	Enabled              bool                   `json:"enabled"`
	DefaultMode          string                 `json:"default_mode"`
	DangerousCommandMode string                 `json:"dangerous_command_mode"`
	StreamWindowBytes    int                    `json:"stream_window_bytes"`
	AuditRetentionDays   int                    `json:"audit_retention_days"`
	MediaPolicy          string                 `json:"media_policy"`
	Rules                []SafetyRule           `json:"rules"`
	Moderation           SafetyModerationConfig `json:"moderation"`
}

var SafetyPolicyConfig = DefaultSafetyPolicy()
var SafetyPolicyConfigured = false

func DefaultSafetyPolicy() SafetyPolicy {
	policy := SafetyPolicy{}
	if err := json.Unmarshal([]byte(DefaultSafetyPolicyJSON), &policy); err != nil {
		panic(err)
	}
	return policy
}

func NormalizeSafetyPolicy(policy *SafetyPolicy) error {
	if policy == nil {
		return fmt.Errorf("safety policy is nil")
	}
	if policy.DefaultMode == "" {
		policy.DefaultMode = SafetyModeAudit
	}
	if policy.DangerousCommandMode == "" {
		policy.DangerousCommandMode = SafetyModeBlock
	}
	if policy.StreamWindowBytes <= 0 {
		policy.StreamWindowBytes = 4096
	}
	if policy.AuditRetentionDays < 0 {
		policy.AuditRetentionDays = 0
	}
	if policy.MediaPolicy == "" {
		policy.MediaPolicy = SafetyMediaPolicyBlockIfUnscanned
	}
	if policy.Rules == nil {
		policy.Rules = []SafetyRule{}
	}
	if err := validateSafetyMode(policy.DefaultMode); err != nil {
		return fmt.Errorf("default_mode: %w", err)
	}
	if err := validateSafetyMode(policy.DangerousCommandMode); err != nil {
		return fmt.Errorf("dangerous_command_mode: %w", err)
	}
	if policy.MediaPolicy != SafetyMediaPolicyBlockIfUnscanned && policy.MediaPolicy != SafetyMediaPolicyAudit {
		return fmt.Errorf("unsupported media_policy %q", policy.MediaPolicy)
	}
	for i := range policy.Rules {
		rule := &policy.Rules[i]
		if strings.TrimSpace(rule.ID) == "" {
			rule.ID = fmt.Sprintf("rule-%d", i+1)
		}
		if err := validateSafetyMode(rule.Action); err != nil {
			return fmt.Errorf("rules[%d].action: %w", i, err)
		}
		if rule.Scope == "" {
			rule.Scope = SafetyScopeGlobal
		}
		if rule.Direction == "" {
			rule.Direction = SafetyDirectionBoth
		}
		if rule.Direction != SafetyDirectionInput && rule.Direction != SafetyDirectionOutput && rule.Direction != SafetyDirectionBoth {
			return fmt.Errorf("rules[%d].direction: unsupported %q", i, rule.Direction)
		}
		if rule.Scope != SafetyScopeGlobal && rule.Scope != SafetyScopeUser && rule.Scope != SafetyScopeToken && rule.Scope != SafetyScopeModel && rule.Scope != SafetyScopeChannel {
			return fmt.Errorf("rules[%d].scope: unsupported %q", i, rule.Scope)
		}
		if strings.TrimSpace(rule.Pattern) == "" {
			return fmt.Errorf("rules[%d].pattern is required", i)
		}
	}
	return nil
}

func validateSafetyMode(mode string) error {
	switch mode {
	case SafetyModeAudit, SafetyModeRedact, SafetyModeBlock:
		return nil
	default:
		return fmt.Errorf("unsupported mode %q", mode)
	}
}

func SafetyPolicyToJSON() string {
	data, err := json.Marshal(SafetyPolicyConfig)
	if err != nil {
		return DefaultSafetyPolicyJSON
	}
	return string(data)
}

func UpdateSafetyPolicyFromJSON(value string) error {
	policy := DefaultSafetyPolicy()
	if strings.TrimSpace(value) != "" {
		if err := json.Unmarshal([]byte(value), &policy); err != nil {
			return err
		}
	}
	if err := NormalizeSafetyPolicy(&policy); err != nil {
		return err
	}
	SafetyPolicyConfig = policy
	SafetyPolicyConfigured = true
	return nil
}

func SafetyPolicyActive() bool {
	return SafetyPolicyConfigured && SafetyPolicyConfig.Enabled
}

func SafetyPolicySnapshot() SafetyPolicy {
	policy := SafetyPolicyConfig
	policy.Rules = append([]SafetyRule(nil), SafetyPolicyConfig.Rules...)
	return policy
}
