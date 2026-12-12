package operation_setting

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateChannelAffinityRulesJSONDefaultsAndCompatibility(t *testing.T) {
	require.NoError(t, ValidateChannelAffinityRulesJSON(`[]`))
	require.NoError(t, ValidateChannelAffinityRulesJSON(`[{"name":"legacy","model_regex":["^gpt-.*$"],"key_sources":[{"type":"gjson","path":"prompt_cache_key"}]}]`))
}

func TestValidateChannelAffinityRulesJSONSessionHeader(t *testing.T) {
	valid := `[{"name":"harness","model_regex":["^deepseek-.*$"],"key_sources":[{"type":"gjson","path":"messages.1.content"}],"session_header":"x-opencode-session","session_value_mode":"affinity_key_hmac","session_fallback_mode":"request_uuid","session_tenant_scope":true}]`
	require.NoError(t, ValidateChannelAffinityRulesJSON(valid))

	invalidHeader := `[{"name":"bad-header","session_header":"bad header"}]`
	require.Error(t, ValidateChannelAffinityRulesJSON(invalidHeader))

	missingFixed := `[{"name":"missing-fixed","session_header":"x-session","session_value_mode":"fixed"}]`
	require.Error(t, ValidateChannelAffinityRulesJSON(missingFixed))

	newlineFixed := `[{"name":"newline-fixed","session_header":"x-session","session_fallback_mode":"fixed","session_fixed_value":"a\nb"}]`
	require.Error(t, ValidateChannelAffinityRulesJSON(newlineFixed))

	protectedHeader := `[{"name":"protected","session_header":"content-length"}]`
	require.Error(t, ValidateChannelAffinityRulesJSON(protectedHeader))
}

func TestChannelAffinityRuleSessionDefaults(t *testing.T) {
	rule := ChannelAffinityRule{Name: "harness"}
	require.Equal(t, ChannelAffinitySessionValueModeAffinityKeyHMAC, rule.SessionValueModeOrDefault())
	require.Equal(t, ChannelAffinitySessionFallbackModeRequestUUID, rule.SessionFallbackModeOrDefault())
	require.True(t, rule.SessionTenantScopeEnabled())

	disabled := false
	rule.SessionTenantScope = &disabled
	require.False(t, rule.SessionTenantScopeEnabled())
}
