package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newRouteTestContext(method string, path string, userAgent string) *gin.Context {
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	request := httptest.NewRequest(method, path, nil)
	if userAgent != "" {
		request.Header.Set("User-Agent", userAgent)
	}
	ctx.Request = request
	return ctx
}

func TestRouteProfileMatchesModelPathAndUserAgent(t *testing.T) {
	profile := &model.RouteProfile{
		ModelRegex:        model.RouteStringList{"gpt-.*"},
		PathRegex:         model.RouteStringList{"/v1/responses$"},
		UserAgentContains: model.RouteStringList{"codex"},
	}
	ctx := newRouteTestContext(http.MethodPost, "/v1/responses", "Codex/0.48")
	assert.True(t, routeProfileMatches(profile, ctx, "gpt-5"))

	assert.False(t, routeProfileMatches(profile, ctx, "claude-3"))
	assert.False(t, routeProfileMatches(profile, newRouteTestContext(http.MethodPost, "/v1/messages", "Codex/0.48"), "gpt-5"))
	assert.False(t, routeProfileMatches(profile, newRouteTestContext(http.MethodPost, "/v1/responses", "curl/8"), "gpt-5"))

	empty := &model.RouteProfile{}
	assert.True(t, routeProfileMatches(empty, ctx, "any-model"), "empty matchers must match every request")
}

func TestBuildResolvedTargetsKeepsActiveLineAndOrder(t *testing.T) {
	profile := &model.RouteProfile{
		Targets: []model.RouteTarget{
			{Id: 1, Name: "one", Enabled: true, Channels: []model.RouteTargetChannel{{ChannelId: 11}}},
			{Id: 2, Name: "two", Enabled: true, Channels: []model.RouteTargetChannel{{ChannelId: 22}}},
			{Id: 3, Name: "disabled", Enabled: false, Channels: []model.RouteTargetChannel{{ChannelId: 33}}},
			{Id: 4, Name: "four", Enabled: true, Channels: []model.RouteTargetChannel{{ChannelId: 44}}},
		},
	}
	binding := &model.RouteBinding{ActiveTargetId: 2, FailoverEnabled: false}
	ordered := buildResolvedTargets(binding, profile)
	require.Len(t, ordered, 1)
	assert.Equal(t, 2, ordered[0].Target.Id)

	binding.FailoverEnabled = true
	ordered = buildResolvedTargets(binding, profile)
	require.Len(t, ordered, 3)
	assert.Equal(t, []int{2, 1, 4}, []int{ordered[0].Target.Id, ordered[1].Target.Id, ordered[2].Target.Id})

	binding.ActiveTargetId = 3
	ordered = buildResolvedTargets(binding, profile)
	require.Len(t, ordered, 3)
	assert.Equal(t, 1, ordered[0].Target.Id, "a disabled active line falls back to the first usable line")
}

func TestRouteShouldRetryErrorClassifiesClientAndServerErrors(t *testing.T) {
	serverErr := types.NewErrorWithStatusCode(errors.New("upstream failed"), types.ErrorCodeBadResponseStatusCode, http.StatusBadGateway)
	assert.True(t, RouteShouldRetryError(newRouteTestContext(http.MethodPost, "/v1/responses", ""), serverErr))

	clientErr := types.NewErrorWithStatusCode(errors.New("bad request"), types.ErrorCodeInvalidRequest, http.StatusBadRequest)
	assert.False(t, RouteShouldRetryError(newRouteTestContext(http.MethodPost, "/v1/responses", ""), clientErr))

	invalidParamErr := types.NewErrorWithStatusCode(errors.New("invalid"), types.ErrorCodeBadRequestBody, http.StatusUnprocessableEntity)
	assert.False(t, RouteShouldRetryError(newRouteTestContext(http.MethodPost, "/v1/responses", ""), invalidParamErr))

	streamCtx := newRouteTestContext(http.MethodPost, "/v1/responses", "")
	streamCtx.Writer.WriteHeader(http.StatusOK)
	_, err := streamCtx.Writer.Write([]byte("data: first chunk\n\n"))
	require.NoError(t, err)
	assert.False(t, RouteShouldRetryError(streamCtx, serverErr), "once a stream has started the request must not switch lines")
}

func TestRouteCircuitOpensHalfOpensAndRecovers(t *testing.T) {
	ResetRouteHealth(0, "")
	t.Cleanup(func() { ResetRouteHealth(0, "") })

	profile := &model.RouteProfile{
		CircuitFailureThreshold: 2,
		CircuitSuccessThreshold: 1,
		CircuitTimeoutSeconds:   1,
	}
	upstreamErr := types.NewErrorWithStatusCode(errors.New("upstream failed"), types.ErrorCodeBadResponseStatusCode, http.StatusBadGateway)

	assert.True(t, CanUseRouteTarget(9, "gpt-5", profile))
	recordRouteTargetFailure(9, "gpt-5", profile, upstreamErr)
	assert.True(t, CanUseRouteTarget(9, "gpt-5", profile), "one failure below the threshold stays closed")
	recordRouteTargetFailure(9, "gpt-5", profile, upstreamErr)
	assert.False(t, CanUseRouteTarget(9, "gpt-5", profile), "the circuit must open at the failure threshold")

	routeHealthMu.Lock()
	routeHealth[routeHealthKey(9, "gpt-5")].OpenUntil = time.Now().Add(-time.Second)
	routeHealthMu.Unlock()

	assert.True(t, CanUseRouteTarget(9, "gpt-5", profile), "the first request after the timeout probes the line")
	assert.False(t, CanUseRouteTarget(9, "gpt-5", profile), "only one half-open probe may run at a time")

	recordRouteTargetSuccess(9, "gpt-5", profile)
	assert.True(t, CanUseRouteTarget(9, "gpt-5", profile), "a successful probe closes the circuit")
}

func TestRouteAffinityIsScopedToActiveLine(t *testing.T) {
	profile := &model.RouteProfile{Id: 1}
	target := &resolvedRouteTarget{
		Target:     &model.RouteTarget{Id: 12},
		ChannelIDs: []int{101, 102},
		ChannelSet: map[int]struct{}{101: {}, 102: {}},
	}
	state := &routeRequestState{
		Config: &resolvedRouteConfig{
			Binding: &model.RouteBinding{Id: 5},
			Profile: profile,
			Targets: []*resolvedRouteTarget{target},
		},
		CurrentTarget: target,
		Model:         "gpt-5",
	}
	ctx := newRouteTestContext(http.MethodPost, "/v1/responses", "")
	ctx.Set(ginKeyRouteRequestState, state)

	bindingID, targetID := RouteAffinityScope(ctx)
	assert.Equal(t, 5, bindingID)
	assert.Equal(t, 12, targetID)
	assert.True(t, IsChannelAllowedByActiveRoute(ctx, 101))
	assert.False(t, IsChannelAllowedByActiveRoute(ctx, 999))
	assert.False(t, SelectRouteAffinityChannel(ctx, 999), "affinity may not escape the active line")
	assert.True(t, SelectRouteAffinityChannel(ctx, 101))
	assert.True(t, state.CacheAffinityHit)
	assert.Equal(t, 101, state.CurrentChannelID)
}

func TestChannelAffinityCacheKeyIncludesBindingAndTarget(t *testing.T) {
	rule := operation_setting.ChannelAffinityRule{
		Name:             "route-affinity-scope-test",
		IncludeModelName: true,
	}
	makeState := func(targetID int) *routeRequestState {
		target := &resolvedRouteTarget{Target: &model.RouteTarget{Id: targetID}, ChannelIDs: []int{101}, ChannelSet: map[int]struct{}{101: {}}}
		return &routeRequestState{
			Config: &resolvedRouteConfig{
				Binding: &model.RouteBinding{Id: 5},
				Profile: &model.RouteProfile{Id: 1},
				Targets: []*resolvedRouteTarget{target},
			},
			CurrentTarget: target,
			Model:         "gpt-5",
		}
	}

	firstCtx := newRouteTestContext(http.MethodPost, "/v1/responses", "")
	firstCtx.Set(ginKeyRouteRequestState, makeState(11))
	first := buildChannelAffinityCacheKeySuffixForContext(firstCtx, rule, "gpt-5", "default", "same-conversation")

	secondCtx := newRouteTestContext(http.MethodPost, "/v1/responses", "")
	secondCtx.Set(ginKeyRouteRequestState, makeState(12))
	second := buildChannelAffinityCacheKeySuffixForContext(secondCtx, rule, "gpt-5", "default", "same-conversation")

	assert.Contains(t, first, ":r=5:rt=11")
	assert.Contains(t, second, ":r=5:rt=12")
	assert.NotEqual(t, first, second, "the same conversation must not reuse affinity after switching lines")
}

func TestRouteCircuitStateUsesRedisAcrossInstances(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	originalEnabled, originalRDB := common.RedisEnabled, common.RDB
	common.RedisEnabled = true
	common.RDB = client
	t.Cleanup(func() {
		common.RedisEnabled = originalEnabled
		common.RDB = originalRDB
		_ = client.Close()
		routeHealthMu.Lock()
		routeHealth = make(map[string]*routeCircuitState)
		routeHealthMu.Unlock()
	})
	ResetRouteHealth(0, "")

	profile := &model.RouteProfile{CircuitFailureThreshold: 1, CircuitTimeoutSeconds: 2}
	upstreamErr := types.NewErrorWithStatusCode(errors.New("upstream failed"), types.ErrorCodeBadResponseStatusCode, http.StatusBadGateway)
	recordRouteTargetFailure(21, "gpt-5", profile, upstreamErr)

	// Simulate another gateway instance with an empty process-local map. The
	// open circuit must still be visible because authoritative state lives in Redis.
	routeHealthMu.Lock()
	routeHealth = make(map[string]*routeCircuitState)
	routeHealthMu.Unlock()
	assert.False(t, CanUseRouteTarget(21, "gpt-5", profile))

	key := routeHealthKey(21, "gpt-5")
	orphaned := &routeCircuitState{
		TargetID:         21,
		Model:            "gpt-5",
		OpenUntil:        time.Now().Add(-time.Second),
		HalfOpen:         true,
		HalfOpenInFlight: true,
	}
	raw, err := common.Marshal(orphaned)
	require.NoError(t, err)
	require.NoError(t, common.RDB.HSet(context.Background(), routeHealthRedisHash, key, string(raw)).Err())
	assert.True(t, CanUseRouteTarget(21, "gpt-5", profile), "an expired orphaned half-open probe must not block the line forever")

	snapshots := ListRouteHealthSnapshots()
	require.Len(t, snapshots, 1)
	assert.Equal(t, "half_open", snapshots[0].State)

	ResetRouteHealth(21, "gpt-5")
	assert.True(t, CanUseRouteTarget(21, "gpt-5", profile))
}

func TestInvalidateRouteCacheBumpsSharedRevision(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	originalEnabled, originalRDB := common.RedisEnabled, common.RDB
	common.RedisEnabled = true
	common.RDB = client
	t.Cleanup(func() {
		common.RedisEnabled = originalEnabled
		common.RDB = originalRDB
		_ = client.Close()
	})

	InvalidateRouteCache()
	first := currentRouteConfigRevision()
	assert.Greater(t, first, int64(0))
	InvalidateRouteCache()
	assert.Greater(t, currentRouteConfigRevision(), first)
}

func TestRouteCanRetryStopsAfterExhaustingTheLastLine(t *testing.T) {
	target := &resolvedRouteTarget{
		Target:     &model.RouteTarget{Id: 31},
		ChannelIDs: []int{101, 102},
		ChannelSet: map[int]struct{}{101: {}, 102: {}},
	}
	fallback := &resolvedRouteTarget{
		Target:     &model.RouteTarget{Id: 32},
		ChannelIDs: []int{201},
		ChannelSet: map[int]struct{}{201: {}},
	}
	state := &routeRequestState{
		Config: &resolvedRouteConfig{
			Binding: &model.RouteBinding{Id: 5, FailoverEnabled: false},
			Profile: &model.RouteProfile{Id: 1},
			Targets: []*resolvedRouteTarget{target},
		},
		CurrentTarget:  target,
		FailedChannels: map[int]struct{}{101: {}},
		Model:          "gpt-5",
	}
	ctx := newRouteTestContext(http.MethodPost, "/v1/responses", "")
	ctx.Set(ginKeyRouteRequestState, state)
	assert.True(t, RouteCanRetry(ctx), "another channel in the current line is still available")

	state.FailedChannels[102] = struct{}{}
	assert.False(t, RouteCanRetry(ctx), "the last line error must surface unchanged when failover is disabled")

	state.Config.Binding.FailoverEnabled = true
	state.Config.Targets = []*resolvedRouteTarget{target, fallback}
	assert.True(t, RouteCanRetry(ctx), "an available fallback line permits another attempt")

	recordRouteTargetFailure(32, "gpt-5", &model.RouteProfile{CircuitFailureThreshold: 1}, types.NewErrorWithStatusCode(errors.New("down"), types.ErrorCodeBadResponseStatusCode, http.StatusBadGateway))
	assert.False(t, RouteCanRetry(ctx), "an open fallback line must not be retried")
	ResetRouteHealth(32, "gpt-5")
}

func TestRouteCircuitThresholdsInheritGlobalDefaults(t *testing.T) {
	routeSettingCacheMu.Lock()
	previousCache := routeSettingCache
	previousExpires := routeSettingCacheExpires
	routeSettingCache = &model.RouteGlobalSetting{
		CircuitFailureThreshold: 9,
		CircuitSuccessThreshold: 2,
		CircuitTimeoutSeconds:   7,
	}
	routeSettingCacheExpires = time.Now().Add(time.Hour)
	routeSettingCacheMu.Unlock()
	t.Cleanup(func() {
		routeSettingCacheMu.Lock()
		routeSettingCache = previousCache
		routeSettingCacheExpires = previousExpires
		routeSettingCacheMu.Unlock()
	})

	failure, success, timeout := routeCircuitConfig(&model.RouteProfile{})
	assert.Equal(t, 9, failure)
	assert.Equal(t, 2, success)
	assert.Equal(t, 7*time.Second, timeout)

	failure, success, timeout = routeCircuitConfig(&model.RouteProfile{
		CircuitFailureThreshold: 3,
		CircuitSuccessThreshold: 1,
		CircuitTimeoutSeconds:   4,
	})
	assert.Equal(t, 3, failure)
	assert.Equal(t, 1, success)
	assert.Equal(t, 4*time.Second, timeout, "profile overrides must win over global defaults")
}

func TestRouteHealthSnapshotReportsHalfOpenAfterCooldown(t *testing.T) {
	ResetRouteHealth(0, "")
	t.Cleanup(func() { ResetRouteHealth(0, "") })

	profile := &model.RouteProfile{CircuitFailureThreshold: 1, CircuitSuccessThreshold: 1, CircuitTimeoutSeconds: 1}
	upstreamErr := types.NewErrorWithStatusCode(errors.New("upstream failed"), types.ErrorCodeBadResponseStatusCode, http.StatusBadGateway)
	recordRouteTargetFailure(77, "gpt-5", profile, upstreamErr)

	routeHealthMu.Lock()
	routeHealth[routeHealthKey(77, "gpt-5")].OpenUntil = time.Now().Add(-time.Second)
	routeHealthMu.Unlock()

	var snapshot *RouteHealthSnapshot
	for _, item := range ListRouteHealthSnapshots() {
		if item.TargetID == 77 && item.Model == "gpt-5" {
			value := item
			snapshot = &value
			break
		}
	}
	require.NotNil(t, snapshot)
	assert.Equal(t, "half_open", snapshot.State)
	assert.Zero(t, snapshot.OpenUntil, "a half-open line is waiting for a probe, not counting down to recovery")
}
