package service

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func buildChannelAffinitySessionTestContext(requestID string) *gin.Context {
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	if requestID != "" {
		ctx.Set(common.RequestIdKey, requestID)
	}
	return ctx
}

func TestBuildChannelAffinitySessionValueAffinityKeyHMACIsTenantScoped(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx := buildChannelAffinitySessionTestContext("req-1")
	common.SetContextKey(ctx, constant.ContextKeyUserId, 11)
	common.SetContextKey(ctx, constant.ContextKeyTokenId, 22)

	rule := operation_setting.ChannelAffinityRule{
		Name:              "harness",
		SessionHeader:     "x-opencode-session",
		IncludeModelName:  true,
		IncludeUsingGroup: true,
	}

	first, source, fallback, ok := buildChannelAffinitySessionValue(ctx, rule, "stable-prefix", "deepseek-test", "default")
	second, _, _, ok2 := buildChannelAffinitySessionValue(ctx, rule, "stable-prefix", "deepseek-test", "default")
	require.True(t, ok)
	require.True(t, ok2)
	require.Equal(t, "affinity_key_hmac", source)
	require.Empty(t, fallback)
	require.Equal(t, first, second)
	require.Contains(t, first, "na:v1:")

	common.SetContextKey(ctx, constant.ContextKeyTokenId, 23)
	differentToken, _, _, ok3 := buildChannelAffinitySessionValue(ctx, rule, "stable-prefix", "deepseek-test", "default")
	require.True(t, ok3)
	require.NotEqual(t, first, differentToken)

	rule.Name = "another-rule"
	differentRule, _, _, ok4 := buildChannelAffinitySessionValue(ctx, rule, "stable-prefix", "deepseek-test", "default")
	require.True(t, ok4)
	require.NotEqual(t, differentToken, differentRule)
}

func TestBuildChannelAffinitySessionValueFallsBackToStableRequestUUID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx := buildChannelAffinitySessionTestContext("req-uuid-stable")
	rule := operation_setting.ChannelAffinityRule{
		Name:          "harness",
		SessionHeader: "x-opencode-session",
	}

	first, source, fallback, ok := buildChannelAffinitySessionValue(ctx, rule, "", "deepseek-test", "default")
	second, _, _, ok2 := buildChannelAffinitySessionValue(ctx, rule, "", "deepseek-test", "default")
	require.True(t, ok)
	require.True(t, ok2)
	require.Equal(t, "request_uuid", source)
	require.Equal(t, "request_uuid", fallback)
	require.Equal(t, "na:v1:req:req-uuid-stable", first)
	require.Equal(t, first, second)

	otherCtx := buildChannelAffinitySessionTestContext("req-uuid-other")
	other, _, _, ok3 := buildChannelAffinitySessionValue(otherCtx, rule, "", "deepseek-test", "default")
	require.True(t, ok3)
	require.NotEqual(t, first, other)
}

func TestBuildChannelAffinitySessionValueClientHeaderOptions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx := buildChannelAffinitySessionTestContext("req-client")
	ctx.Request.Header.Set("x-opencode-session", "client-session")
	rule := operation_setting.ChannelAffinityRule{
		Name:             "harness",
		SessionHeader:    "x-opencode-session",
		SessionValueMode: operation_setting.ChannelAffinitySessionValueModeClientHeaderHMAC,
	}

	hashed, source, _, ok := buildChannelAffinitySessionValue(ctx, rule, "affinity", "deepseek-test", "default")
	require.True(t, ok)
	require.Equal(t, "client_header_hmac", source)
	require.Contains(t, hashed, "na:v1:")
	require.NotEqual(t, "client-session", hashed)

	rule.PreserveClientHeader = true
	preserved, source, _, ok := buildChannelAffinitySessionValue(ctx, rule, "affinity", "deepseek-test", "default")
	require.True(t, ok)
	require.Equal(t, "client_preserved", source)
	require.Equal(t, "client-session", preserved)
}

func TestBuildChannelAffinitySessionValueFixedFallbackRequiresExplicitMode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx := buildChannelAffinitySessionTestContext("req-fixed")
	rule := operation_setting.ChannelAffinityRule{
		Name:                "harness",
		SessionHeader:       "x-opencode-session",
		SessionFallbackMode: operation_setting.ChannelAffinitySessionFallbackModeFixed,
		SessionFixedValue:   "newapi-opencode-fallback",
	}

	value, source, fallback, ok := buildChannelAffinitySessionValue(ctx, rule, "", "deepseek-test", "default")
	require.True(t, ok)
	require.Equal(t, "newapi-opencode-fallback", value)
	require.Equal(t, "fixed_fallback", source)
	require.Equal(t, "fixed", fallback)
}

func TestGetPreferredChannelBindingByAffinityKeepsSessionWhenKeyMissing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setting := operation_setting.GetChannelAffinitySetting()
	originalRules := setting.Rules
	setting.Rules = []operation_setting.ChannelAffinityRule{
		{
			Name:          "harness-no-key",
			ModelRegex:    []string{"^deepseek-.*$"},
			PathRegex:     []string{"/v1/chat/completions"},
			KeySources:    []operation_setting.ChannelAffinityKeySource{{Type: "gjson", Path: "messages.1.content"}},
			SessionHeader: "x-opencode-session",
		},
	}
	t.Cleanup(func() { setting.Rules = originalRules })

	ctx := buildChannelAffinitySessionTestContext("req-no-key")
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Request = req

	binding, found := GetPreferredChannelBindingByAffinity(ctx, "deepseek-test", "default")
	require.False(t, found)
	require.Empty(t, binding.ChannelID)

	session, ok := getChannelAffinitySessionMeta(ctx)
	require.True(t, ok)
	require.Equal(t, "x-opencode-session", session.Header)
	require.Equal(t, "request_uuid", session.Source)
	require.Equal(t, "na:v1:req:req-no-key", session.Value)
}

func TestGetPreferredChannelBindingByAffinityValueRegexMismatchUsesRequestUUID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setting := operation_setting.GetChannelAffinitySetting()
	originalRules := setting.Rules
	setting.Rules = []operation_setting.ChannelAffinityRule{
		{
			Name:          "harness-invalid-value",
			ModelRegex:    []string{"^deepseek-.*$"},
			PathRegex:     []string{"/v1/chat/completions"},
			KeySources:    []operation_setting.ChannelAffinityKeySource{{Type: "request_header", Key: "X-Test-Session"}},
			ValueRegex:    "^valid-",
			SessionHeader: "x-opencode-session",
		},
	}
	t.Cleanup(func() { setting.Rules = originalRules })

	ctx := buildChannelAffinitySessionTestContext("req-regex-mismatch")
	ctx.Request.Header.Set("X-Test-Session", "invalid-session")

	binding, found := GetPreferredChannelBindingByAffinity(ctx, "deepseek-test", "default")
	require.False(t, found)
	require.Empty(t, binding.ChannelID)

	session, ok := getChannelAffinitySessionMeta(ctx)
	require.True(t, ok)
	require.Equal(t, "request_uuid", session.Source)
	require.Equal(t, "na:v1:req:req-regex-mismatch", session.Value)

	base := map[string]interface{}{
		"operations": []map[string]interface{}{
			{
				"mode":        "set_header",
				"path":        "x-opencode-session",
				"value":       "newapi-opencode-fallback",
				"keep_origin": true,
			},
		},
	}
	merged, applied := ApplyChannelAffinityOverrideTemplate(ctx, base)
	require.True(t, applied)

	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{ParamOverride: merged},
	}
	_, err := relaycommon.ApplyParamOverrideWithRelayInfo([]byte(`{"model":"deepseek-test"}`), info)
	require.NoError(t, err)
	require.Equal(t, "na:v1:req:req-regex-mismatch", info.RuntimeHeadersOverride["x-opencode-session"])
}

func TestApplyChannelAffinityOverrideTemplateAppendsSessionHeaderLast(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx := buildChannelAffinitySessionTestContext("req-apply")
	setChannelAffinitySessionContext(ctx, channelAffinitySessionMeta{
		Header:      "x-opencode-session",
		Value:       "na:v1:generated",
		Source:      "affinity_key_hmac",
		RuleName:    "harness",
		Fingerprint: "fp-generated",
	})
	base := map[string]interface{}{
		"operations": []map[string]interface{}{
			{
				"mode":        "set_header",
				"path":        "x-opencode-session",
				"value":       "newapi-opencode-fallback",
				"keep_origin": true,
			},
		},
	}

	merged, applied := ApplyChannelAffinityOverrideTemplate(ctx, base)
	require.True(t, applied)
	opsAny, ok := merged["operations"]
	require.True(t, ok)
	ops, ok := opsAny.([]interface{})
	require.True(t, ok)
	require.Len(t, ops, 2)

	lastOp, ok := ops[1].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, "set_header", lastOp["mode"])
	require.Equal(t, "x-opencode-session", lastOp["path"])
	require.Equal(t, "na:v1:generated", lastOp["value"])
	require.Equal(t, false, lastOp["keep_origin"])

	baseOpsAny := base["operations"]
	baseOps, ok := baseOpsAny.([]map[string]interface{})
	require.True(t, ok)
	require.Len(t, baseOps, 1)
}

func TestApplyChannelAffinityOverrideTemplateSessionHeaderWinsAtRuntime(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx := buildChannelAffinitySessionTestContext("req-runtime")
	setChannelAffinitySessionContext(ctx, channelAffinitySessionMeta{
		Header:      "x-opencode-session",
		Value:       "na:v1:runtime-generated",
		Source:      "affinity_key_hmac",
		RuleName:    "harness",
		Fingerprint: "fp-runtime",
	})
	base := map[string]interface{}{
		"operations": []map[string]interface{}{
			{
				"mode":        "set_header",
				"path":        "x-opencode-session",
				"value":       "newapi-opencode-fallback",
				"keep_origin": true,
			},
		},
	}

	merged, applied := ApplyChannelAffinityOverrideTemplate(ctx, base)
	require.True(t, applied)

	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{ParamOverride: merged},
	}
	_, err := relaycommon.ApplyParamOverrideWithRelayInfo([]byte(`{"model":"deepseek-test"}`), info)
	require.NoError(t, err)
	require.True(t, info.UseRuntimeHeadersOverride)
	require.Equal(t, "na:v1:runtime-generated", info.RuntimeHeadersOverride["x-opencode-session"])
}
