package middleware

import (
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"

	"github.com/gin-gonic/gin"
)

// AuthMiddleware 校验 Redis 会话，将用户和当前设备写入请求上下文。
func AuthMiddleware(auth *services.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenString := helper.GetAuthorizationToken(c)
		if tokenString == "" {
			c.Set("auth_rejection", "missing_authorization")
			helper.HandleErrCode(c, constant.AuthInvalidAuthorizationHeader)
			c.Abort()
			return
		}

		userID, sid, code := auth.Authenticate(c.Request.Context(), tokenString)
		if code != constant.SuccessCode {
			switch code {
			case constant.AuthSessionInvalid:
				c.Set("auth_rejection", "revoked_session")
			case constant.AuthAccountBlocked:
				c.Set("auth_rejection", "blocked_user")
			case constant.AuthInvalidToken, constant.AuthInvalidTokenClaims, constant.AuthInvalidTokenType:
				c.Set("auth_rejection", "invalid_token")
			}
			helper.HandleErrCode(c, code)
			c.Abort()
			return
		}

		c.Set("user_id", userID)
		c.Set(constant.AuthContextSessionID, sid)
		ctx := logger.EnrichContext(c.Request.Context(), map[string]any{
			"request_id": helper.GetRequestID(c),
			"user_id":    userID,
		})
		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}
