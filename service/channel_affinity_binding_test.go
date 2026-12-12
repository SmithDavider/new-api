package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestBuildChannelAffinityCacheKeyUsesScopedHashedSignal(t *testing.T) {
	rule := operation_setting.ChannelAffinityRule{
		Name:              "codex cli trace",
		IncludeModelName:  true,
		IncludeUsingGroup: true,
	}

	first := buildChannelAffinityScopedCacheKeySuffix(rule, "gpt-5", "default", "prompt-cache-secret", 11, 22)
	second := buildChannelAffinityScopedCacheKeySuffix(rule, "gpt-5", "default", "prompt-cache-secret", 12, 22)

	require.Contains(t, first, "u=11")
	require.Contains(t, first, "t=22")
	require.Contains(t, first, "m=gpt-5")
	require.Contains(t, first, "g=default")
	require.NotContains(t, first, "prompt-cache-secret")
	require.NotEqual(t, first, second)
}

func TestRecordChannelAffinityPersistsChannelAndKeyBinding(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setting := operation_setting.GetChannelAffinitySetting()
	originalEnabled := setting.Enabled
	originalSwitchOnSuccess := setting.SwitchOnSuccess
	setting.Enabled = true
	setting.SwitchOnSuccess = false
	t.Cleanup(func() {
		setting.Enabled = originalEnabled
		setting.SwitchOnSuccess = originalSwitchOnSuccess
	})

	suffix := buildChannelAffinityScopedCacheKeySuffix(operation_setting.ChannelAffinityRule{
		Name:             "binding-test",
		IncludeModelName: true,
	}, "gpt-5", "default", "record-secret", 1, 2)
	cacheKey := channelAffinityCacheNamespace + ":" + suffix
	cache := getChannelAffinityCache()
	t.Cleanup(func() {
		_, _ = cache.DeleteMany([]string{suffix})
	})

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{}`))
	setChannelAffinityContext(ctx, channelAffinityMeta{
		CacheKey:   cacheKey,
		TTLSeconds: 60,
		RuleName:   "binding-test",
		UsingGroup: "default",
		ModelName:  "gpt-5",
	})
	common.SetContextKey(ctx, constant.ContextKeyChannelIsMultiKey, true)
	common.SetContextKey(ctx, constant.ContextKeyChannelMultiKeyIndex, 2)
	common.SetContextKey(ctx, constant.ContextKeyChannelKey, "sk-upstream-key")

	RecordChannelAffinity(ctx, 9527)

	binding, found, err := cache.Get(suffix)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, 9527, binding.ChannelID)
	require.Equal(t, 2, binding.KeyIndex)
	require.Equal(t, affinityFingerprint("sk-upstream-key"), binding.KeyFingerprint)
	require.Equal(t, "default", binding.UsingGroup)
	require.Equal(t, "gpt-5", binding.Model)
	require.Greater(t, binding.BoundAt, int64(0))
}

func TestChannelAffinityBindingContextRoundTrip(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())

	_, found := GetCurrentChannelAffinityBinding(ctx)
	require.False(t, found)

	expected := ChannelAffinityBinding{ChannelID: 7, KeyIndex: 3, KeyFingerprint: "abcdef12"}
	setCurrentChannelAffinityBinding(ctx, expected)
	actual, found := GetCurrentChannelAffinityBinding(ctx)
	require.True(t, found)
	require.Equal(t, expected, actual)
}
