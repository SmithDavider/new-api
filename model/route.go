package model

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	RouteScopeToken  = "token"
	RouteScopeUser   = "user"
	RouteScopeGroup  = "group"
	RouteScopeGlobal = "global"
)

// RouteStringList stores a string list in a text column while exposing a JSON
// array to API clients. Keeping the SQL type text keeps this compatible with
// SQLite, MySQL and PostgreSQL without provider-specific JSON dependencies.
type RouteStringList []string

func (values RouteStringList) Value() (driver.Value, error) {
	if values == nil {
		return "[]", nil
	}
	data, err := common.Marshal([]string(values))
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

func (values *RouteStringList) Scan(value any) error {
	if values == nil {
		return nil
	}
	if value == nil {
		*values = nil
		return nil
	}
	var raw []byte
	switch v := value.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("unsupported route string list type %T", value)
	}
	if strings.TrimSpace(string(raw)) == "" {
		*values = nil
		return nil
	}
	var parsed []string
	if err := common.Unmarshal(raw, &parsed); err != nil {
		return err
	}
	*values = parsed
	return nil
}

// RouteModelMapping maps a client-facing model name to the model sent to a
// target. Empty mappings mean pass-through.
type RouteModelMapping map[string]string

func (mapping RouteModelMapping) Value() (driver.Value, error) {
	if mapping == nil {
		return "{}", nil
	}
	data, err := common.Marshal(map[string]string(mapping))
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

func (mapping *RouteModelMapping) Scan(value any) error {
	if mapping == nil {
		return nil
	}
	if value == nil {
		*mapping = nil
		return nil
	}
	var raw []byte
	switch v := value.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("unsupported route model mapping type %T", value)
	}
	if strings.TrimSpace(string(raw)) == "" {
		*mapping = nil
		return nil
	}
	var parsed map[string]string
	if err := common.Unmarshal(raw, &parsed); err != nil {
		return err
	}
	*mapping = parsed
	return nil
}

type RouteGlobalSetting struct {
	Id                      int  `json:"id" gorm:"primaryKey"`
	Enabled                 bool `json:"enabled"`
	FailoverDefault         bool `json:"failover_default"`
	CircuitFailureThreshold int  `json:"circuit_failure_threshold"`
	CircuitSuccessThreshold int  `json:"circuit_success_threshold"`
	CircuitTimeoutSeconds   int  `json:"circuit_timeout_seconds"`
}

func (RouteGlobalSetting) TableName() string {
	return "route_global_settings"
}

func DefaultRouteGlobalSetting() RouteGlobalSetting {
	return RouteGlobalSetting{
		Id:                      1,
		Enabled:                 false,
		FailoverDefault:         false,
		CircuitFailureThreshold: 5,
		CircuitSuccessThreshold: 1,
		CircuitTimeoutSeconds:   60,
	}
}

func GetRouteGlobalSetting() (*RouteGlobalSetting, error) {
	setting := DefaultRouteGlobalSetting()
	err := DB.First(&setting, "id = ?", 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if createErr := DB.Create(&setting).Error; createErr != nil {
			return nil, createErr
		}
		return &setting, nil
	}
	if err != nil {
		return nil, err
	}
	return &setting, nil
}

func SaveRouteGlobalSetting(setting *RouteGlobalSetting) error {
	if setting == nil {
		return errors.New("route setting is nil")
	}
	setting.Id = 1
	if setting.CircuitFailureThreshold <= 0 {
		setting.CircuitFailureThreshold = 5
	}
	if setting.CircuitSuccessThreshold <= 0 {
		setting.CircuitSuccessThreshold = 1
	}
	if setting.CircuitTimeoutSeconds <= 0 {
		setting.CircuitTimeoutSeconds = 60
	}
	return DB.Save(setting).Error
}

type RouteProfile struct {
	Id                      int             `json:"id" gorm:"primaryKey"`
	Name                    string          `json:"name" gorm:"type:varchar(128);not null;uniqueIndex"`
	Description             string          `json:"description" gorm:"type:varchar(512)"`
	Enabled                 bool            `json:"enabled"`
	ModelRegex              RouteStringList `json:"model_regex" gorm:"type:text"`
	PathRegex               RouteStringList `json:"path_regex" gorm:"type:text"`
	UserAgentContains       RouteStringList `json:"user_agent_contains" gorm:"type:text"`
	CircuitFailureThreshold int             `json:"circuit_failure_threshold"`
	CircuitSuccessThreshold int             `json:"circuit_success_threshold"`
	CircuitTimeoutSeconds   int             `json:"circuit_timeout_seconds"`
	CreatedTime             int64           `json:"created_time" gorm:"bigint"`
	UpdatedTime             int64           `json:"updated_time" gorm:"bigint"`
	Targets                 []RouteTarget   `json:"targets,omitempty" gorm:"foreignKey:ProfileId"`
}

type RouteTarget struct {
	Id           int                  `json:"id" gorm:"primaryKey"`
	ProfileId    int                  `json:"profile_id" gorm:"index;not null"`
	Name         string               `json:"name" gorm:"type:varchar(128);not null"`
	Description  string               `json:"description" gorm:"type:varchar(512)"`
	SortOrder    int                  `json:"sort_order" gorm:"index;default:0"`
	Enabled      bool                 `json:"enabled"`
	ModelMapping RouteModelMapping    `json:"model_mapping" gorm:"type:text"`
	CreatedTime  int64                `json:"created_time" gorm:"bigint"`
	UpdatedTime  int64                `json:"updated_time" gorm:"bigint"`
	Channels     []RouteTargetChannel `json:"channels,omitempty" gorm:"foreignKey:TargetId"`
}

type RouteTargetChannel struct {
	Id        int `json:"id" gorm:"primaryKey"`
	TargetId  int `json:"target_id" gorm:"not null;uniqueIndex:idx_route_target_channel"`
	ChannelId int `json:"channel_id" gorm:"not null;uniqueIndex:idx_route_target_channel"`
}

type RouteBinding struct {
	Id               int    `json:"id" gorm:"primaryKey"`
	ProfileId        int    `json:"profile_id" gorm:"index;not null"`
	ScopeType        string `json:"scope_type" gorm:"type:varchar(16);not null;uniqueIndex:idx_route_binding_scope"`
	ScopeId          string `json:"scope_id" gorm:"type:varchar(128);not null;uniqueIndex:idx_route_binding_scope"`
	ActiveTargetId   int    `json:"active_target_id"`
	PreviousTargetId int    `json:"previous_target_id"`
	FailoverEnabled  bool   `json:"failover_enabled"`
	Enabled          bool   `json:"enabled"`
	AllowOwnerSwitch bool   `json:"allow_owner_switch"`
	Version          int64  `json:"version" gorm:"not null;default:0"`
	CreatedTime      int64  `json:"created_time" gorm:"bigint"`
	UpdatedTime      int64  `json:"updated_time" gorm:"bigint"`
}

type RouteEvent struct {
	Id            int    `json:"id" gorm:"primaryKey"`
	RequestId     string `json:"request_id" gorm:"type:varchar(128);index"`
	UserId        int    `json:"user_id" gorm:"index"`
	TokenId       int    `json:"token_id" gorm:"index"`
	BindingId     int    `json:"binding_id" gorm:"index"`
	ProfileId     int    `json:"profile_id" gorm:"index"`
	TargetId      int    `json:"target_id" gorm:"index"`
	TargetName    string `json:"target_name" gorm:"type:varchar(128)"`
	ChannelId     int    `json:"channel_id" gorm:"index"`
	Model         string `json:"model" gorm:"type:varchar(128);index"`
	Path          string `json:"path" gorm:"type:varchar(255)"`
	Attempt       int    `json:"attempt"`
	Outcome       string `json:"outcome" gorm:"type:varchar(32);index"`
	Failover      bool   `json:"failover"`
	StatusCode    int    `json:"status_code"`
	ErrorClass    string `json:"error_class" gorm:"type:varchar(64)"`
	StreamStarted bool   `json:"stream_started"`
	CacheAffinity bool   `json:"cache_affinity"`
	LatencyMs     int64  `json:"latency_ms"`
	CreatedTime   int64  `json:"created_time" gorm:"bigint;index"`
}

func (profile *RouteProfile) Normalize() {
	profile.Name = strings.TrimSpace(profile.Name)
	profile.Description = strings.TrimSpace(profile.Description)
	if profile.CircuitFailureThreshold < 0 {
		profile.CircuitFailureThreshold = 0
	}
	if profile.CircuitSuccessThreshold < 0 {
		profile.CircuitSuccessThreshold = 0
	}
	if profile.CircuitTimeoutSeconds < 0 {
		profile.CircuitTimeoutSeconds = 0
	}
	for i := range profile.Targets {
		target := &profile.Targets[i]
		target.Name = strings.TrimSpace(target.Name)
		target.Description = strings.TrimSpace(target.Description)
		if target.SortOrder <= 0 {
			target.SortOrder = i + 1
		}
	}
}

func ValidateRouteProfile(profile *RouteProfile) error {
	if profile == nil {
		return errors.New("route profile is nil")
	}
	profile.Normalize()
	if profile.Name == "" {
		return errors.New("路由方案名称不能为空")
	}
	if len(profile.Targets) == 0 {
		return errors.New("路由方案至少需要一条线路")
	}
	for _, pattern := range profile.ModelRegex {
		if strings.TrimSpace(pattern) == "" {
			continue
		}
		if _, err := regexp.Compile(pattern); err != nil {
			return fmt.Errorf("模型正则无效: %s", pattern)
		}
	}
	for _, pattern := range profile.PathRegex {
		if strings.TrimSpace(pattern) == "" {
			continue
		}
		if _, err := regexp.Compile(pattern); err != nil {
			return fmt.Errorf("路径正则无效: %s", pattern)
		}
	}
	seenTargetNames := make(map[string]struct{}, len(profile.Targets))
	for _, target := range profile.Targets {
		if target.Name == "" {
			return errors.New("线路名称不能为空")
		}
		if _, exists := seenTargetNames[target.Name]; exists {
			return fmt.Errorf("线路名称重复: %s", target.Name)
		}
		seenTargetNames[target.Name] = struct{}{}
		if len(target.Channels) == 0 {
			return fmt.Errorf("线路 %s 至少需要绑定一个渠道", target.Name)
		}
		for _, channel := range target.Channels {
			if channel.ChannelId <= 0 {
				return fmt.Errorf("线路 %s 包含无效渠道", target.Name)
			}
		}
	}
	return nil
}

func loadRouteTargets(profileIDs []int) (map[int][]RouteTarget, error) {
	result := make(map[int][]RouteTarget, len(profileIDs))
	if len(profileIDs) == 0 {
		return result, nil
	}
	var targets []RouteTarget
	if err := DB.Where("profile_id IN ?", profileIDs).Order("sort_order asc, id asc").Find(&targets).Error; err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return result, nil
	}
	targetIDs := make([]int, 0, len(targets))
	for _, target := range targets {
		targetIDs = append(targetIDs, target.Id)
	}
	var channels []RouteTargetChannel
	if err := DB.Where("target_id IN ?", targetIDs).Order("id asc").Find(&channels).Error; err != nil {
		return nil, err
	}
	byTarget := make(map[int][]RouteTargetChannel, len(targets))
	for _, channel := range channels {
		byTarget[channel.TargetId] = append(byTarget[channel.TargetId], channel)
	}
	for _, target := range targets {
		target.Channels = byTarget[target.Id]
		result[target.ProfileId] = append(result[target.ProfileId], target)
	}
	return result, nil
}

func ListRouteProfiles() ([]*RouteProfile, error) {
	var profiles []*RouteProfile
	if err := DB.Order("id desc").Find(&profiles).Error; err != nil {
		return nil, err
	}
	profileIDs := make([]int, 0, len(profiles))
	for _, profile := range profiles {
		profileIDs = append(profileIDs, profile.Id)
	}
	targetsByProfile, err := loadRouteTargets(profileIDs)
	if err != nil {
		return nil, err
	}
	for _, profile := range profiles {
		profile.Targets = targetsByProfile[profile.Id]
	}
	return profiles, nil
}

func GetRouteProfileById(id int) (*RouteProfile, error) {
	profile := &RouteProfile{}
	if err := DB.First(profile, "id = ?", id).Error; err != nil {
		return nil, err
	}
	targetsByProfile, err := loadRouteTargets([]int{id})
	if err != nil {
		return nil, err
	}
	profile.Targets = targetsByProfile[id]
	return profile, nil
}

func SaveRouteProfile(profile *RouteProfile) error {
	if err := ValidateRouteProfile(profile); err != nil {
		return err
	}
	now := common.GetTimestamp()
	return DB.Transaction(func(tx *gorm.DB) error {
		profile.UpdatedTime = now
		if profile.Id == 0 {
			profile.CreatedTime = now
			if err := tx.Omit("Targets").Create(profile).Error; err != nil {
				return err
			}
		} else {
			var existing RouteProfile
			if err := tx.First(&existing, "id = ?", profile.Id).Error; err != nil {
				return err
			}
			profile.CreatedTime = existing.CreatedTime
			if err := tx.Model(&RouteProfile{}).Where("id = ?", profile.Id).Updates(map[string]any{
				"name":                      profile.Name,
				"description":               profile.Description,
				"enabled":                   profile.Enabled,
				"model_regex":               profile.ModelRegex,
				"path_regex":                profile.PathRegex,
				"user_agent_contains":       profile.UserAgentContains,
				"circuit_failure_threshold": profile.CircuitFailureThreshold,
				"circuit_success_threshold": profile.CircuitSuccessThreshold,
				"circuit_timeout_seconds":   profile.CircuitTimeoutSeconds,
				"updated_time":              now,
			}).Error; err != nil {
				return err
			}
		}

		var existingTargets []RouteTarget
		if err := tx.Where("profile_id = ?", profile.Id).Find(&existingTargets).Error; err != nil {
			return err
		}
		existingByID := make(map[int]RouteTarget, len(existingTargets))
		for _, target := range existingTargets {
			existingByID[target.Id] = target
		}
		kept := make(map[int]struct{}, len(profile.Targets))
		for i := range profile.Targets {
			target := &profile.Targets[i]
			target.ProfileId = profile.Id
			target.UpdatedTime = now
			if target.Id == 0 {
				target.CreatedTime = now
				if err := tx.Omit("Channels").Create(target).Error; err != nil {
					return err
				}
			} else {
				existing, ok := existingByID[target.Id]
				if !ok {
					return fmt.Errorf("线路 %d 不属于当前路由方案", target.Id)
				}
				target.CreatedTime = existing.CreatedTime
				if err := tx.Model(&RouteTarget{}).Where("id = ? AND profile_id = ?", target.Id, profile.Id).Updates(map[string]any{
					"name":          target.Name,
					"description":   target.Description,
					"sort_order":    target.SortOrder,
					"enabled":       target.Enabled,
					"model_mapping": target.ModelMapping,
					"updated_time":  now,
				}).Error; err != nil {
					return err
				}
			}
			kept[target.Id] = struct{}{}
			if err := tx.Where("target_id = ?", target.Id).Delete(&RouteTargetChannel{}).Error; err != nil {
				return err
			}
			seenChannels := make(map[int]struct{}, len(target.Channels))
			for _, channel := range target.Channels {
				if channel.ChannelId <= 0 {
					continue
				}
				if _, exists := seenChannels[channel.ChannelId]; exists {
					continue
				}
				seenChannels[channel.ChannelId] = struct{}{}
				if err := tx.Create(&RouteTargetChannel{TargetId: target.Id, ChannelId: channel.ChannelId}).Error; err != nil {
					return err
				}
			}
		}

		removedTargetIDs := make([]int, 0)
		for id := range existingByID {
			if _, ok := kept[id]; !ok {
				removedTargetIDs = append(removedTargetIDs, id)
			}
		}
		if len(removedTargetIDs) > 0 {
			if err := tx.Where("target_id IN ?", removedTargetIDs).Delete(&RouteTargetChannel{}).Error; err != nil {
				return err
			}
			if err := tx.Where("id IN ? AND profile_id = ?", removedTargetIDs, profile.Id).Delete(&RouteTarget{}).Error; err != nil {
				return err
			}
		}

		remainingTargets := loadTargetIDsFromProfile(profile)
		if len(remainingTargets) == 0 {
			return errors.New("路由方案没有可用线路")
		}
		if err := tx.Model(&RouteBinding{}).Where("profile_id = ? AND active_target_id NOT IN ?", profile.Id, remainingTargets).Update("active_target_id", remainingTargets[0]).Error; err != nil {
			return err
		}
		return nil
	})
}

func loadTargetIDsFromProfile(profile *RouteProfile) []int {
	ids := make([]int, 0, len(profile.Targets))
	for _, target := range profile.Targets {
		if target.Id > 0 {
			ids = append(ids, target.Id)
		}
	}
	return ids
}

func DeleteRouteProfile(id int) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&RouteBinding{}).Where("profile_id = ?", id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return errors.New("仍有 API Key 绑定该路由方案，请先解除绑定")
		}
		var targetIDs []int
		if err := tx.Model(&RouteTarget{}).Where("profile_id = ?", id).Pluck("id", &targetIDs).Error; err != nil {
			return err
		}
		if len(targetIDs) > 0 {
			if err := tx.Where("target_id IN ?", targetIDs).Delete(&RouteTargetChannel{}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("profile_id = ?", id).Delete(&RouteTarget{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&RouteProfile{}).Error
	})
}

func GetApplicableRouteBindings(tokenID int, userID int, group string) ([]*RouteBinding, error) {
	conditions := []string{"(scope_type = ? AND scope_id = ?)"}
	args := []any{RouteScopeToken, strconv.Itoa(tokenID)}
	if userID > 0 {
		conditions = append(conditions, "(scope_type = ? AND scope_id = ?)")
		args = append(args, RouteScopeUser, strconv.Itoa(userID))
	}
	if strings.TrimSpace(group) != "" {
		conditions = append(conditions, "(scope_type = ? AND scope_id = ?)")
		args = append(args, RouteScopeGroup, strings.TrimSpace(group))
	}
	conditions = append(conditions, "(scope_type = ? AND scope_id = ?)")
	args = append(args, RouteScopeGlobal, "*")

	var bindings []*RouteBinding
	query := DB.Where("enabled = ?", true).Where(strings.Join(conditions, " OR "), args...)
	if err := query.Find(&bindings).Error; err != nil {
		return nil, err
	}
	rank := map[string]int{RouteScopeToken: 0, RouteScopeUser: 1, RouteScopeGroup: 2, RouteScopeGlobal: 3}
	sort.SliceStable(bindings, func(i, j int) bool {
		ri, rj := rank[bindings[i].ScopeType], rank[bindings[j].ScopeType]
		if ri != rj {
			return ri < rj
		}
		return bindings[i].Id < bindings[j].Id
	})
	return bindings, nil
}

func ListRouteBindingsForTokens(tokenIDs []int) ([]*RouteBinding, error) {
	if len(tokenIDs) == 0 {
		return []*RouteBinding{}, nil
	}
	scopeIDs := make([]string, 0, len(tokenIDs))
	for _, id := range tokenIDs {
		scopeIDs = append(scopeIDs, strconv.Itoa(id))
	}
	var bindings []*RouteBinding
	if err := DB.Where("scope_type = ? AND scope_id IN ?", RouteScopeToken, scopeIDs).Order("id asc").Find(&bindings).Error; err != nil {
		return nil, err
	}
	return bindings, nil
}

func GetRouteBindingById(id int) (*RouteBinding, error) {
	binding := &RouteBinding{}
	if err := DB.First(binding, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return binding, nil
}

func SaveRouteBinding(binding *RouteBinding) error {
	if binding == nil {
		return errors.New("route binding is nil")
	}
	if binding.ProfileId <= 0 {
		return errors.New("必须选择路由方案")
	}
	if binding.ScopeType == "" {
		binding.ScopeType = RouteScopeToken
	}
	if binding.ScopeType == RouteScopeGlobal {
		binding.ScopeId = "*"
	}
	binding.ScopeId = strings.TrimSpace(binding.ScopeId)
	if binding.ScopeId == "" {
		return errors.New("绑定范围不能为空")
	}
	profile, err := GetRouteProfileById(binding.ProfileId)
	if err != nil {
		return err
	}
	if len(profile.Targets) == 0 {
		return errors.New("路由方案没有线路")
	}
	validTarget := false
	for _, target := range profile.Targets {
		if target.Id == binding.ActiveTargetId {
			validTarget = true
			break
		}
	}
	if !validTarget {
		binding.ActiveTargetId = profile.Targets[0].Id
	}
	now := common.GetTimestamp()
	binding.UpdatedTime = now
	if binding.Id == 0 {
		binding.CreatedTime = now
		if binding.Version <= 0 {
			binding.Version = 1
		}
		return DB.Create(binding).Error
	}
	var existing RouteBinding
	if err := DB.First(&existing, "id = ?", binding.Id).Error; err != nil {
		return err
	}
	binding.CreatedTime = existing.CreatedTime
	if binding.Version <= 0 {
		binding.Version = existing.Version
	} else if binding.Version != existing.Version {
		return errors.New("线路绑定已被其他操作更新，请刷新后重试")
	}
	binding.Version++
	result := DB.Model(&RouteBinding{}).Where("id = ? AND version = ?", binding.Id, existing.Version).Updates(map[string]any{
		"profile_id":         binding.ProfileId,
		"scope_type":         binding.ScopeType,
		"scope_id":           binding.ScopeId,
		"active_target_id":   binding.ActiveTargetId,
		"previous_target_id": existing.PreviousTargetId,
		"failover_enabled":   binding.FailoverEnabled,
		"enabled":            binding.Enabled,
		"allow_owner_switch": binding.AllowOwnerSwitch,
		"version":            binding.Version,
		"updated_time":       now,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("线路绑定已被其他操作更新，请刷新后重试")
	}
	return nil
}

func UpdateRouteBindingFailover(bindingID int, enabled bool, expectedVersion int64) (*RouteBinding, error) {
	binding, err := GetRouteBindingById(bindingID)
	if err != nil {
		return nil, err
	}
	if expectedVersion > 0 && binding.Version != expectedVersion {
		return nil, errors.New("线路绑定已被其他操作更新，请刷新后重试")
	}
	result := DB.Model(&RouteBinding{}).Where("id = ? AND version = ?", bindingID, binding.Version).Updates(map[string]any{
		"failover_enabled": enabled,
		"version":          binding.Version + 1,
		"updated_time":     common.GetTimestamp(),
	})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, errors.New("线路绑定已被其他操作更新，请刷新后重试")
	}
	return GetRouteBindingById(bindingID)
}

func ActivateRouteBinding(bindingID int, targetID int, expectedVersion int64) (*RouteBinding, error) {
	binding, err := GetRouteBindingById(bindingID)
	if err != nil {
		return nil, err
	}
	if expectedVersion > 0 && binding.Version != expectedVersion {
		return nil, errors.New("线路已被其他操作更新，请刷新后重试")
	}
	profile, err := GetRouteProfileById(binding.ProfileId)
	if err != nil {
		return nil, err
	}
	valid := false
	for _, target := range profile.Targets {
		if target.Id == targetID && target.Enabled {
			valid = true
			break
		}
	}
	if !valid {
		return nil, errors.New("目标线路不存在或已停用")
	}
	newVersion := binding.Version + 1
	result := DB.Model(&RouteBinding{}).Where("id = ? AND version = ?", binding.Id, binding.Version).Updates(map[string]any{
		"previous_target_id": binding.ActiveTargetId,
		"active_target_id":   targetID,
		"version":            newVersion,
		"updated_time":       common.GetTimestamp(),
	})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, errors.New("线路已被其他操作更新，请刷新后重试")
	}
	return GetRouteBindingById(binding.Id)
}

func DeleteRouteBinding(id int) error {
	return DB.Delete(&RouteBinding{}, "id = ?", id).Error
}

func CreateRouteEvent(event *RouteEvent) error {
	if event == nil {
		return nil
	}
	if event.CreatedTime <= 0 {
		event.CreatedTime = common.GetTimestamp()
	}
	return DB.Create(event).Error
}

func ListRouteEvents(userID int, includeAll bool, limit int) ([]*RouteEvent, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	query := DB.Model(&RouteEvent{})
	if !includeAll {
		query = query.Where("user_id = ?", userID)
	}
	var events []*RouteEvent
	if err := query.Order("id desc").Limit(limit).Find(&events).Error; err != nil {
		return nil, err
	}
	return events, nil
}

func ListRouteBindings(scopeType string, scopeID string) ([]*RouteBinding, error) {
	query := DB.Model(&RouteBinding{})
	if strings.TrimSpace(scopeType) != "" {
		query = query.Where("scope_type = ?", strings.TrimSpace(scopeType))
	}
	if strings.TrimSpace(scopeID) != "" {
		query = query.Where("scope_id = ?", strings.TrimSpace(scopeID))
	}
	var bindings []*RouteBinding
	if err := query.Order("id desc").Find(&bindings).Error; err != nil {
		return nil, err
	}
	return bindings, nil
}

func CountRouteBindingsByScope(scopeType string, scopeID string) (int64, error) {
	if strings.TrimSpace(scopeType) == "" || strings.TrimSpace(scopeID) == "" {
		return 0, nil
	}
	var count int64
	err := DB.Model(&RouteBinding{}).Where("scope_type = ? AND scope_id = ?", strings.TrimSpace(scopeType), strings.TrimSpace(scopeID)).Count(&count).Error
	return count, err
}

func CountTokensInGroup(group string) (int64, error) {
	group = strings.TrimSpace(group)
	if group == "" {
		return 0, nil
	}
	var count int64
	err := DB.Model(&Token{}).Where(commonGroupCol+" = ?", group).Count(&count).Error
	return count, err
}

func CountRouteBindingsForProfile(profileID int) (int64, error) {
	var count int64
	err := DB.Model(&RouteBinding{}).Where("profile_id = ?", profileID).Count(&count).Error
	return count, err
}
