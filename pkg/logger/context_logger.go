package logger

import (
	"context"
	"fmt"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/metrics"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Only server-defined dimensions are eligible for structured console output.
// The longer-lived issue archive has a narrower, typed set of fields.
func logFields(ctx context.Context, level zapcore.Level, msg map[string]any) {
	if level < zap.WarnLevel && !zlog.Level().Enabled(level) {
		return
	}
	private := ctx.Value(ctxPrivate) == true
	action, _ := msg["action"].(string)
	fields := make([]any, 0, 2*len(msg)+4)
	issue := metrics.Issue{Action: action}
	if !private {
		if id := utils.GetRequestID(ctx); len(id) == 36 && uuid.Validate(id) == nil {
			fields = append(fields, "request_id", id)
			issue.RequestID = id
		}
		if uid, ok := ctx.Value(ctxUser).(uint); ok && msg["user_id"] == nil && level == zap.DebugLevel {
			fields = append(fields, "user_id", uid)
		}
	}
	for k, v := range msg {
		switch k {
		case "route_template":
			issue.Route, _ = v.(string)
		case "reason_code":
			issue.Reason, _ = v.(string)
		case "error":
			issue.Reason = ErrorKind(fmt.Sprint(v))
			v = issue.Reason
		case "http_status":
			issue.Status, _ = v.(int)
		case "biz_code":
			issue.Code, _ = v.(int)
		case "latency_ms":
			issue.LatencyMS, _ = v.(int64)
		case "trace":
			issue.Trace, _ = v.(string)
		case "action", "result_count", "cache_hit", "response_size":
		default:
			if private {
				continue
			}
			switch k {
			case "message", "user_id", "operator_user_id", "target_user_id", "project_id",
				"worker_name", "batch_id", "task_type", "backoff_secs", "retry_count",
				"event", "stage", "status", "success", "mcp_tool":
			default:
				continue
			}
		}
		fields = append(fields, k, fmt.Sprint(v))
	}
	if level >= zap.WarnLevel && action != "" {
		first := metrics.Default.Example(issue)
		if !first && level <= zap.ErrorLevel && !DebugEnabled() {
			return
		}
	}
	zlog.Logw(level, action, fields...)
}

func DebugCtx(ctx context.Context, msg map[string]any) { logFields(ctx, zap.DebugLevel, msg) }
func InfoCtx(ctx context.Context, msg map[string]any)  { logFields(ctx, zap.InfoLevel, msg) }
func WarnCtx(ctx context.Context, msg map[string]any)  { logFields(ctx, zap.WarnLevel, msg) }
func ErrorCtx(ctx context.Context, msg map[string]any) { logFields(ctx, zap.ErrorLevel, msg) }
func FatalCtx(ctx context.Context, msg map[string]any) { logFields(ctx, zap.FatalLevel, msg) }
func PanicCtx(ctx context.Context, msg map[string]any) { logFields(ctx, zap.PanicLevel, msg) }
