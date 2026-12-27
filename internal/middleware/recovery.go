package middleware

import (
	"fmt"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"

	"github.com/gin-gonic/gin"
)

func RecoveryJSON() gin.HandlerFunc {
	handle := func(c *gin.Context, recovered any) {
		logger.ErrorGin(c, map[string]any{
			"action":  "panic_recovered",
			"message": "request panicked",
			"panic":   fmt.Sprintf("%v", recovered),
		})
		helper.HandleErrCode(c, constant.CommonRequestPanicked)
		c.Abort()
	}
	standard := gin.CustomRecovery(handle)
	// Gin 的默认 recovery 在调试模式下会将整个请求头和 URL 写到 stderr。
	private := gin.CustomRecoveryWithWriter(nil, handle)
	return func(c *gin.Context) {
		if c.GetBool(constant.LogFieldStripIdentity) || c.GetBool(constant.LogFieldStripQuery) ||
			c.GetHeader("Cookie") != "" || c.GetHeader("Authorization") != "" {
			private(c)
			return
		}
		standard(c)
	}
}
