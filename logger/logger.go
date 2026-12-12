package logger

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/gin-gonic/gin"
)

const (
	loggerINFO  = "INFO"
	loggerWarn  = "WARN"
	loggerError = "ERR"
	loggerDebug = "DEBUG"
)

const logSizeCheckInterval = 16

var (
	maxLogDirBytes     int64         = 100 * 1024 * 1024
	logRetentionPeriod time.Duration = 10 * 24 * time.Hour
)

var logCount atomic.Int64
var setupLogLock sync.Mutex
var setupLogWorking bool
var currentLogPath string
var currentLogPathMu sync.RWMutex
var currentLogFile *os.File

func GetCurrentLogPath() string {
	currentLogPathMu.RLock()
	defer currentLogPathMu.RUnlock()
	return currentLogPath
}

func SetupLogger() {
	defer func() {
		setupLogWorking = false
	}()
	if *common.LogDir != "" {
		ok := setupLogLock.TryLock()
		if !ok {
			log.Println("setup log is already working")
			return
		}
		defer func() {
			setupLogLock.Unlock()
		}()
		logDir := *common.LogDir
		if err := os.MkdirAll(logDir, 0755); err != nil {
			log.Fatalf("failed to create log directory: %v", err)
		}

		activeLogPath := GetCurrentLogPath()
		if _, _, err := cleanupLogFiles(logDir, activeLogPath); err != nil {
			log.Printf("failed to clean log directory: %v", err)
		}

		logPath := filepath.Join(
			logDir,
			fmt.Sprintf(
				"oneapi-%s.log",
				time.Now().Format("20060102150405.000000000"),
			),
		)
		fd, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			log.Fatalf("failed to open log file: %v", err)
		}
		currentLogPathMu.Lock()
		oldFile := currentLogFile
		currentLogPath = logPath
		currentLogFile = fd
		currentLogPathMu.Unlock()

		common.LogWriterMu.Lock()
		gin.DefaultWriter = io.MultiWriter(os.Stdout, fd)
		gin.DefaultErrorWriter = io.MultiWriter(os.Stderr, fd)
		if oldFile != nil {
			_ = oldFile.Close()
		}
		common.LogWriterMu.Unlock()

		if _, _, err := cleanupLogFiles(logDir, logPath); err != nil {
			log.Printf("failed to enforce log size limit: %v", err)
		}
	}
}

func isManagedLogFile(name string) bool {
	return strings.HasPrefix(name, "oneapi-") && strings.HasSuffix(name, ".log")
}

// cleanupLogFiles removes logs older than the retention period, then removes
// the oldest managed logs until their total size fits the configured limit.
func cleanupLogFiles(logDir string, activeLogPath string) (int, int64, error) {
	entries, err := os.ReadDir(logDir)
	if err != nil {
		return 0, 0, err
	}

	cutoff := time.Now().Add(-logRetentionPeriod)
	type retainedLog struct {
		path    string
		name    string
		size    int64
		modTime time.Time
	}
	var retained []retainedLog
	var retainedSize int64
	var deletedCount int
	var freedBytes int64

	for _, entry := range entries {
		if entry.IsDir() || !isManagedLogFile(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		fullPath := filepath.Join(logDir, entry.Name())
		if fullPath == activeLogPath {
			retainedSize += info.Size()
			continue
		}
		if info.ModTime().Before(cutoff) {
			if removeErr := os.Remove(fullPath); removeErr == nil {
				deletedCount++
				freedBytes += info.Size()
			}
			continue
		}
		retained = append(retained, retainedLog{
			path:    fullPath,
			name:    entry.Name(),
			size:    info.Size(),
			modTime: info.ModTime(),
		})
		retainedSize += info.Size()
	}

	sort.Slice(retained, func(i, j int) bool {
		if !retained[i].modTime.Equal(retained[j].modTime) {
			return retained[i].modTime.Before(retained[j].modTime)
		}
		return retained[i].name < retained[j].name
	})
	for _, item := range retained {
		if retainedSize <= maxLogDirBytes {
			break
		}
		if err := os.Remove(item.path); err != nil {
			continue
		}
		retainedSize -= item.size
		deletedCount++
		freedBytes += item.size
	}

	return deletedCount, freedBytes, nil
}

func activeLogNeedsRotation() bool {
	currentLogPathMu.RLock()
	logPath := currentLogPath
	currentLogPathMu.RUnlock()
	if logPath == "" {
		return false
	}
	info, err := os.Stat(logPath)
	return err == nil && info.Size() >= maxLogDirBytes
}

func LogInfo(ctx context.Context, msg string) {
	logHelper(ctx, loggerINFO, msg)
}

func LogWarn(ctx context.Context, msg string) {
	logHelper(ctx, loggerWarn, msg)
}

func LogError(ctx context.Context, msg string) {
	logHelper(ctx, loggerError, msg)
}

func LogDebug(ctx context.Context, msg string, args ...any) {
	if common.DebugEnabled {
		if len(args) > 0 {
			msg = fmt.Sprintf(msg, args...)
		}
		logHelper(ctx, loggerDebug, msg)
	}
}

func logHelper(ctx context.Context, level string, msg string) {
	var id any = "SYSTEM"
	if ctx != nil {
		if requestID := ctx.Value(common.RequestIdKey); requestID != nil {
			id = requestID
		}
	}
	now := time.Now()
	common.LogWriterMu.RLock()
	writer := gin.DefaultErrorWriter
	if level == loggerINFO {
		writer = gin.DefaultWriter
	}
	_, _ = fmt.Fprintf(writer, "[%s] %v | %s | %s \n", level, now.Format("2006/01/02 - 15:04:05"), id, msg)
	common.LogWriterMu.RUnlock()
	count := logCount.Add(1)
	if count%logSizeCheckInterval == 0 && !setupLogWorking && activeLogNeedsRotation() {
		setupLogWorking = true
		gopool.Go(func() {
			SetupLogger()
		})
	}
}

func LogQuota(quota int) string {
	// 新逻辑：根据额度展示类型输出
	q := float64(quota)
	switch operation_setting.GetQuotaDisplayType() {
	case operation_setting.QuotaDisplayTypeCNY:
		usd := q / common.QuotaPerUnit
		cny := usd * operation_setting.USDExchangeRate
		return fmt.Sprintf("¥%.6f 额度", cny)
	case operation_setting.QuotaDisplayTypeCustom:
		usd := q / common.QuotaPerUnit
		rate := operation_setting.GetGeneralSetting().CustomCurrencyExchangeRate
		symbol := operation_setting.GetGeneralSetting().CustomCurrencySymbol
		if symbol == "" {
			symbol = "¤"
		}
		if rate <= 0 {
			rate = 1
		}
		v := usd * rate
		return fmt.Sprintf("%s%.6f 额度", symbol, v)
	case operation_setting.QuotaDisplayTypeTokens:
		return fmt.Sprintf("%d 点额度", quota)
	default: // USD
		return fmt.Sprintf("＄%.6f 额度", q/common.QuotaPerUnit)
	}
}

func FormatQuota(quota int) string {
	q := float64(quota)
	switch operation_setting.GetQuotaDisplayType() {
	case operation_setting.QuotaDisplayTypeCNY:
		usd := q / common.QuotaPerUnit
		cny := usd * operation_setting.USDExchangeRate
		return fmt.Sprintf("¥%.6f", cny)
	case operation_setting.QuotaDisplayTypeCustom:
		usd := q / common.QuotaPerUnit
		rate := operation_setting.GetGeneralSetting().CustomCurrencyExchangeRate
		symbol := operation_setting.GetGeneralSetting().CustomCurrencySymbol
		if symbol == "" {
			symbol = "¤"
		}
		if rate <= 0 {
			rate = 1
		}
		v := usd * rate
		return fmt.Sprintf("%s%.6f", symbol, v)
	case operation_setting.QuotaDisplayTypeTokens:
		return fmt.Sprintf("%d", quota)
	default:
		return fmt.Sprintf("＄%.6f", q/common.QuotaPerUnit)
	}
}

// LogJson 仅供测试使用 only for test
func LogJson(ctx context.Context, msg string, obj any) {
	if !common.DebugEnabled {
		return
	}
	jsonStr, err := common.Marshal(obj)
	if err != nil {
		LogError(ctx, fmt.Sprintf("json marshal failed: %s", err.Error()))
		return
	}
	LogDebug(ctx, "%s | %s", msg, jsonStr)
}
