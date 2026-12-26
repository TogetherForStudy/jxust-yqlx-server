package logger

import (
	"context"
	"fmt"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	tencentcloudclssdkgo "github.com/tencentcloud/tencentcloud-cls-sdk-go"
)

// NewStructuredClsLogging creates a new CLS log with structured fields
func NewStructuredClsLogging(level constant.LogLevel, msg map[string]string) *tencentcloudclssdkgo.Log {
	msg["level"] = string(level)
	return tencentcloudclssdkgo.NewCLSLog(time.Now().Unix(), msg)
}

// mergeContextAndMessage merges context fields and custom message fields
func mergeContextAndMessage(ctx context.Context, msg map[string]any) map[string]string {
	merged := parserCtxToMapStringString(ctx, len(msg))
	for key, value := range msg {
		if str, ok := value.(string); ok {
			merged[key] = str
		} else {
			merged[key] = fmt.Sprint(value)
		}
	}
	return merged
}

// logWithLevel writes structured fields to zap and optionally sends to CLS
func logWithLevel(level constant.LogLevel, merged map[string]string) {
	merged["level"] = string(level)
	fields := make([]any, 0, len(merged)*2)
	for k, v := range merged {
		fields = append(fields, k, v)
	}
	switch level {
	case constant.DebugLevel:
		zlog.Debugw("", fields...)
	case constant.WarnLevel:
		zlog.Warnw("", fields...)
	case constant.ErrorLevel:
		zlog.Errorw("", fields...)
	case constant.FatalLevel:
		mergeAndFatal(merged)
	case constant.PanicLevel:
		mergeAndPanic(merged)
	default:
		zlog.Infow("", fields...)
	}
	if clsEnabled {
		safeSendLog(NewStructuredClsLogging(level, merged))
	}
}

func mergeAndFatal(merged map[string]string) {
	fields := make([]any, 0, len(merged)*2)
	for k, v := range merged {
		fields = append(fields, k, v)
	}
	ShutdownLogger(5 * time.Second)
	zlog.Fatalw("", fields...)
}

func mergeAndPanic(merged map[string]string) {
	fields := make([]any, 0, len(merged)*2)
	for k, v := range merged {
		fields = append(fields, k, v)
	}
	ShutdownLogger(5 * time.Second)
	zlog.Panicw("", fields...)
}

// DebugCtx logs a debug level message with context
func DebugCtx(ctx context.Context, msg map[string]any) {
	merged := mergeContextAndMessage(ctx, msg)
	logWithLevel(constant.DebugLevel, merged)
}

// InfoCtx logs an info level message with context
func InfoCtx(ctx context.Context, msg map[string]any) {
	merged := mergeContextAndMessage(ctx, msg)
	logWithLevel(constant.InfoLevel, merged)
}

// WarnCtx logs a warning level message with context
func WarnCtx(ctx context.Context, msg map[string]any) {
	merged := mergeContextAndMessage(ctx, msg)
	logWithLevel(constant.WarnLevel, merged)
}

// ErrorCtx logs an error level message with context
func ErrorCtx(ctx context.Context, msg map[string]any) {
	merged := mergeContextAndMessage(ctx, msg)
	logWithLevel(constant.ErrorLevel, merged)
}

// FatalCtx logs a fatal level message with context
func FatalCtx(ctx context.Context, msg map[string]any) {
	merged := mergeContextAndMessage(ctx, msg)
	l := NewStructuredClsLogging(constant.FatalLevel, merged)
	safeSendLog(l)
	mergeAndFatal(merged)
}

// PanicCtx logs a panic level message with context
func PanicCtx(ctx context.Context, msg map[string]any) {
	merged := mergeContextAndMessage(ctx, msg)
	l := NewStructuredClsLogging(constant.PanicLevel, merged)
	safeSendLog(l)
	mergeAndPanic(merged)
}

// safeSendLog safely sends log to channel without blocking
func safeSendLog(log *tencentcloudclssdkgo.Log) {
	if !clsEnabled {
		return
	}

	defer func() {
		if r := recover(); r != nil {
			// Channel is closed, ignore
		}
	}()

	select {
	case logChannel <- log:
		// Log sent successfully
	default:
		// Channel is full or closed, log dropped
		zlog.Warnf("Log channel full, log dropped")
	}
}
