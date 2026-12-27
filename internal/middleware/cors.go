package middleware

import (
	"net/http"
	"slices"
	"strings"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"

	"github.com/gin-gonic/gin"
)

// CORS 跨域中间件
func CORS(cfg *config.Config) gin.HandlerFunc {
	return gin.HandlerFunc(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, constant.AdminBrowserAuthPath+"/") {
			c.Writer.Header().Add("Vary", "Origin")
			if allowedAdminOrigin(c.Request, cfg) {
				c.Header("Access-Control-Allow-Origin", c.GetHeader("Origin"))
				c.Header("Access-Control-Allow-Credentials", "true")
			}
		} else {
			c.Header("Access-Control-Allow-Origin", "*")
		}
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, PATCH, HEAD, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, X-Requested-With, Content-Type, Accept, Authorization, Cache-Control, X-File-Name, X-Idempotency-Key, X-Request-ID, mcp-protocol-version")
		c.Header("Access-Control-Expose-Headers", "Content-Length, Access-Control-Allow-Origin, Access-Control-Allow-Headers, Content-Type, X-Idempotency-Replayed, X-Request-ID")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	})
}

func allowedAdminOrigin(r *http.Request, cfg *config.Config) bool {
	if cfg == nil {
		return false
	}
	origin := r.Header.Get("Origin")
	if strings.HasPrefix(origin, "https://") {
		return slices.Contains(cfg.AdminOrigins, origin)
	}
	// 仅开发环境同一回环主机上的 Vite 可以使用 HTTP。
	if cfg.GinMode == gin.ReleaseMode {
		return false
	}
	host, _, _ := strings.Cut(r.Host, ":")
	return (host == "localhost" || host == "127.0.0.1") && origin == "http://"+host+":5180"
}

// 服务器在读取 Cookie 前校验来源和自定义请求头，覆盖同源请求及简单表单请求。
func AdminBrowserAuth(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !allowedAdminOrigin(c.Request, cfg) || c.GetHeader("X-Requested-With") != "XMLHttpRequest" {
			helper.HandleErrCode(c, constant.CommonForbidden)
			c.Abort()
			return
		}
		c.Next()
	}
}

func NoStore() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}
