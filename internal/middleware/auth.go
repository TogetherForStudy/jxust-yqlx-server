package middleware

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"

	"github.com/gin-gonic/gin"
	rediscache "github.com/redis/go-redis/v9"
)

// AuthMiddleware JWT认证中间件
func AuthMiddleware(cfg *config.Config, ca cache.Cache) gin.HandlerFunc {
	return func(c *gin.Context) {
		if ca == nil {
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

		claims, err := utils.ParseToken(tokenString, cfg.JWTSecret)
		if err != nil {
			logAuthRejected(c, "invalid_token", 0, "")
			helper.HandleErrCode(c, constant.AuthInvalidToken)
			c.Abort()
			return
		}
		if claims.TokenType != constant.AuthTokenTypeAccess {
			logAuthRejected(c, "invalid_token_type", claims.UserID, claims.SID)
			helper.HandleErrCode(c, constant.AuthInvalidTokenType)
			c.Abort()
			return
		}
		if claims.UserID == 0 || claims.SID == "" || claims.JTI == "" || claims.IssuedAt == nil {
			logAuthRejected(c, "invalid_claims", claims.UserID, claims.SID)
			helper.HandleErrCode(c, constant.AuthInvalidTokenClaims)
			c.Abort()
			return
		}

		// 三项状态仍逐请求检查，合并到一次 Redis 往返。最后一个 GET 允许键不存在。
		reqCtx := c.Request.Context()
		pipe := ca.Pipeline()
		blocked := pipe.Exists(reqCtx, fmt.Sprintf(constant.AuthBlockedKeyFormat, claims.UserID))
		revokedSession := pipe.Exists(reqCtx, fmt.Sprintf(constant.AuthRevokedSessionKeyFormat, claims.SID))
		revokedAt := pipe.Get(reqCtx, fmt.Sprintf(constant.AuthRevokedBeforeKeyFormat, claims.UserID))
		if _, err := pipe.Exec(reqCtx); err != nil && !errors.Is(err, rediscache.Nil) {
			helper.HandleErrCode(c, constant.AuthStateReadFailed)
			c.Abort()
			return
		}
		if blocked.Val() > 0 {
			logAuthRejected(c, "blocked_user", claims.UserID, claims.SID)
			helper.HandleErrCode(c, constant.AuthAccountBlocked)
			c.Abort()
			return
		}

		if revokedSession.Val() > 0 {
			logAuthRejected(c, "revoked_session", claims.UserID, claims.SID)
			helper.HandleErrCode(c, constant.AuthSessionInvalid)
			c.Abort()
			return
		}

		if revokedBeforeStr := revokedAt.Val(); revokedBeforeStr != "" {
			revokedBefore, parseErr := strconv.ParseInt(revokedBeforeStr, 10, 64)
			if parseErr != nil {
				helper.HandleErrCode(c, constant.AuthStateParseFailed)
				c.Abort()
				return
			}
			if claims.IssuedAt.Unix() <= revokedBefore {
				logAuthRejected(c, "revoked_before", claims.UserID, claims.SID)
				helper.HandleErrCode(c, constant.AuthSessionInvalid)
				c.Abort()
				return
			}
		}

		c.Set("user_id", claims.UserID)
		c.Set(constant.AuthContextSessionID, claims.SID)
		c.Set(constant.AuthContextTokenJTI, claims.JTI)
		c.Set(constant.AuthContextTokenIAT, claims.IssuedAt.Unix())

		ctx := logger.EnrichContext(c.Request.Context(), map[string]any{
			"request_id": helper.GetRequestID(c),
			"user_id":    claims.UserID,
		})
		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}

func logAuthRejected(c *gin.Context, reasonCode string, userID uint, sid string) {
	fields := map[string]any{
		"action":      "auth_request_rejected",
		"message":     "request rejected by auth middleware",
		"reason_code": reasonCode,
	}
	if userID > 0 {
		fields["user_id"] = userID
	}
	if sid != "" {
		fields["sid"] = sid
	}
	logger.WarnGin(c, fields)
}
