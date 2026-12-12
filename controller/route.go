package controller

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
)

type routeTargetOption struct {
	Id              int      `json:"id"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	Healthy         bool     `json:"healthy"`
	HealthState     string   `json:"health_state"`
	CircuitOpenTill int64    `json:"circuit_open_until"`
	SupportedModels []string `json:"supported_models"`
	Current         bool     `json:"current"`
}

type routeBindingOverview struct {
	Id               int                 `json:"id"`
	ScopeType        string              `json:"scope_type"`
	ScopeId          string              `json:"scope_id"`
	ProfileId        int                 `json:"profile_id"`
	ProfileName      string              `json:"profile_name"`
	ActiveTargetId   int                 `json:"active_target_id"`
	ActiveTargetName string              `json:"active_target_name"`
	FailoverEnabled  bool                `json:"failover_enabled"`
	AllowOwnerSwitch bool                `json:"allow_owner_switch"`
	CanSwitch        bool                `json:"can_switch"`
	Version          int64               `json:"version"`
	Targets          []routeTargetOption `json:"targets"`
}

type routeTokenOverview struct {
	TokenId         int                   `json:"token_id"`
	TokenName       string                `json:"token_name"`
	TokenGroup      string                `json:"token_group"`
	Status          int                   `json:"status"`
	Binding         *routeBindingOverview `json:"binding,omitempty"`
	Inherited       bool                  `json:"inherited"`
	CanSwitch       bool                  `json:"can_switch"`
	FailoverDefault bool                  `json:"failover_default"`
}

type routeOverviewResponse struct {
	Enabled         bool                 `json:"enabled"`
	FailoverDefault bool                 `json:"failover_default"`
	Tokens          []routeTokenOverview `json:"tokens"`
}

type routeUserPreferenceRequest struct {
	TargetId        int   `json:"target_id"`
	ExpectedVersion int64 `json:"expected_version"`
}

type routeFailoverRequest struct {
	Enabled         bool  `json:"enabled"`
	ExpectedVersion int64 `json:"expected_version"`
}

type routeHealthResetRequest struct {
	TargetId int    `json:"target_id"`
	Model    string `json:"model"`
}

func routeHealthByTarget() map[int]service.RouteHealthSnapshot {
	result := make(map[int]service.RouteHealthSnapshot)
	for _, snapshot := range service.ListRouteHealthSnapshots() {
		existing, ok := result[snapshot.TargetID]
		if !ok {
			result[snapshot.TargetID] = snapshot
			continue
		}
		if routeHealthRank(snapshot.State) > routeHealthRank(existing.State) {
			result[snapshot.TargetID] = snapshot
		}
	}
	return result
}

func routeHealthRank(state string) int {
	switch state {
	case "open":
		return 2
	case "half_open":
		return 1
	default:
		return 0
	}
}

func buildRouteTargetOptions(profile *model.RouteProfile, activeTargetId int, health map[int]service.RouteHealthSnapshot) []routeTargetOption {
	if profile == nil {
		return []routeTargetOption{}
	}
	options := make([]routeTargetOption, 0, len(profile.Targets))
	activeFound := false
	for _, target := range profile.Targets {
		if !target.Enabled {
			continue
		}
		models := make([]string, 0, len(target.ModelMapping))
		for source := range target.ModelMapping {
			models = append(models, source)
		}
		sort.Strings(models)
		state := "closed"
		openUntil := int64(0)
		if snapshot, ok := health[target.Id]; ok {
			state = snapshot.State
			if state != "closed" {
				openUntil = snapshot.OpenUntil
			}
		}
		healthy := state != "open"
		if target.Id == activeTargetId {
			activeFound = true
		}
		options = append(options, routeTargetOption{
			Id:              target.Id,
			Name:            target.Name,
			Description:     target.Description,
			Healthy:         healthy,
			HealthState:     state,
			CircuitOpenTill: openUntil,
			SupportedModels: models,
			Current:         target.Id == activeTargetId,
		})
	}
	if !activeFound && len(options) > 0 {
		options[0].Current = true
	}
	return options
}

func routeScopeRank(scope string) int {
	switch scope {
	case model.RouteScopeToken:
		return 0
	case model.RouteScopeUser:
		return 1
	case model.RouteScopeGroup:
		return 2
	case model.RouteScopeGlobal:
		return 3
	default:
		return 9
	}
}

func routeBindingApplies(binding *model.RouteBinding, token *model.Token, userGroup string, profile *model.RouteProfile) bool {
	if binding == nil || !binding.Enabled || profile == nil || !profile.Enabled {
		return false
	}
	switch binding.ScopeType {
	case model.RouteScopeToken:
		return binding.ScopeId == strconv.Itoa(token.Id)
	case model.RouteScopeUser:
		return binding.ScopeId == strconv.Itoa(token.UserId)
	case model.RouteScopeGroup:
		group := strings.TrimSpace(token.Group)
		if group == "" || group == "auto" {
			group = strings.TrimSpace(userGroup)
		}
		return binding.ScopeId == group
	case model.RouteScopeGlobal:
		return binding.ScopeId == "*"
	default:
		return false
	}
}

func resolveRouteBindingForToken(bindings []*model.RouteBinding, profiles map[int]*model.RouteProfile, token *model.Token, userGroup string) *model.RouteBinding {
	candidates := make([]*model.RouteBinding, 0)
	for _, binding := range bindings {
		profile := profiles[binding.ProfileId]
		if routeBindingApplies(binding, token, userGroup, profile) && len(buildRouteTargetOptions(profile, binding.ActiveTargetId, nil)) > 0 {
			candidates = append(candidates, binding)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		ri, rj := routeScopeRank(candidates[i].ScopeType), routeScopeRank(candidates[j].ScopeType)
		if ri != rj {
			return ri < rj
		}
		return candidates[i].Id < candidates[j].Id
	})
	return candidates[0]
}

func canManageRouteBinding(c *gin.Context, binding *model.RouteBinding) bool {
	if binding == nil {
		return false
	}
	if c.GetInt("role") >= common.RoleAdminUser {
		return true
	}
	if binding.ScopeType != model.RouteScopeToken || !binding.AllowOwnerSwitch {
		return false
	}
	tokenID, err := strconv.Atoi(binding.ScopeId)
	if err != nil || tokenID <= 0 {
		return false
	}
	_, err = model.GetTokenByIds(tokenID, c.GetInt("id"))
	return err == nil
}

func buildRouteBindingOverview(c *gin.Context, binding *model.RouteBinding, profile *model.RouteProfile, health map[int]service.RouteHealthSnapshot) *routeBindingOverview {
	if binding == nil || profile == nil {
		return nil
	}
	options := buildRouteTargetOptions(profile, binding.ActiveTargetId, health)
	activeTargetId := binding.ActiveTargetId
	activeName := ""
	for _, target := range profile.Targets {
		if target.Id == activeTargetId && target.Enabled {
			activeName = target.Name
			break
		}
	}
	if activeName == "" && len(options) > 0 {
		activeTargetId = options[0].Id
		activeName = options[0].Name
	}
	return &routeBindingOverview{
		Id:               binding.Id,
		ScopeType:        binding.ScopeType,
		ScopeId:          binding.ScopeId,
		ProfileId:        binding.ProfileId,
		ProfileName:      profile.Name,
		ActiveTargetId:   activeTargetId,
		ActiveTargetName: activeName,
		FailoverEnabled:  binding.FailoverEnabled,
		AllowOwnerSwitch: binding.AllowOwnerSwitch,
		CanSwitch:        canManageRouteBinding(c, binding),
		Version:          binding.Version,
		Targets:          options,
	}
}

func GetRouteOverview(c *gin.Context) {
	setting, err := model.GetRouteGlobalSetting()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	userID := c.GetInt("id")
	userGroup := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
	if userGroup == "" {
		userGroup = c.GetString("group")
	}
	tokens, err := model.GetAllUserTokens(userID, 0, 1000)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	allBindings, err := model.ListRouteBindings("", "")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	profilesList, err := model.ListRouteProfiles()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	profiles := make(map[int]*model.RouteProfile, len(profilesList))
	for _, profile := range profilesList {
		profiles[profile.Id] = profile
	}
	health := routeHealthByTarget()
	items := make([]routeTokenOverview, 0, len(tokens))
	for _, token := range tokens {
		binding := resolveRouteBindingForToken(allBindings, profiles, token, userGroup)
		item := routeTokenOverview{
			TokenId:         token.Id,
			TokenName:       token.Name,
			TokenGroup:      token.Group,
			Status:          token.Status,
			FailoverDefault: setting.FailoverDefault,
		}
		if binding != nil {
			item.Binding = buildRouteBindingOverview(c, binding, profiles[binding.ProfileId], health)
			item.Inherited = binding.ScopeType != model.RouteScopeToken
			item.CanSwitch = canManageRouteBinding(c, binding)
		}
		items = append(items, item)
	}
	common.ApiSuccess(c, routeOverviewResponse{
		Enabled:         setting.Enabled,
		FailoverDefault: setting.FailoverDefault,
		Tokens:          items,
	})
}

func ActivateRouteBinding(c *gin.Context) {
	bindingID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorMsg(c, "无效的线路绑定 ID")
		return
	}
	binding, err := model.GetRouteBindingById(bindingID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !canManageRouteBinding(c, binding) {
		common.ApiErrorMsg(c, "无权切换该线路绑定")
		return
	}
	var request routeUserPreferenceRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiError(c, err)
		return
	}
	if request.TargetId <= 0 {
		common.ApiErrorMsg(c, "目标线路不能为空")
		return
	}
	updated, err := model.ActivateRouteBinding(bindingID, request.TargetId, request.ExpectedVersion)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateRouteCache()
	if c.GetInt("role") >= common.RoleAdminUser {
		recordManageAudit(c, "route.binding_activate", map[string]interface{}{"binding_id": bindingID, "target_id": request.TargetId})
	} else {
		recordUserSecurityAudit(c, c.GetInt("id"), "route.binding_activate", map[string]interface{}{"binding_id": bindingID, "target_id": request.TargetId})
	}
	common.ApiSuccess(c, updated)
}

func UpdateRouteBindingFailover(c *gin.Context) {
	bindingID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorMsg(c, "无效的线路绑定 ID")
		return
	}
	binding, err := model.GetRouteBindingById(bindingID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !canManageRouteBinding(c, binding) {
		common.ApiErrorMsg(c, "无权修改该线路的自动切换设置")
		return
	}
	var request routeFailoverRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiError(c, err)
		return
	}
	updated, err := model.UpdateRouteBindingFailover(bindingID, request.Enabled, request.ExpectedVersion)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateRouteCache()
	if c.GetInt("role") >= common.RoleAdminUser {
		recordManageAudit(c, "route.binding_failover", map[string]interface{}{"binding_id": bindingID, "enabled": request.Enabled})
	} else {
		recordUserSecurityAudit(c, c.GetInt("id"), "route.binding_failover", map[string]interface{}{"binding_id": bindingID, "enabled": request.Enabled})
	}
	common.ApiSuccess(c, updated)
}

func GetRouteEvents(c *gin.Context) {
	includeAll := c.Query("all") == "1" && c.GetInt("role") >= common.RoleAdminUser
	limit := 50
	if value, err := strconv.Atoi(c.Query("limit")); err == nil && value > 0 {
		limit = value
	}
	events, err := model.ListRouteEvents(c.GetInt("id"), includeAll, limit)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, events)
}

func GetRouteGlobalSetting(c *gin.Context) {
	setting, err := model.GetRouteGlobalSetting()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, setting)
}

func UpdateRouteGlobalSetting(c *gin.Context) {
	var setting model.RouteGlobalSetting
	if err := c.ShouldBindJSON(&setting); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.SaveRouteGlobalSetting(&setting); err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateRouteCache()
	recordManageAudit(c, "route.setting_update", map[string]interface{}{"enabled": setting.Enabled, "failover_default": setting.FailoverDefault})
	common.ApiSuccess(c, &setting)
}

func GetRouteProfiles(c *gin.Context) {
	profiles, err := model.ListRouteProfiles()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, profiles)
}

func GetRouteProfile(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorMsg(c, "无效的路由方案 ID")
		return
	}
	profile, err := model.GetRouteProfileById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, profile)
}

func validateRouteProfileChannels(profile *model.RouteProfile) error {
	if profile == nil {
		return errors.New("路由方案不能为空")
	}
	ids := make([]int, 0)
	seen := make(map[int]struct{})
	for _, target := range profile.Targets {
		for _, binding := range target.Channels {
			if binding.ChannelId <= 0 {
				continue
			}
			if _, ok := seen[binding.ChannelId]; ok {
				continue
			}
			seen[binding.ChannelId] = struct{}{}
			ids = append(ids, binding.ChannelId)
		}
	}
	if len(ids) == 0 {
		return errors.New("路由方案没有绑定渠道")
	}
	channels, err := model.GetChannelsByIds(ids)
	if err != nil {
		return err
	}
	if len(channels) != len(ids) {
		return fmt.Errorf("部分渠道不存在，期望 %d 个，实际 %d 个", len(ids), len(channels))
	}
	return nil
}

func CreateRouteProfile(c *gin.Context) {
	var profile model.RouteProfile
	if err := c.ShouldBindJSON(&profile); err != nil {
		common.ApiError(c, err)
		return
	}
	profile.Id = 0
	if err := validateRouteProfileChannels(&profile); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.SaveRouteProfile(&profile); err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateRouteCache()
	recordManageAudit(c, "route.profile_create", map[string]interface{}{"profile_id": profile.Id, "name": profile.Name})
	saved, err := model.GetRouteProfileById(profile.Id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, saved)
}

func UpdateRouteProfile(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorMsg(c, "无效的路由方案 ID")
		return
	}
	var profile model.RouteProfile
	if err := c.ShouldBindJSON(&profile); err != nil {
		common.ApiError(c, err)
		return
	}
	profile.Id = id
	if err := validateRouteProfileChannels(&profile); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.SaveRouteProfile(&profile); err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateRouteCache()
	recordManageAudit(c, "route.profile_update", map[string]interface{}{"profile_id": profile.Id, "name": profile.Name})
	saved, err := model.GetRouteProfileById(profile.Id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, saved)
}

func DeleteRouteProfile(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorMsg(c, "无效的路由方案 ID")
		return
	}
	if err := model.DeleteRouteProfile(id); err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateRouteCache()
	recordManageAudit(c, "route.profile_delete", map[string]interface{}{"profile_id": id})
	common.ApiSuccess(c, nil)
}

type routeBindingAdminItem struct {
	*model.RouteBinding
	ProfileName      string `json:"profile_name"`
	ActiveTargetName string `json:"active_target_name"`
	AffectedTokens   int64  `json:"affected_tokens"`
	ScopeName        string `json:"scope_name"`
	ScopeMeta        string `json:"scope_meta"`
}

type routeScopeOption struct {
	Value       string `json:"value"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

func populateRouteBindingScopeDisplay(item *routeBindingAdminItem) {
	if item == nil || item.RouteBinding == nil {
		return
	}
	switch item.ScopeType {
	case model.RouteScopeToken:
		id, err := strconv.Atoi(item.ScopeId)
		if err != nil {
			return
		}
		token, err := model.GetTokenById(id)
		if err != nil {
			return
		}
		item.ScopeName = token.Name
		item.ScopeMeta = fmt.Sprintf("#%d", token.Id)
		if username, err := model.GetUsernameById(token.UserId, false); err == nil && username != "" {
			item.ScopeMeta += " · " + username
		}
		if token.Group != "" {
			item.ScopeMeta += " · " + token.Group
		}
	case model.RouteScopeUser:
		id, err := strconv.Atoi(item.ScopeId)
		if err != nil {
			return
		}
		user, err := model.GetUserById(id, false)
		if err != nil {
			return
		}
		item.ScopeName = user.DisplayName
		if strings.TrimSpace(item.ScopeName) == "" {
			item.ScopeName = user.Username
		}
		item.ScopeMeta = fmt.Sprintf("#%d", user.Id)
		if user.Username != "" && user.Username != item.ScopeName {
			item.ScopeMeta += " · @" + user.Username
		}
		if user.Group != "" {
			item.ScopeMeta += " · " + user.Group
		}
	case model.RouteScopeGroup:
		item.ScopeName = item.ScopeId
	}
}

func listRouteScopeOptions(scopeType string, keyword string) ([]routeScopeOption, error) {
	keyword = strings.TrimSpace(keyword)
	switch scopeType {
	case model.RouteScopeToken:
		rows, err := model.SearchRouteTokenScopes(keyword, 20)
		if err != nil {
			return nil, err
		}
		options := make([]routeScopeOption, 0, len(rows))
		for _, row := range rows {
			label := row.Name
			if label == "" {
				label = fmt.Sprintf("API Key #%d", row.Id)
			}
			description := fmt.Sprintf("#%d", row.Id)
			if row.Username != "" {
				description += " · " + row.Username
			}
			if row.Group != "" {
				description += " · " + row.Group
			}
			options = append(options, routeScopeOption{
				Value:       strconv.Itoa(row.Id),
				Label:       label,
				Description: description,
			})
		}
		return options, nil
	case model.RouteScopeUser:
		users, _, err := model.SearchUsers(keyword, "", nil, nil, 0, 20)
		if err != nil {
			return nil, err
		}
		options := make([]routeScopeOption, 0, len(users))
		for _, user := range users {
			label := user.DisplayName
			if strings.TrimSpace(label) == "" {
				label = user.Username
			}
			if label == "" {
				label = fmt.Sprintf("User #%d", user.Id)
			}
			description := fmt.Sprintf("#%d", user.Id)
			if user.Username != "" && user.Username != label {
				description += " · @" + user.Username
			}
			if user.Group != "" {
				description += " · " + user.Group
			}
			options = append(options, routeScopeOption{
				Value:       strconv.Itoa(user.Id),
				Label:       label,
				Description: description,
			})
		}
		return options, nil
	case model.RouteScopeGroup:
		names := make([]string, 0)
		for name := range ratio_setting.GetGroupRatioCopy() {
			if keyword == "" || strings.Contains(strings.ToLower(name), strings.ToLower(keyword)) {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		options := make([]routeScopeOption, 0, len(names))
		for _, name := range names {
			options = append(options, routeScopeOption{Value: name, Label: name})
		}
		return options, nil
	case model.RouteScopeGlobal:
		return []routeScopeOption{{Value: "*", Label: "*"}}, nil
	default:
		return nil, errors.New("不支持的线路绑定范围")
	}
}

func GetRouteScopeOptions(c *gin.Context) {
	options, err := listRouteScopeOptions(c.Query("scope_type"), c.Query("keyword"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, options)
}

func GetRouteBindings(c *gin.Context) {
	bindings, err := model.ListRouteBindings(c.Query("scope_type"), c.Query("scope_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	profilesList, err := model.ListRouteProfiles()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	profiles := make(map[int]*model.RouteProfile, len(profilesList))
	for _, profile := range profilesList {
		profiles[profile.Id] = profile
	}
	items := make([]routeBindingAdminItem, 0, len(bindings))
	for _, binding := range bindings {
		profile := profiles[binding.ProfileId]
		item := routeBindingAdminItem{RouteBinding: binding}
		if profile != nil {
			item.ProfileName = profile.Name
			for _, target := range profile.Targets {
				if target.Id == binding.ActiveTargetId {
					item.ActiveTargetName = target.Name
					break
				}
			}
		}
		switch binding.ScopeType {
		case model.RouteScopeToken:
			item.AffectedTokens = 1
		case model.RouteScopeUser:
			item.AffectedTokens, _ = model.CountUserTokensByUserIDString(binding.ScopeId)
		case model.RouteScopeGroup:
			item.AffectedTokens, _ = model.CountTokensInGroup(binding.ScopeId)
		case model.RouteScopeGlobal:
			item.AffectedTokens, _ = model.CountAllTokens()
		}
		populateRouteBindingScopeDisplay(&item)
		items = append(items, item)
	}
	common.ApiSuccess(c, items)
}

func CreateRouteBinding(c *gin.Context) {
	var binding model.RouteBinding
	if err := c.ShouldBindJSON(&binding); err != nil {
		common.ApiError(c, err)
		return
	}
	binding.Id = 0
	if err := validateRouteBindingScope(&binding); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.SaveRouteBinding(&binding); err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateRouteCache()
	recordManageAudit(c, "route.binding_create", map[string]interface{}{"binding_id": binding.Id, "scope_type": binding.ScopeType, "scope_id": binding.ScopeId})
	common.ApiSuccess(c, &binding)
}

func UpdateRouteBinding(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorMsg(c, "无效的线路绑定 ID")
		return
	}
	var binding model.RouteBinding
	if err := c.ShouldBindJSON(&binding); err != nil {
		common.ApiError(c, err)
		return
	}
	binding.Id = id
	if err := validateRouteBindingScope(&binding); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.SaveRouteBinding(&binding); err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateRouteCache()
	recordManageAudit(c, "route.binding_update", map[string]interface{}{"binding_id": binding.Id, "scope_type": binding.ScopeType, "scope_id": binding.ScopeId})
	common.ApiSuccess(c, &binding)
}

func validateRouteBindingScope(binding *model.RouteBinding) error {
	if binding == nil {
		return errors.New("线路绑定不能为空")
	}
	switch binding.ScopeType {
	case model.RouteScopeToken:
		id, err := strconv.Atoi(binding.ScopeId)
		if err != nil || id <= 0 {
			return errors.New("无效的 API Key ID")
		}
		if _, err := model.GetTokenById(id); err != nil {
			return errors.New("API Key 不存在")
		}
	case model.RouteScopeUser:
		id, err := strconv.Atoi(binding.ScopeId)
		if err != nil || id <= 0 {
			return errors.New("无效的用户 ID")
		}
		if _, err := model.GetUserById(id, false); err != nil {
			return errors.New("用户不存在")
		}
	case model.RouteScopeGroup:
		if strings.TrimSpace(binding.ScopeId) == "" {
			return errors.New("分组不能为空")
		}
	case model.RouteScopeGlobal:
		binding.ScopeId = "*"
	default:
		return errors.New("不支持的线路绑定范围")
	}
	return nil
}

func DeleteRouteBinding(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorMsg(c, "无效的线路绑定 ID")
		return
	}
	if err := model.DeleteRouteBinding(id); err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateRouteCache()
	recordManageAudit(c, "route.binding_delete", map[string]interface{}{"binding_id": id})
	common.ApiSuccess(c, nil)
}

func GetRouteHealth(c *gin.Context) {
	common.ApiSuccess(c, service.ListRouteHealthSnapshots())
}

func ResetRouteHealth(c *gin.Context) {
	var request routeHealthResetRequest
	if err := c.ShouldBindJSON(&request); err != nil && err.Error() != "EOF" {
		common.ApiError(c, err)
		return
	}
	service.ResetRouteHealth(request.TargetId, request.Model)
	recordManageAudit(c, "route.health_reset", map[string]interface{}{"target_id": request.TargetId, "model": request.Model})
	common.ApiSuccess(c, nil)
}
