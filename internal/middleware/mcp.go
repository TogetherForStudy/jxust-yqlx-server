package middleware

import (
	"fmt"
	"net"
	"strings"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/mcpctx"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"

	"github.com/gin-gonic/gin"
)

// MCPHostGuard 在配置了 MCP_HOST 时把协议入口和业务 API 按 Host 拆开：
// MCP 域名只提供 /api/mcp（以及 /health），业务域名不再暴露 /api/mcp。
func MCPHostGuard(cfg *config.Config) gin.HandlerFunc {
	mcpHost := ""
	if cfg != nil {
		mcpHost = NormalizeRequestHost(cfg.MCPHost)
	}
	return func(c *gin.Context) {
		if mcpHost == "" {
			c.Next()
			return
		}

		reqHost := NormalizeRequestHost(c.Request.Host)
		mcpPath := IsMCPProtocolPath(c.Request.URL.Path)

		if reqHost == mcpHost {
			if mcpPath || c.Request.URL.Path == "/health" {
				c.Next()
				return
			}
			helper.HandleErrCode(c, constant.CommonRouteNotFound)
			c.Abort()
			return
		}

		if mcpPath {
			helper.HandleErrCode(c, constant.CommonRouteNotFound)
			c.Abort()
			return
		}
		c.Next()
	}
}

func MCPAuthMiddleware(cfg *config.Config, tokens *services.MCPTokenService, ca cache.Cache) gin.HandlerFunc {
	return func(c *gin.Context) {
		if tokens == nil {
			helper.HandleErrCode(c, constant.AuthCacheUnavailable)
			c.Abort()
			return
		}

		tokenString := helper.GetAuthorizationToken(c)
		if tokenString == "" {
			logAuthRejected(c, "missing_authorization", 0, "")
			helper.HandleErrCode(c, constant.AuthInvalidAuthorizationHeader)
			c.Abort()
			return
		}

		// 仅支持标准的 sk- 风格 API Key（基于 SHA256 哈希校验）
		if !strings.HasPrefix(tokenString, "sk-") {
			logAuthRejected(c, "invalid_token_format", 0, "")
			helper.HandleErrCode(c, constant.MCPTokenInvalid)
			c.Abort()
			return
		}

		record, err := tokens.VerifyAndLookup(c.Request.Context(), tokenString)
		if err != nil {
			logAuthRejected(c, "invalid_mcp_api_key", 0, "")
			helper.HandleErrCode(c, constant.MCPTokenInvalid)
			c.Abort()
			return
		}

		userID := record.UserID
		tokenID := record.TokenID

		if ca != nil {
			blocked, err := ca.Exists(c.Request.Context(), fmt.Sprintf(constant.AuthBlockedKeyFormat, userID))
			if err != nil {
				helper.HandleErrCode(c, constant.AuthStateReadFailed)
				c.Abort()
				return
			}
			if blocked {
				logAuthRejected(c, "blocked_user", userID, tokenID)
				helper.HandleErrCode(c, constant.AuthAccountBlocked)
				c.Abort()
				return
			}
		}

		c.Set("user_id", userID)
		c.Set(constant.AuthContextTokenJTI, tokenID)
		ctx := mcpctx.WithUserID(c.Request.Context(), userID)
		ctx = logger.EnrichContext(ctx, map[string]any{
			"mcp_user_id":  userID,
			"mcp_token_id": tokenID,
			"request_id":   helper.GetRequestID(c),
		})
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

func NormalizeRequestHost(host string) string {
	host = strings.TrimSpace(host)
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return ""
	}
	if parsed, _, err := net.SplitHostPort(host); err == nil {
		host = parsed
	}
	return strings.ToLower(host)
}

func IsMCPProtocolPath(path string) bool {
	return path == constant.MCPProtocolPath || strings.HasPrefix(path, constant.MCPProtocolPath+"/")
}
