package logger

import (
	"context"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func GinContextToContext(c *gin.Context) context.Context {
	ctx := c.Request.Context()
	if c.GetBool(constant.LogFieldStripIdentity) || c.GetBool(constant.LogFieldStripQuery) {
		return Private(ctx)
	}
	return ctx
}

func logGin(c *gin.Context, level zapcore.Level, fields map[string]any) {
	if level < zap.WarnLevel && !zlog.Level().Enabled(level) {
		return
	}
	if route := c.FullPath(); route != "" {
		fields["route_template"] = c.Request.Method + " " + route
	} else {
		fields["route_template"] = "unmatched"
	}
	logFields(GinContextToContext(c), level, fields)
}

func DebugGin(c *gin.Context, msg map[string]any) { logGin(c, zap.DebugLevel, msg) }
func InfoGin(c *gin.Context, msg map[string]any)  { logGin(c, zap.InfoLevel, msg) }
func WarnGin(c *gin.Context, msg map[string]any)  { logGin(c, zap.WarnLevel, msg) }
func ErrorGin(c *gin.Context, msg map[string]any) { logGin(c, zap.ErrorLevel, msg) }
func FatalGin(c *gin.Context, msg map[string]any) { logGin(c, zap.FatalLevel, msg) }
func PanicGin(c *gin.Context, msg map[string]any) { logGin(c, zap.PanicLevel, msg) }
