package logger

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCleanupLogFilesAppliesRetentionAndSizeLimits(t *testing.T) {
	logDir := t.TempDir()
	originalLimit := maxLogDirBytes
	t.Cleanup(func() {
		maxLogDirBytes = originalLimit
	})
	maxLogDirBytes = 100

	now := time.Now()
	createLog := func(name string, size int, modifiedAt time.Time) {
		t.Helper()
		path := filepath.Join(logDir, name)
		require.NoError(t, os.WriteFile(path, make([]byte, size), 0644))
		require.NoError(t, os.Chtimes(path, modifiedAt, modifiedAt))
	}

	createLog("oneapi-expired.log", 10, now.Add(-11*24*time.Hour))
	createLog("oneapi-older.log", 40, now.Add(-2*24*time.Hour))
	createLog("oneapi-newer.log", 40, now.Add(-24*time.Hour))
	activePath := filepath.Join(logDir, "oneapi-active.log")
	createLog("oneapi-active.log", 50, now)
	createLog("ignored.txt", 100, now.Add(-30*24*time.Hour))

	deletedCount, freedBytes, err := cleanupLogFiles(logDir, activePath)

	require.NoError(t, err)
	assert.Equal(t, 2, deletedCount)
	assert.Equal(t, int64(50), freedBytes)

	for _, name := range []string{"oneapi-expired.log", "oneapi-older.log"} {
		_, err := os.Stat(filepath.Join(logDir, name))
		assert.True(t, os.IsNotExist(err), "%s should be removed", name)
	}
	for _, name := range []string{"oneapi-newer.log", "oneapi-active.log", "ignored.txt"} {
		_, err := os.Stat(filepath.Join(logDir, name))
		assert.NoError(t, err, "%s should be retained", name)
	}
}
