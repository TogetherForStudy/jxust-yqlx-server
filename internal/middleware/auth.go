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
			logAuthRejected(c, "missing_authorization", 0, "")
			helper.HandleErrCode(c, constant.AuthInvalidAuthorizationHeader)
			c.Abort()
			return
		}

		userID, sid, code := auth.Authenticate(c.Request.Context(), tokenString)
		if code != constant.SuccessCode {
			switch code {
			case constant.AuthSessionInvalid:
				logAuthRejected(c, "revoked_session", userID, sid)
			case constant.AuthAccountBlocked:
				logAuthRejected(c, "blocked_user", userID, sid)
			case constant.AuthInvalidToken, constant.AuthInvalidTokenClaims, constant.AuthInvalidTokenType:
				logAuthRejected(c, "invalid_token", 0, "")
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
