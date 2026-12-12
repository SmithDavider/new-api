package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCheckDangerousCommandsSafePubKeyWithCJKPrefix(t *testing.T) {
	text := "先看 cat ~/.ssh/id_rsa.pub 的内容"
	matched, patterns, sanitized := CheckDangerousCommands(text)
	require.False(t, matched, "public key (.pub) must not be redacted")
	require.Empty(t, patterns)
	require.Equal(t, text, sanitized)
}

func TestCheckDangerousCommandsRedactsPrivateKeyWithCJKPrefix(t *testing.T) {
	matched, patterns, sanitized := CheckDangerousCommands("先看 cat ~/.ssh/id_rsa 的内容")
	require.True(t, matched)
	require.Contains(t, patterns, "cat ~/.ssh/id_rsa")
	require.Equal(t, "先看 [REDACTED] 的内容", sanitized)
}
