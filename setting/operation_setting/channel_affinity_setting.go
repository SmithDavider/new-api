package operation_setting

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/setting/config"
)

const (
	ChannelAffinitySessionValueModeAffinityKeyHMAC  = "affinity_key_hmac"
	ChannelAffinitySessionValueModeClientHeaderHMAC = "client_header_hmac"
	ChannelAffinitySessionValueModeFixed            = "fixed"

	ChannelAffinitySessionFallbackModeRequestUUID = "request_uuid"
	ChannelAffinitySessionFallbackModeFixed       = "fixed"
)

type ChannelAffinityKeySource struct {
	Type string `json:"type"` // context_int, context_string, request_header, gjson
	Key  string `json:"key,omitempty"`
	Path string `json:"path,omitempty"`
}

type ChannelAffinityRule struct {
	Name             string                     `json:"name"`
	ModelRegex       []string                   `json:"model_regex"`
	PathRegex        []string                   `json:"path_regex"`
	UserAgentInclude []string                   `json:"user_agent_include,omitempty"`
	KeySources       []ChannelAffinityKeySource `json:"key_sources"`

	ValueRegex string `json:"value_regex"`
	TTLSeconds int    `json:"ttl_seconds"`

	ParamOverrideTemplate map[string]interface{} `json:"param_override_template,omitempty"`

	SessionHeader        string `json:"session_header,omitempty"`
	SessionValueMode     string `json:"session_value_mode,omitempty"`
	SessionFallbackMode  string `json:"session_fallback_mode,omitempty"`
	SessionTenantScope   *bool  `json:"session_tenant_scope,omitempty"`
	PreserveClientHeader bool   `json:"preserve_client_header,omitempty"`
	SessionFixedValue    string `json:"session_fixed_value,omitempty"`

	SkipRetryOnFailure bool `json:"skip_retry_on_failure"`

	IncludeUsingGroup bool `json:"include_using_group"`
	IncludeModelName  bool `json:"include_model_name"`
	IncludeRuleName   bool `json:"include_rule_name"`
}

func (r ChannelAffinityRule) SessionValueModeOrDefault() string {
	mode := strings.ToLower(strings.TrimSpace(r.SessionValueMode))
	if mode == "" {
		return ChannelAffinitySessionValueModeAffinityKeyHMAC
	}
	return mode
}

func (r ChannelAffinityRule) SessionFallbackModeOrDefault() string {
	mode := strings.ToLower(strings.TrimSpace(r.SessionFallbackMode))
	if mode == "" {
		return ChannelAffinitySessionFallbackModeRequestUUID
	}
	return mode
}

func (r ChannelAffinityRule) SessionTenantScopeEnabled() bool {
	return r.SessionTenantScope == nil || *r.SessionTenantScope
}

// ValidateChannelAffinityRulesJSON validates the JSON stored in the
// channel_affinity_setting.rules option before it is persisted.
func ValidateChannelAffinityRulesJSON(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var rules []ChannelAffinityRule
	if err := json.Unmarshal([]byte(raw), &rules); err != nil {
		return fmt.Errorf("渠道亲和性规则不是有效的 JSON 数组: %w", err)
	}
	return ValidateChannelAffinityRules(rules)
}

func ValidateChannelAffinityRules(rules []ChannelAffinityRule) error {
	for i, rule := range rules {
		if err := rule.Validate(); err != nil {
			name := strings.TrimSpace(rule.Name)
			if name == "" {
				name = fmt.Sprintf("#%d", i+1)
			}
			return fmt.Errorf("规则 %s: %w", name, err)
		}
	}
	return nil
}

func (r ChannelAffinityRule) Validate() error {
	header := strings.TrimSpace(r.SessionHeader)
	if header == "" {
		return nil
	}
	if !isValidChannelAffinityHeaderName(header) {
		return fmt.Errorf("会话头名称无效: %q", header)
	}
	if isProtectedChannelAffinityHeader(header) {
		return fmt.Errorf("会话头名称不能使用受保护 header: %q", header)
	}

	valueMode := r.SessionValueModeOrDefault()
	switch valueMode {
	case ChannelAffinitySessionValueModeAffinityKeyHMAC,
		ChannelAffinitySessionValueModeClientHeaderHMAC,
		ChannelAffinitySessionValueModeFixed:
	default:
		return fmt.Errorf("未知的会话值来源: %q", valueMode)
	}

	fallbackMode := r.SessionFallbackModeOrDefault()
	switch fallbackMode {
	case ChannelAffinitySessionFallbackModeRequestUUID,
		ChannelAffinitySessionFallbackModeFixed:
	default:
		return fmt.Errorf("未知的会话兜底方式: %q", fallbackMode)
	}

	if valueMode == ChannelAffinitySessionValueModeFixed || fallbackMode == ChannelAffinitySessionFallbackModeFixed {
		fixedValue := strings.TrimSpace(r.SessionFixedValue)
		if fixedValue == "" {
			return fmt.Errorf("固定值模式必须填写会话固定值")
		}
		if strings.ContainsAny(fixedValue, "\r\n") {
			return fmt.Errorf("会话固定值不能包含换行")
		}
	}
	return nil
}

func isValidChannelAffinityHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		ch := name[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') {
			continue
		}
		switch ch {
		case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
			continue
		default:
			return false
		}
	}
	return true
}

func isProtectedChannelAffinityHeader(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "connection", "keep-alive", "proxy-authenticate", "proxy-authorization",
		"te", "trailer", "transfer-encoding", "upgrade", "content-length":
		return true
	default:
		return false
	}
}

type ChannelAffinitySetting struct {
	Enabled               bool                  `json:"enabled"`
	SwitchOnSuccess       bool                  `json:"switch_on_success"`
	KeepOnChannelDisabled bool                  `json:"keep_on_channel_disabled"`
	MaxEntries            int                   `json:"max_entries"`
	DefaultTTLSeconds     int                   `json:"default_ttl_seconds"`
	Rules                 []ChannelAffinityRule `json:"rules"`
}

// Keep Codex CLI passthrough aligned with upstream. Codex uses lower-case
// header names, while HTTP matching here is case-insensitive.
// Request session/thread headers:
// https://github.com/openai/codex/commit/7c7b4861d88960f7e3bd5b7f30f8351be666dd84
// Responses metadata headers/client_metadata:
// https://github.com/openai/codex/commit/14df0e8833aad0d6d78287954b61ffac67af936c
// x-codex-turn-state response/request round trip:
// https://github.com/openai/codex/commit/ebdd8795e924a8149b616e46ca2ed7848c207a4b
var codexCliPassThroughHeaders = []string{
	"Originator",
	"Session_id",
	"Thread_id",
	"Session-Id",
	"Thread-Id",
	"X-Client-Request-Id",
	"User-Agent",
	"X-Codex-Beta-Features",
	"X-Codex-Turn-State",
	"X-Codex-Turn-Metadata",
	"X-Codex-Window-Id",
	"X-Codex-Parent-Thread-Id",
	//"X-Codex-Installation-Id",
	"X-OpenAI-Subagent",
	"X-OpenAI-Memgen-Request",
	//"X-OAI-Attestation",
	"X-ResponsesAPI-Include-Timing-Metrics",
	"X-OpenAI-Internal-Codex-Responses-Lite",
}

var claudeCliPassThroughHeaders = []string{
	"X-Stainless-Arch",
	"X-Stainless-Lang",
	"X-Stainless-Os",
	"X-Stainless-Package-Version",
	"X-Stainless-Retry-Count",
	"X-Stainless-Runtime",
	"X-Stainless-Runtime-Version",
	"X-Stainless-Timeout",
	"User-Agent",
	"X-App",
	"Anthropic-Beta",
	"Anthropic-Dangerous-Direct-Browser-Access",
	"Anthropic-Version",
}

func buildPassHeaderTemplate(headers []string) map[string]interface{} {
	clonedHeaders := make([]string, 0, len(headers))
	clonedHeaders = append(clonedHeaders, headers...)
	return map[string]interface{}{
		"operations": []map[string]interface{}{
			{
				"mode":        "pass_headers",
				"value":       clonedHeaders,
				"keep_origin": true,
			},
		},
	}
}

func buildCodexPassHeaderTemplate() map[string]interface{} {
	requestHeaders := make([]string, 0, len(codexCliPassThroughHeaders))
	requestHeaders = append(requestHeaders, codexCliPassThroughHeaders...)
	return map[string]interface{}{
		"operations": []map[string]interface{}{
			{
				"mode":        "pass_headers",
				"value":       requestHeaders,
				"keep_origin": true,
			},
		},
	}
}

var channelAffinitySetting = ChannelAffinitySetting{
	Enabled:               true,
	SwitchOnSuccess:       true,
	KeepOnChannelDisabled: false,
	MaxEntries:            100_000,
	DefaultTTLSeconds:     3600,
	Rules: []ChannelAffinityRule{
		{
			Name:       "codex cli trace",
			ModelRegex: []string{"^gpt-.*$"},
			PathRegex:  []string{"/v1/responses"},
			KeySources: []ChannelAffinityKeySource{
				{Type: "gjson", Path: "prompt_cache_key"},
				{Type: "request_header", Key: "Session_id"},
				{Type: "request_header", Key: "Session-Id"},
				{Type: "request_header", Key: "Thread_id"},
				{Type: "request_header", Key: "Thread-Id"},
			},
			ValueRegex:            "",
			TTLSeconds:            0,
			ParamOverrideTemplate: buildCodexPassHeaderTemplate(),
			SkipRetryOnFailure:    false,
			IncludeUsingGroup:     true,
			IncludeRuleName:       true,
			UserAgentInclude:      nil,
		},
		{
			Name:       "claude cli trace",
			ModelRegex: []string{"^claude-.*$"},
			PathRegex:  []string{"/v1/messages"},
			KeySources: []ChannelAffinityKeySource{
				{Type: "gjson", Path: "metadata.user_id"},
				{Type: "request_header", Key: "X-Claude-Code-Session-Id"},
				{Type: "request_header", Key: "Claude-Code-Session-Id"},
				{Type: "request_header", Key: "X-Session-Id"},
				{Type: "request_header", Key: "X-Grok-Conv-Id"},
			},
			ValueRegex:            "",
			TTLSeconds:            0,
			ParamOverrideTemplate: buildPassHeaderTemplate(claudeCliPassThroughHeaders),
			SkipRetryOnFailure:    false,
			IncludeUsingGroup:     true,
			IncludeRuleName:       true,
			UserAgentInclude:      nil,
		},
	},
}

func init() {
	config.GlobalConfig.Register("channel_affinity_setting", &channelAffinitySetting)
}

func GetChannelAffinitySetting() *ChannelAffinitySetting {
	return &channelAffinitySetting
}
