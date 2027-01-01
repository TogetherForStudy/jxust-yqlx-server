package middleware

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/gin-gonic/gin"
)

func RecoveryJSON() gin.HandlerFunc {
	// Save only code locations, without panic arguments, headers or request bodies.
	return gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, _ any) {
		var pcs [12]uintptr
		n := runtime.Callers(2, pcs[:])
		frames := runtime.CallersFrames(pcs[:n])
		var trace strings.Builder
		for {
			frame, more := frames.Next()
			fmt.Fprintf(&trace, "%s:%d ", filepath.Base(frame.File), frame.Line)
			if !more {
				break
			}
		}
		c.Set("panic_trace", trace.String())
		helper.HandleErrCode(c, constant.CommonRequestPanicked)
		c.Abort()
	})
}
