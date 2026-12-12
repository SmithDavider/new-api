package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func TestGetEnabledKeyByAffinityUsesFingerprintWhenKeysReordered(t *testing.T) {
	keys := []string{"sk-first", "sk-second", "sk-third"}
	channel := &Channel{
		Id:  1,
		Key: "sk-first\nsk-second\nsk-third",
		ChannelInfo: ChannelInfo{
			IsMultiKey:   true,
			MultiKeySize: len(keys),
		},
	}

	key, index, ok := channel.GetEnabledKeyByAffinity(0, channelKeyAffinityFingerprint("sk-third"))
	require.True(t, ok)
	require.Equal(t, "sk-third", key)
	require.Equal(t, 2, index)
}

func TestGetEnabledKeyByAffinityRejectsDisabledOrStaleKey(t *testing.T) {
	channel := &Channel{
		Id:  2,
		Key: "sk-first\nsk-second",
		ChannelInfo: ChannelInfo{
			IsMultiKey:   true,
			MultiKeySize: 2,
			MultiKeyStatusList: map[int]int{
				1: common.ChannelStatusAutoDisabled,
			},
		},
	}

	_, _, ok := channel.GetEnabledKeyByAffinity(1, channelKeyAffinityFingerprint("sk-second"))
	require.False(t, ok)

	_, _, ok = channel.GetEnabledKeyByAffinity(0, channelKeyAffinityFingerprint("sk-missing"))
	require.False(t, ok)
}

func TestGetEnabledKeyByAffinitySingleKeyChannel(t *testing.T) {
	channel := &Channel{Key: "sk-only"}

	key, index, ok := channel.GetEnabledKeyByAffinity(99, "stale")
	require.True(t, ok)
	require.Equal(t, "sk-only", key)
	require.Equal(t, 0, index)
}
