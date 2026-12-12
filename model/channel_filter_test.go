package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFilterChannelsByRequestPathAndModelHonorsRouteScope(t *testing.T) {
	channels := []int{1, 2, 3, 4}

	filtered := filterChannelsByRequestPathAndModel(channels, "", "gpt-5", map[int]struct{}{1: {}, 2: {}, 3: {}}, map[int]struct{}{2: {}})
	assert.Equal(t, []int{1, 3}, filtered)

	filtered = filterChannelsByRequestPathAndModel(channels, "", "gpt-5", nil, map[int]struct{}{2: {}})
	assert.Equal(t, []int{1, 3, 4}, filtered)

	filtered = filterChannelsByRequestPathAndModel(channels, "", "gpt-5", map[int]struct{}{9: {}}, nil)
	assert.Empty(t, filtered)

	filtered = filterChannelsByRequestPathAndModel(channels, "", "gpt-5", nil, nil)
	assert.Equal(t, channels, filtered, "without a route scope the original candidate list must be unchanged")
}

func TestFilterAbilitiesByRequestPathAndModelHonorsRouteScope(t *testing.T) {
	abilities := []Ability{
		{ChannelId: 1, Model: "gpt-5"},
		{ChannelId: 2, Model: "gpt-5"},
		{ChannelId: 3, Model: "gpt-5"},
	}

	filtered := filterAbilitiesByRequestPathAndModel(abilities, "", "gpt-5", map[int]struct{}{1: {}, 2: {}}, map[int]struct{}{2: {}})
	assert.Len(t, filtered, 1)
	assert.Equal(t, 1, filtered[0].ChannelId)

	filtered = filterAbilitiesByRequestPathAndModel(abilities, "", "gpt-5", nil, nil)
	assert.Equal(t, abilities, filtered)
}
