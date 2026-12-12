package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"gorm.io/gorm"
)

const (
	ginKeyRouteRequestState = "route_request_state"
	routeConfigCacheTTL     = 3 * time.Second
	routeHealthCacheTTL     = 30 * time.Minute
	routeConfigRevisionKey  = "new-api:route:config:revision"
	routeHealthRedisHash    = "new-api:route:circuit:v1"
	routeHealthRedisLock    = "new-api:route:circuit:lock"
)

type resolvedRouteTarget struct {
	Target     *model.RouteTarget
	ChannelIDs []int
	ChannelSet map[int]struct{}
	Models     map[string]string
}

type resolvedRouteConfig struct {
	Binding *model.RouteBinding
	Profile *model.RouteProfile
	Targets []*resolvedRouteTarget
}

type routeRequestState struct {
	Config             *resolvedRouteConfig
	CurrentTargetIndex int
	CurrentTarget      *resolvedRouteTarget
	CurrentChannelID   int
	FailedChannels     map[int]struct{}
	TargetRetries      map[int]int
	Attempt            int
	AttemptStartedAt   time.Time
	CacheAffinityHit   bool
	Failover           bool
	Model              string
	Group              string
	Path               string
}

type routeCacheEntry struct {
	Expires  time.Time
	Config   *resolvedRouteConfig
	Revision int64
}

type routeCircuitState struct {
	TargetID         int       `json:"target_id"`
	Model            string    `json:"model"`
	Failures         int       `json:"failures"`
	Successes        int       `json:"successes"`
	OpenUntil        time.Time `json:"open_until"`
	HalfOpen         bool      `json:"half_open"`
	HalfOpenInFlight bool      `json:"half_open_in_flight"`
	LastError        string    `json:"last_error"`
	LastUpdated      time.Time `json:"last_updated"`
}

type RouteHealthSnapshot struct {
	TargetID  int    `json:"target_id"`
	Model     string `json:"model"`
	State     string `json:"state"`
	Failures  int    `json:"failures"`
	Successes int    `json:"successes"`
	OpenUntil int64  `json:"open_until"`
	LastError string `json:"last_error"`
}

var (
	routeConfigCacheMu  sync.RWMutex
	routeConfigCache    = make(map[string]routeCacheEntry)
	routeConfigRevision int64

	routeHealthMu sync.Mutex
	routeHealth   = make(map[string]*routeCircuitState)

	routeSettingCacheMu      sync.RWMutex
	routeSettingCache        *model.RouteGlobalSetting
	routeSettingCacheExpires time.Time
)

func InvalidateRouteCache() {
	atomic.AddInt64(&routeConfigRevision, 1)
	if common.RedisEnabled && common.RDB != nil {
		if err := common.RDB.Incr(context.Background(), routeConfigRevisionKey).Err(); err != nil {
			common.SysError("failed to bump route config revision in redis: " + err.Error())
		}
	}
	routeConfigCacheMu.Lock()
	routeConfigCache = make(map[string]routeCacheEntry)
	routeConfigCacheMu.Unlock()

	routeSettingCacheMu.Lock()
	routeSettingCache = nil
	routeSettingCacheMu.Unlock()
}

func currentRouteConfigRevision() int64 {
	if common.RedisEnabled && common.RDB != nil {
		revision, err := common.RDB.Get(context.Background(), routeConfigRevisionKey).Int64()
		if err == nil {
			return revision
		}
		if !errors.Is(err, redis.Nil) {
			common.SysError("failed to read route config revision from redis: " + err.Error())
		}
	}
	return atomic.LoadInt64(&routeConfigRevision)
}

func routeConfigKey(c *gin.Context, modelName string, group string) string {
	path := ""
	ua := ""
	if c != nil && c.Request != nil {
		path = c.Request.URL.Path
		ua = c.Request.UserAgent()
	}
	return fmt.Sprintf("%d|%d|%s|%s|%s|%s",
		common.GetContextKeyInt(c, constant.ContextKeyTokenId),
		common.GetContextKeyInt(c, constant.ContextKeyUserId),
		group,
		modelName,
		path,
		ua,
	)
}

func routeRegexMatches(patterns model.RouteStringList, value string) bool {
	if len(patterns) == 0 {
		return true
	}
	for _, pattern := range patterns {
		pattern = strings.TrimSpace(pattern)
		if pattern == "" {
			continue
		}
		matched, err := regexp.MatchString(pattern, value)
		if err == nil && matched {
			return true
		}
	}
	return false
}

func routeContainsFold(values model.RouteStringList, target string) bool {
	if len(values) == 0 {
		return true
	}
	lowerTarget := strings.ToLower(target)
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && strings.Contains(lowerTarget, strings.ToLower(value)) {
			return true
		}
	}
	return false
}

func routeProfileMatches(profile *model.RouteProfile, c *gin.Context, modelName string) bool {
	if profile == nil {
		return false
	}
	path := ""
	ua := ""
	if c != nil && c.Request != nil {
		path = c.Request.URL.Path
		ua = c.Request.UserAgent()
	}
	if !routeRegexMatches(profile.ModelRegex, modelName) {
		return false
	}
	if !routeRegexMatches(profile.PathRegex, path) {
		return false
	}
	return routeContainsFold(profile.UserAgentContains, ua)
}

func buildResolvedTargets(binding *model.RouteBinding, profile *model.RouteProfile) []*resolvedRouteTarget {
	if profile == nil || len(profile.Targets) == 0 {
		return nil
	}
	targets := make([]*resolvedRouteTarget, 0, len(profile.Targets))
	for i := range profile.Targets {
		target := &profile.Targets[i]
		if !target.Enabled || len(target.Channels) == 0 {
			continue
		}
		channelIDs := make([]int, 0, len(target.Channels))
		channelSet := make(map[int]struct{}, len(target.Channels))
		for _, channel := range target.Channels {
			if channel.ChannelId <= 0 {
				continue
			}
			if _, exists := channelSet[channel.ChannelId]; exists {
				continue
			}
			channelSet[channel.ChannelId] = struct{}{}
			channelIDs = append(channelIDs, channel.ChannelId)
		}
		if len(channelIDs) == 0 {
			continue
		}
		models := make(map[string]string, len(target.ModelMapping))
		for source, destination := range target.ModelMapping {
			if strings.TrimSpace(source) != "" && strings.TrimSpace(destination) != "" {
				models[source] = destination
			}
		}
		targets = append(targets, &resolvedRouteTarget{
			Target:     target,
			ChannelIDs: channelIDs,
			ChannelSet: channelSet,
			Models:     models,
		})
	}
	if len(targets) == 0 {
		return nil
	}

	activeIndex := -1
	for i, target := range targets {
		if target.Target.Id == binding.ActiveTargetId {
			activeIndex = i
			break
		}
	}
	if activeIndex < 0 {
		activeIndex = 0
	}
	ordered := make([]*resolvedRouteTarget, 0, len(targets))
	ordered = append(ordered, targets[activeIndex])
	if binding.FailoverEnabled {
		for i, target := range targets {
			if i == activeIndex {
				continue
			}
			ordered = append(ordered, target)
		}
	}
	return ordered
}

func loadResolvedRouteConfig(c *gin.Context, modelName string, group string) (*resolvedRouteConfig, error) {
	setting, err := model.GetRouteGlobalSetting()
	if err != nil {
		return nil, err
	}
	if !setting.Enabled {
		return nil, nil
	}
	bindings, err := model.GetApplicableRouteBindings(
		common.GetContextKeyInt(c, constant.ContextKeyTokenId),
		common.GetContextKeyInt(c, constant.ContextKeyUserId),
		group,
	)
	if err != nil {
		return nil, err
	}
	for _, binding := range bindings {
		profile, profileErr := model.GetRouteProfileById(binding.ProfileId)
		if profileErr != nil {
			if errors.Is(profileErr, gorm.ErrRecordNotFound) {
				continue
			}
			return nil, profileErr
		}
		if !profile.Enabled || !routeProfileMatches(profile, c, modelName) {
			continue
		}
		targets := buildResolvedTargets(binding, profile)
		if len(targets) == 0 {
			continue
		}
		return &resolvedRouteConfig{Binding: binding, Profile: profile, Targets: targets}, nil
	}
	return nil, nil
}

func getResolvedRouteConfig(c *gin.Context, modelName string, group string) (*resolvedRouteConfig, error) {
	key := routeConfigKey(c, modelName, group)
	now := time.Now()
	revision := currentRouteConfigRevision()
	routeConfigCacheMu.RLock()
	entry, ok := routeConfigCache[key]
	routeConfigCacheMu.RUnlock()
	if ok && entry.Revision == revision && now.Before(entry.Expires) {
		return entry.Config, nil
	}
	config, err := loadResolvedRouteConfig(c, modelName, group)
	if err != nil {
		return nil, err
	}
	routeConfigCacheMu.Lock()
	routeConfigCache[key] = routeCacheEntry{Expires: now.Add(routeConfigCacheTTL), Config: config, Revision: revision}
	routeConfigCacheMu.Unlock()
	return config, nil
}

func InitializeRouteContext(c *gin.Context, modelName string, group string) error {
	if c == nil {
		return nil
	}
	if _, exists := c.Get(ginKeyRouteRequestState); exists {
		return nil
	}
	config, err := getResolvedRouteConfig(c, modelName, group)
	if err != nil {
		return err
	}
	if config == nil || len(config.Targets) == 0 {
		return nil
	}
	state := &routeRequestState{
		Config:         config,
		FailedChannels: make(map[int]struct{}),
		TargetRetries:  make(map[int]int),
		Model:          modelName,
		Group:          group,
	}
	if c.Request != nil && c.Request.URL != nil {
		state.Path = c.Request.URL.Path
	}
	for i, target := range config.Targets {
		if routeTargetAvailableNoProbe(target.Target.Id, modelName, config.Profile) {
			state.CurrentTargetIndex = i
			state.CurrentTarget = target
			break
		}
	}
	if state.CurrentTarget == nil {
		state.CurrentTargetIndex = 0
		state.CurrentTarget = config.Targets[0]
	}
	c.Set(ginKeyRouteRequestState, state)
	return nil
}

func HasActiveRoute(c *gin.Context) bool {
	if c == nil {
		return false
	}
	value, exists := c.Get(ginKeyRouteRequestState)
	if !exists {
		return false
	}
	_, ok := value.(*routeRequestState)
	return ok
}

func getRouteState(c *gin.Context) (*routeRequestState, bool) {
	if c == nil {
		return nil, false
	}
	value, exists := c.Get(ginKeyRouteRequestState)
	if !exists {
		return nil, false
	}
	state, ok := value.(*routeRequestState)
	return state, ok && state != nil
}

func (target *resolvedRouteTarget) resolveModel(modelName string) (string, bool) {
	if target == nil {
		return "", false
	}
	if mapped, ok := target.Models[modelName]; ok && mapped != "" {
		return mapped, true
	}
	return modelName, true
}

func routeSelectionParam(c *gin.Context, state *routeRequestState, target *resolvedRouteTarget, group string, modelName string) *RetryParam {
	allowed := make(map[int]struct{}, len(target.ChannelIDs))
	for _, channelID := range target.ChannelIDs {
		if _, failed := state.FailedChannels[channelID]; failed {
			continue
		}
		allowed[channelID] = struct{}{}
	}
	retry := 0
	return &RetryParam{
		Ctx:                c,
		TokenGroup:         group,
		ModelName:          modelName,
		RequestPath:        state.Path,
		Retry:              &retry,
		AllowedChannelIDs:  allowed,
		ExcludedChannelIDs: state.FailedChannels,
	}
}

func (state *routeRequestState) moveToNextTarget(c *gin.Context) bool {
	if state == nil || state.Config == nil {
		return false
	}
	if state.CurrentTargetIndex+1 >= len(state.Config.Targets) {
		return false
	}
	state.CurrentTargetIndex++
	state.CurrentTarget = state.Config.Targets[state.CurrentTargetIndex]
	state.CurrentChannelID = 0
	state.Failover = true
	clearRouteAffinityOnSwitch(c)
	return true
}

func clearRouteAffinityOnSwitch(c *gin.Context) {
	ClearCurrentChannelAffinityCache(c)
	// Keep the rule metadata so request override templates still apply, but do
	// not write the fallback channel back under the old line's cache key. The
	// next request establishes affinity for the new line.
	if c != nil {
		c.Set(ginKeyChannelAffinityCacheKey, "")
	}
}

// CacheGetRouteChannel returns the next channel constrained by the active
// line. The returned bool reports whether a route is active for this request.
func CacheGetRouteChannel(c *gin.Context, modelName string, group string) (*model.Channel, string, bool, error) {
	state, ok := getRouteState(c)
	if !ok {
		return nil, group, false, nil
	}
	if state.CurrentTargetIndex >= len(state.Config.Targets) {
		return nil, group, true, nil
	}
	for state.CurrentTargetIndex < len(state.Config.Targets) {
		target := state.Config.Targets[state.CurrentTargetIndex]
		state.CurrentTarget = target
		if !CanUseRouteTarget(target.Target.Id, modelName, state.Config.Profile) {
			if !state.moveToNextTarget(c) {
				return nil, group, true, nil
			}
			continue
		}
		mappedModel, mapped := target.resolveModel(modelName)
		if !mapped {
			if !state.moveToNextTarget(c) {
				return nil, group, true, nil
			}
			continue
		}
		startRetry := state.TargetRetries[target.Target.Id]
		for retry := startRetry; retry <= len(target.ChannelIDs)+1; retry++ {
			param := routeSelectionParam(c, state, target, group, mappedModel)
			if len(param.AllowedChannelIDs) == 0 {
				break
			}
			param.SetRetry(retry)
			channel, selectedGroup, err := CacheGetRandomSatisfiedChannel(param)
			if err != nil {
				return nil, selectedGroup, true, err
			}
			if channel == nil {
				continue
			}
			state.TargetRetries[target.Target.Id] = retry
			state.CurrentChannelID = channel.Id
			state.Attempt++
			state.AttemptStartedAt = time.Now()
			return channel, selectedGroup, true, nil
		}
		if !state.moveToNextTarget(c) {
			return nil, group, true, nil
		}
	}
	return nil, group, true, nil
}

func RouteRetryBudget(c *gin.Context) int {
	state, ok := getRouteState(c)
	if !ok {
		return 0
	}
	total := 0
	targets := state.Config.Targets
	if !state.Config.Binding.FailoverEnabled && len(targets) > 1 {
		targets = targets[:1]
	}
	for _, target := range targets {
		total += len(target.ChannelIDs) + 1
	}
	if total > 64 {
		return 64
	}
	return total
}

func CurrentRouteTarget(c *gin.Context) *resolvedRouteTarget {
	state, ok := getRouteState(c)
	if !ok {
		return nil
	}
	return state.CurrentTarget
}

// RouteModelForRequest returns the upstream model after applying the active
// line's model mapping. Affinity validation must use this value, otherwise a
// channel that only serves the mapped model could be rejected or an
// unsupported channel could be selected.
func RouteModelForRequest(c *gin.Context, modelName string) string {
	target := CurrentRouteTarget(c)
	if target == nil {
		return modelName
	}
	mapped, ok := target.resolveModel(modelName)
	if !ok || strings.TrimSpace(mapped) == "" {
		return modelName
	}
	return mapped
}

func MarkRouteAffinityHit(c *gin.Context) {
	if state, ok := getRouteState(c); ok {
		state.CacheAffinityHit = true
	}
}

// SelectRouteAffinityChannel validates a prompt-cache preferred channel against
// the active line and records it as the current attempt. It returns false when
// the binding belongs to a different line or the line is currently open.
func SelectRouteAffinityChannel(c *gin.Context, channelID int) bool {
	state, ok := getRouteState(c)
	if !ok || state.Config == nil || state.CurrentTarget == nil || channelID <= 0 {
		return false
	}
	if _, allowed := state.CurrentTarget.ChannelSet[channelID]; !allowed {
		return false
	}
	if !CanUseRouteTarget(state.CurrentTarget.Target.Id, state.Model, state.Config.Profile) {
		return false
	}
	state.CurrentChannelID = channelID
	state.Attempt++
	state.AttemptStartedAt = time.Now()
	state.CacheAffinityHit = true
	return true
}

func IsChannelAllowedByActiveRoute(c *gin.Context, channelID int) bool {
	state, ok := getRouteState(c)
	if !ok {
		return true
	}
	if state.CurrentTarget == nil {
		return false
	}
	_, allowed := state.CurrentTarget.ChannelSet[channelID]
	return allowed
}

// RouteAffinityScope returns the binding and selected line identifiers used to
// scope prompt-cache affinity. A line switch must not reuse the old line's
// channel/key binding.
func RouteAffinityScope(c *gin.Context) (int, int) {
	state, ok := getRouteState(c)
	if !ok || state.Config == nil || state.Config.Binding == nil || state.CurrentTarget == nil {
		return 0, 0
	}
	return state.Config.Binding.Id, state.CurrentTarget.Target.Id
}

func ApplyRouteTargetModelMapping(c *gin.Context) {
	target := CurrentRouteTarget(c)
	if target == nil || len(target.Models) == 0 {
		return
	}
	merged := make(map[string]string)
	existing := c.GetString(string(constant.ContextKeyChannelModelMapping))
	if strings.TrimSpace(existing) != "" && existing != "{}" {
		_ = common.UnmarshalJsonStr(existing, &merged)
	}
	for source, destination := range target.Models {
		merged[source] = destination
	}
	encoded, err := common.Marshal(merged)
	if err == nil {
		common.SetContextKey(c, constant.ContextKeyChannelModelMapping, string(encoded))
	}
}

func RecordRouteFailure(c *gin.Context, err *types.NewAPIError) {
	state, ok := getRouteState(c)
	if !ok {
		return
	}
	retryable := RouteShouldRetryError(c, err)
	if retryable && state.CurrentChannelID > 0 {
		state.FailedChannels[state.CurrentChannelID] = struct{}{}
	}
	if retryable && state.CurrentTarget != nil && routeShouldTripCircuit(err) {
		recordRouteTargetFailure(state.CurrentTarget.Target.Id, state.Model, state.Config.Profile, err)
	} else if !retryable && state.CurrentTarget != nil {
		// A client/parameter error means the line answered successfully at the
		// transport level. Release a half-open probe so future requests are not
		// blocked by a probe slot that will never receive a success callback.
		releaseRouteTargetProbe(state.CurrentTarget.Target.Id, state.Model)
	}
	outcome := "error"
	if retryable && state.Config.Binding.FailoverEnabled && state.CurrentTargetIndex+1 < len(state.Config.Targets) {
		outcome = "failover"
	}
	recordRouteEvent(c, state, outcome, err)
}

func RecordRouteSuccess(c *gin.Context) {
	state, ok := getRouteState(c)
	if !ok {
		return
	}
	if state.CurrentTarget != nil {
		recordRouteTargetSuccess(state.CurrentTarget.Target.Id, state.Model, state.Config.Profile)
	}
	recordRouteEvent(c, state, "success", nil)
}

func recordRouteEvent(c *gin.Context, state *routeRequestState, outcome string, requestErr *types.NewAPIError) {
	if state == nil || state.Config == nil || state.CurrentTarget == nil {
		return
	}
	event := &model.RouteEvent{
		RequestId:     common.GetContextKeyString(c, common.RequestIdKey),
		UserId:        common.GetContextKeyInt(c, constant.ContextKeyUserId),
		TokenId:       common.GetContextKeyInt(c, constant.ContextKeyTokenId),
		BindingId:     state.Config.Binding.Id,
		ProfileId:     state.Config.Profile.Id,
		TargetId:      state.CurrentTarget.Target.Id,
		TargetName:    state.CurrentTarget.Target.Name,
		ChannelId:     state.CurrentChannelID,
		Model:         state.Model,
		Path:          state.Path,
		Attempt:       state.Attempt,
		Outcome:       outcome,
		Failover:      state.Failover,
		StreamStarted: common.GetContextKeyBool(c, constant.ContextKeyIsStream) && c.Writer != nil && c.Writer.Written(),
		CacheAffinity: state.CacheAffinityHit,
		CreatedTime:   common.GetTimestamp(),
	}
	if !state.AttemptStartedAt.IsZero() {
		event.LatencyMs = time.Since(state.AttemptStartedAt).Milliseconds()
	}
	if requestErr != nil {
		event.StatusCode = requestErr.StatusCode
		event.ErrorClass = routeErrorClass(requestErr)
	}
	if err := model.CreateRouteEvent(event); err != nil {
		common.SysError("failed to record route event: " + err.Error())
	}
}

// RouteShouldRetryError reports whether an upstream error is eligible for a
// retry inside the active route. Client/parameter errors must never trigger a
// route switch or consume another upstream channel.
func RouteShouldRetryError(c *gin.Context, err *types.NewAPIError) bool {
	if err == nil {
		return false
	}
	if c != nil && c.Writer != nil && c.Writer.Written() {
		return false
	}
	if types.IsSkipRetryError(err) {
		return false
	}
	switch err.GetErrorCode() {
	case types.ErrorCodeInvalidRequest,
		types.ErrorCodeSensitiveWordsDetected,
		types.ErrorCodeBadRequestBody,
		types.ErrorCodeConvertRequestFailed,
		types.ErrorCodeChannelModelMappedError,
		types.ErrorCodePromptBlocked:
		return false
	}
	switch err.StatusCode {
	case 400, 404, 405, 406, 409, 413, 415, 422:
		return false
	}
	if err.StatusCode >= 400 && err.StatusCode < 500 {
		return true
	}
	if err.StatusCode >= 500 {
		return true
	}
	return routeShouldTripCircuit(err)
}

// RouteCanSwitchTarget reports whether the request may move from the current
// logical line to a later fallback line.
func RouteCanSwitchTarget(c *gin.Context) bool {
	state, ok := getRouteState(c)
	if !ok || state.Config == nil || state.Config.Binding == nil {
		return false
	}
	if !state.Config.Binding.FailoverEnabled {
		return false
	}
	return state.CurrentTargetIndex+1 < len(state.Config.Targets)
}

func RouteFailoverEnabled(c *gin.Context) bool {
	state, ok := getRouteState(c)
	return ok && state.Config != nil && state.Config.Binding != nil && state.Config.Binding.FailoverEnabled
}

// RouteCanRetry reports whether another upstream attempt can still happen
// inside the active route. It prevents replacing the real upstream error with
// a misleading "no channel available" error after the last channel failed.
func RouteCanRetry(c *gin.Context) bool {
	state, ok := getRouteState(c)
	if !ok || state.Config == nil || state.CurrentTarget == nil {
		return false
	}
	for _, channelID := range state.CurrentTarget.ChannelIDs {
		if _, failed := state.FailedChannels[channelID]; !failed {
			return true
		}
	}
	if state.Config.Binding == nil || !state.Config.Binding.FailoverEnabled {
		return false
	}
	for index := state.CurrentTargetIndex + 1; index < len(state.Config.Targets); index++ {
		target := state.Config.Targets[index]
		if routeTargetAvailableNoProbe(target.Target.Id, state.Model, state.Config.Profile) {
			return true
		}
	}
	return false
}

func routeShouldTripCircuit(err *types.NewAPIError) bool {
	if err == nil {
		return false
	}
	switch err.StatusCode {
	case 401, 403, 408, 429:
		return true
	}
	if err.StatusCode >= 500 {
		return true
	}
	if types.IsChannelError(err) {
		return true
	}
	switch err.GetErrorCode() {
	case types.ErrorCodeDoRequestFailed,
		types.ErrorCodeReadResponseBodyFailed,
		types.ErrorCodeBadResponseStatusCode,
		types.ErrorCodeEmptyResponse,
		types.ErrorCodeAwsInvokeError:
		return true
	}
	return false
}

func routeErrorClass(err *types.NewAPIError) string {
	if err == nil {
		return ""
	}
	if code := strings.TrimSpace(string(err.GetErrorCode())); code != "" {
		return code
	}
	if err.StatusCode > 0 {
		return fmt.Sprintf("http_%d", err.StatusCode)
	}
	return "unknown"
}

func routeHealthKey(targetID int, modelName string) string {
	return fmt.Sprintf("%d|%s", targetID, modelName)
}

func getRouteGlobalSettingForCircuit() model.RouteGlobalSetting {
	now := time.Now()
	routeSettingCacheMu.RLock()
	cached := routeSettingCache
	expires := routeSettingCacheExpires
	routeSettingCacheMu.RUnlock()
	if cached != nil && now.Before(expires) {
		return *cached
	}

	setting := model.DefaultRouteGlobalSetting()
	if model.DB != nil {
		if loaded, err := model.GetRouteGlobalSetting(); err == nil && loaded != nil {
			setting = *loaded
		}
	}
	routeSettingCacheMu.Lock()
	routeSettingCache = &setting
	routeSettingCacheExpires = now.Add(3 * time.Second)
	routeSettingCacheMu.Unlock()
	return setting
}

// routeCircuitConfig resolves circuit thresholds from the profile first and
// falls back to the global routing defaults. A zero profile threshold means
// "inherit", so changing the global policy affects profiles that did not
// override it.
func routeCircuitConfig(profile *model.RouteProfile) (int, int, time.Duration) {
	setting := getRouteGlobalSettingForCircuit()
	failureThreshold := setting.CircuitFailureThreshold
	successThreshold := setting.CircuitSuccessThreshold
	timeoutSeconds := setting.CircuitTimeoutSeconds
	if profile != nil {
		if profile.CircuitFailureThreshold > 0 {
			failureThreshold = profile.CircuitFailureThreshold
		}
		if profile.CircuitSuccessThreshold > 0 {
			successThreshold = profile.CircuitSuccessThreshold
		}
		if profile.CircuitTimeoutSeconds > 0 {
			timeoutSeconds = profile.CircuitTimeoutSeconds
		}
	}
	if failureThreshold <= 0 {
		failureThreshold = 5
	}
	if successThreshold <= 0 {
		successThreshold = 1
	}
	if timeoutSeconds <= 0 {
		timeoutSeconds = 60
	}
	return failureThreshold, successThreshold, time.Duration(timeoutSeconds) * time.Second
}

func routeTargetAvailableNoProbe(targetID int, modelName string, profile *model.RouteProfile) bool {
	release, useRedis := lockRouteCircuitStore()
	defer release()
	state := loadRouteCircuitState(routeHealthKey(targetID, modelName), useRedis)
	if state == nil || state.OpenUntil.IsZero() {
		return true
	}
	return !time.Now().Before(state.OpenUntil)
}

func CanUseRouteTarget(targetID int, modelName string, profile *model.RouteProfile) bool {
	if targetID <= 0 {
		return false
	}
	_, _, timeout := routeCircuitConfig(profile)
	release, useRedis := lockRouteCircuitStore()
	defer release()
	key := routeHealthKey(targetID, modelName)
	state := loadRouteCircuitState(key, useRedis)
	if state == nil {
		return true
	}
	now := time.Now()
	if !state.OpenUntil.IsZero() && now.Before(state.OpenUntil) {
		return false
	}
	if !state.OpenUntil.IsZero() {
		if !state.HalfOpen {
			state.HalfOpen = true
			state.HalfOpenInFlight = false
			state.OpenUntil = now.Add(timeout)
		} else if state.HalfOpenInFlight {
			// The probe window elapsed. Treat the previous probe as orphaned
			// (for example, the instance that reserved it crashed) and allow a
			// new probe instead of blocking the line forever.
			state.HalfOpenInFlight = false
		}
		if state.HalfOpenInFlight {
			return false
		}
		state.HalfOpenInFlight = true
		state.OpenUntil = now.Add(timeout)
		saveRouteCircuitState(key, state, useRedis)
		return true
	}
	return true
}

func recordRouteTargetFailure(targetID int, modelName string, profile *model.RouteProfile, requestErr *types.NewAPIError) {
	failureThreshold, _, timeout := routeCircuitConfig(profile)
	release, useRedis := lockRouteCircuitStore()
	defer release()
	key := routeHealthKey(targetID, modelName)
	state := loadRouteCircuitState(key, useRedis)
	if state == nil {
		state = &routeCircuitState{TargetID: targetID, Model: modelName}
	}
	state.Failures++
	state.Successes = 0
	state.LastError = requestErr.ErrorWithStatusCode()
	state.LastUpdated = time.Now()
	if state.HalfOpen || state.Failures >= failureThreshold {
		state.OpenUntil = time.Now().Add(timeout)
		state.HalfOpen = false
		state.HalfOpenInFlight = false
	}
	saveRouteCircuitState(key, state, useRedis)
}

func releaseRouteTargetProbe(targetID int, modelName string) {
	release, useRedis := lockRouteCircuitStore()
	defer release()
	key := routeHealthKey(targetID, modelName)
	state := loadRouteCircuitState(key, useRedis)
	if state == nil {
		return
	}
	state.HalfOpenInFlight = false
	if !state.HalfOpen {
		saveRouteCircuitState(key, state, useRedis)
		return
	}
	state.Failures = 0
	state.Successes = 0
	state.OpenUntil = time.Time{}
	state.HalfOpen = false
	state.LastError = ""
	saveRouteCircuitState(key, state, useRedis)
}

func recordRouteTargetSuccess(targetID int, modelName string, profile *model.RouteProfile) {
	_, successThreshold, _ := routeCircuitConfig(profile)
	release, useRedis := lockRouteCircuitStore()
	defer release()
	key := routeHealthKey(targetID, modelName)
	state := loadRouteCircuitState(key, useRedis)
	if state == nil {
		return
	}
	state.Successes++
	state.HalfOpenInFlight = false
	state.LastUpdated = time.Now()
	if state.HalfOpen || state.Successes >= successThreshold {
		state.Failures = 0
		state.Successes = 0
		state.OpenUntil = time.Time{}
		state.HalfOpen = false
		state.LastError = ""
	}
	saveRouteCircuitState(key, state, useRedis)
}

func ListRouteHealthSnapshots() []RouteHealthSnapshot {
	release, useRedis := lockRouteCircuitStore()
	defer release()
	now := time.Now()
	states := loadAllRouteCircuitStates(useRedis)
	result := make([]RouteHealthSnapshot, 0, len(states))
	for _, state := range states {
		status := "closed"
		if state.HalfOpen {
			status = "half_open"
		} else if !state.OpenUntil.IsZero() {
			if now.Before(state.OpenUntil) {
				status = "open"
			} else {
				// The cooldown elapsed; the next request may probe the line.
				status = "half_open"
			}
		}
		openUntil := int64(0)
		if status == "open" {
			openUntil = state.OpenUntil.Unix()
		}
		result = append(result, RouteHealthSnapshot{
			TargetID:  state.TargetID,
			Model:     state.Model,
			State:     status,
			Failures:  state.Failures,
			Successes: state.Successes,
			OpenUntil: openUntil,
			LastError: state.LastError,
		})
	}
	return result
}

func ResetRouteHealth(targetID int, modelName string) {
	release, useRedis := lockRouteCircuitStore()
	defer release()
	if targetID == 0 {
		routeHealth = make(map[string]*routeCircuitState)
		if useRedis {
			if err := common.RDB.Del(context.Background(), routeHealthRedisHash).Err(); err != nil {
				common.SysError("failed to reset route circuit state in redis: " + err.Error())
			}
		}
		return
	}
	key := routeHealthKey(targetID, strings.TrimSpace(modelName))
	delete(routeHealth, key)
	if useRedis {
		if err := common.RDB.HDel(context.Background(), routeHealthRedisHash, key).Err(); err != nil {
			common.SysError("failed to reset route circuit state in redis: " + err.Error())
		}
	}
}

func lockRouteCircuitStore() (func(), bool) {
	if common.RedisEnabled && common.RDB != nil {
		ctx := context.Background()
		token := common.GetRandomString(24)
		for attempt := 0; attempt < 50; attempt++ {
			ok, err := common.RDB.SetNX(ctx, routeHealthRedisLock, token, 2*time.Second).Result()
			if err == nil && ok {
				return func() {
					script := `if redis.call("get", KEYS[1]) == ARGV[1] then return redis.call("del", KEYS[1]) else return 0 end`
					if err := common.RDB.Eval(ctx, script, []string{routeHealthRedisLock}, token).Err(); err != nil {
						common.SysError("failed to release route circuit lock: " + err.Error())
					}
				}, true
			}
			if err != nil {
				common.SysError("failed to acquire route circuit lock: " + err.Error())
				break
			}
			time.Sleep(4 * time.Millisecond)
		}
	}
	routeHealthMu.Lock()
	return routeHealthMu.Unlock, false
}

func loadRouteCircuitState(key string, useRedis bool) *routeCircuitState {
	if useRedis {
		raw, err := common.RDB.HGet(context.Background(), routeHealthRedisHash, key).Bytes()
		if err == nil {
			state := &routeCircuitState{}
			if unmarshalErr := common.Unmarshal(raw, state); unmarshalErr == nil {
				return state
			} else {
				common.SysError("failed to decode route circuit state: " + unmarshalErr.Error())
				return nil
			}
		}
		if !errors.Is(err, redis.Nil) {
			common.SysError("failed to read route circuit state from redis: " + err.Error())
		}
		return nil
	}
	return routeHealth[key]
}

func saveRouteCircuitState(key string, state *routeCircuitState, useRedis bool) {
	if state == nil {
		return
	}
	if useRedis {
		raw, err := common.Marshal(state)
		if err != nil {
			common.SysError("failed to encode route circuit state: " + err.Error())
			return
		}
		if err := common.RDB.HSet(context.Background(), routeHealthRedisHash, key, string(raw)).Err(); err != nil {
			common.SysError("failed to save route circuit state to redis: " + err.Error())
		}
		return
	}
	routeHealth[key] = state
}

func loadAllRouteCircuitStates(useRedis bool) map[string]*routeCircuitState {
	if !useRedis {
		return routeHealth
	}
	raw, err := common.RDB.HGetAll(context.Background(), routeHealthRedisHash).Result()
	if err != nil {
		common.SysError("failed to list route circuit state from redis: " + err.Error())
		return routeHealth
	}
	result := make(map[string]*routeCircuitState, len(raw))
	for key, value := range raw {
		state := &routeCircuitState{}
		if unmarshalErr := common.Unmarshal([]byte(value), state); unmarshalErr != nil {
			common.SysError("failed to decode route circuit state: " + unmarshalErr.Error())
			continue
		}
		result[key] = state
	}
	return result
}
