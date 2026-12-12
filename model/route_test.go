package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createRouteTestProfile(t *testing.T, name string, channelIDs ...int) *RouteProfile {
	t.Helper()
	profile := &RouteProfile{
		Name:    name,
		Enabled: true,
		Targets: []RouteTarget{
			{
				Name:         "line-a",
				Enabled:      true,
				SortOrder:    1,
				ModelMapping: RouteModelMapping{"gpt-5": "gpt-5-a"},
			},
			{
				Name:      "line-b",
				Enabled:   true,
				SortOrder: 2,
			},
		},
	}
	for index := range profile.Targets {
		profile.Targets[index].Channels = []RouteTargetChannel{
			{ChannelId: channelIDs[index%len(channelIDs)]},
		}
	}
	require.NoError(t, SaveRouteProfile(profile))
	require.NotZero(t, profile.Id)
	require.Len(t, profile.Targets, 2)
	require.NotZero(t, profile.Targets[0].Id)
	require.NotZero(t, profile.Targets[1].Id)
	return profile
}

func TestRouteProfileAndBindingLifecycle(t *testing.T) {
	truncateTables(t)

	profile := createRouteTestProfile(t, "route-profile-lifecycle", 101, 102)

	loaded, err := GetRouteProfileById(profile.Id)
	require.NoError(t, err)
	require.Len(t, loaded.Targets, 2)
	assert.Equal(t, "gpt-5-a", loaded.Targets[0].ModelMapping["gpt-5"])
	assert.Equal(t, 101, loaded.Targets[0].Channels[0].ChannelId)
	assert.Equal(t, 102, loaded.Targets[1].Channels[0].ChannelId)

	binding := &RouteBinding{
		ProfileId:        profile.Id,
		ScopeType:        RouteScopeToken,
		ScopeId:          "88",
		ActiveTargetId:   profile.Targets[1].Id,
		FailoverEnabled:  true,
		Enabled:          true,
		AllowOwnerSwitch: true,
	}
	require.NoError(t, SaveRouteBinding(binding))
	require.NotZero(t, binding.Id)
	assert.EqualValues(t, 1, binding.Version)

	loadedBinding, err := GetRouteBindingById(binding.Id)
	require.NoError(t, err)
	assert.Equal(t, profile.Targets[1].Id, loadedBinding.ActiveTargetId)
	assert.True(t, loadedBinding.FailoverEnabled)

	activated, err := ActivateRouteBinding(binding.Id, profile.Targets[0].Id, loadedBinding.Version)
	require.NoError(t, err)
	assert.Equal(t, profile.Targets[0].Id, activated.ActiveTargetId)
	assert.Equal(t, profile.Targets[1].Id, activated.PreviousTargetId)
	assert.Equal(t, loadedBinding.Version+1, activated.Version)

	_, err = ActivateRouteBinding(binding.Id, profile.Targets[1].Id, loadedBinding.Version)
	require.Error(t, err, "stale versions must not overwrite a newer line switch")

	require.NoError(t, DeleteRouteBinding(binding.Id))
	_, err = GetRouteBindingById(binding.Id)
	require.Error(t, err)
}

func TestRouteBindingPriorityTokenThenUserThenGroupThenGlobal(t *testing.T) {
	truncateTables(t)

	profile := createRouteTestProfile(t, "route-profile-priority", 201)
	bindings := []*RouteBinding{
		{ProfileId: profile.Id, ScopeType: RouteScopeGlobal, ScopeId: "*", ActiveTargetId: profile.Targets[0].Id, Enabled: true},
		{ProfileId: profile.Id, ScopeType: RouteScopeGroup, ScopeId: "vip", ActiveTargetId: profile.Targets[0].Id, Enabled: true},
		{ProfileId: profile.Id, ScopeType: RouteScopeUser, ScopeId: "7", ActiveTargetId: profile.Targets[0].Id, Enabled: true},
		{ProfileId: profile.Id, ScopeType: RouteScopeToken, ScopeId: "42", ActiveTargetId: profile.Targets[0].Id, Enabled: true},
	}
	for _, binding := range bindings {
		require.NoError(t, SaveRouteBinding(binding))
	}

	applicable, err := GetApplicableRouteBindings(42, 7, "vip")
	require.NoError(t, err)
	require.Len(t, applicable, 4)
	assert.Equal(t, RouteScopeToken, applicable[0].ScopeType)
	assert.Equal(t, RouteScopeUser, applicable[1].ScopeType)
	assert.Equal(t, RouteScopeGroup, applicable[2].ScopeType)
	assert.Equal(t, RouteScopeGlobal, applicable[3].ScopeType)

	applicable, err = GetApplicableRouteBindings(999, 7, "vip")
	require.NoError(t, err)
	require.Len(t, applicable, 3)
	assert.Equal(t, RouteScopeUser, applicable[0].ScopeType)
}

func TestDeleteRouteProfileRejectsActiveBinding(t *testing.T) {
	truncateTables(t)

	profile := createRouteTestProfile(t, "route-profile-delete-guard", 301)
	binding := &RouteBinding{
		ProfileId:      profile.Id,
		ScopeType:      RouteScopeToken,
		ScopeId:        "55",
		ActiveTargetId: profile.Targets[0].Id,
		Enabled:        true,
	}
	require.NoError(t, SaveRouteBinding(binding))

	require.Error(t, DeleteRouteProfile(profile.Id), "a referenced profile must not be deleted")

	require.NoError(t, DeleteRouteBinding(binding.Id))
	require.NoError(t, DeleteRouteProfile(profile.Id))
	_, err := GetRouteProfileById(profile.Id)
	require.Error(t, err)
}

func TestSaveRouteProfileKeepsBindingOnRemainingLine(t *testing.T) {
	truncateTables(t)

	profile := createRouteTestProfile(t, "route-profile-remap", 401, 402)
	binding := &RouteBinding{
		ProfileId:      profile.Id,
		ScopeType:      RouteScopeToken,
		ScopeId:        "66",
		ActiveTargetId: profile.Targets[1].Id,
		Enabled:        true,
	}
	require.NoError(t, SaveRouteBinding(binding))

	profile.Targets = profile.Targets[:1]
	profile.Targets[0].Channels = []RouteTargetChannel{{ChannelId: 401}}
	require.NoError(t, SaveRouteProfile(profile))

	updated, err := GetRouteBindingById(binding.Id)
	require.NoError(t, err)
	assert.Equal(t, profile.Targets[0].Id, updated.ActiveTargetId, "removed active lines must fall back to a remaining line")
}

func TestSearchRouteTokenScopesReturnsDisplayNamesWithoutKeys(t *testing.T) {
	truncateTables(t)

	user := &User{Username: "route-owner", DisplayName: "Route Owner", Password: "unused-password", Group: "default", Status: 1}
	require.NoError(t, DB.Create(user).Error)
	token := &Token{UserId: user.Id, Name: "primary-key", Key: "secret-key-value", Group: "vip", Status: 1}
	require.NoError(t, DB.Create(token).Error)

	rows, err := SearchRouteTokenScopes("primary", 20)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, token.Id, rows[0].Id)
	assert.Equal(t, "primary-key", rows[0].Name)
	assert.Equal(t, "route-owner", rows[0].Username)
	assert.Equal(t, "vip", rows[0].Group)

	rows, err = SearchRouteTokenScopes("route-owner", 20)
	require.NoError(t, err)
	require.Len(t, rows, 1)

	rows, err = SearchRouteTokenScopes("does-not-exist", 20)
	require.NoError(t, err)
	assert.Empty(t, rows)
}
