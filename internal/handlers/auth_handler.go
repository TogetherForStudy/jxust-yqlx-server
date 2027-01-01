package handlers

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"

	"github.com/gin-gonic/gin"
)

type AuthHandler struct {
	authService *services.AuthService
}

func NewAuthHandler(authService *services.AuthService) *AuthHandler {
	return &AuthHandler{authService: authService}
}

// WechatLogin 微信小程序登录
func (h *AuthHandler) WechatLogin(c *gin.Context) {
	var req request.WechatLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.HandleError(c, apperr.Wrap(constant.CommonBadRequest, err))
		return
	}

	result, err := h.authService.WechatLogin(c.Request.Context(), req.Code, c.Request.UserAgent())
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	c.Set("user_id", result.UserInfo.ID)
	helper.SuccessResponse(c, result)
}

// MockWechatLogin 模拟微信小程序登录 - 仅用于测试
func (h *AuthHandler) MockWechatLogin(c *gin.Context) {
	var req request.MockWechatLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.HandleError(c, apperr.Wrap(constant.CommonBadRequest, err))
		return
	}

	result, err := h.authService.MockWechatLogin(c.Request.Context(), req.TestUser, c.Request.UserAgent())
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	c.Set("user_id", result.UserInfo.ID)
	helper.SuccessResponse(c, result)
}

// AdminLogin 管理界面手机号密码登录
func (h *AuthHandler) AdminLogin(c *gin.Context) {
	h.adminLogin(c, false)
}

func (h *AuthHandler) BrowserLogin(c *gin.Context) {
	h.adminLogin(c, true)
}

func (h *AuthHandler) adminLogin(c *gin.Context, browser bool) {
	ctx := c.Request.Context()
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, constant.AdminLoginBodyLimit)
	var req request.AdminLoginRequest
	bindErr := c.ShouldBindJSON(&req)
	if bindErr != nil {
		req.Phone = "" // 参数错误只计入 IP 额度。
	}
	attempt, err := h.authService.BeginAdminLogin(ctx, c.ClientIP(), req.Phone)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	if attempt.RetryAfter > 0 {
		c.Header("Retry-After", strconv.FormatInt(attempt.RetryAfter, 10))
		c.Set("auth_rejection", attempt.LimitedBy)
		logger.WarnGin(c, map[string]any{
			"action": "auth_admin_login_limited", "reason_code": attempt.LimitedBy,
			"http_status": http.StatusTooManyRequests, "biz_code": int(constant.AuthAdminLoginLimited),
		})
		helper.HandleErrCode(c, constant.AuthAdminLoginLimited)
		return
	}
	if bindErr != nil {
		helper.HandleError(c, apperr.Wrap(constant.CommonBadRequest, bindErr))
		return
	}

	result, err := h.authService.AdminLogin(ctx, req.Phone, req.Password, c.Request.UserAgent())
	attempt.Finish(ctx, err)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	if browser {
		browserLoginResponse(c, result)
		return
	}
	helper.SuccessResponse(c, result)
}

func setBrowserRefreshCookie(c *gin.Context, token string, expiresAt int64) {
	cookie := &http.Cookie{
		Name: constant.AdminRefreshCookie, Value: token, Path: constant.AdminBrowserAuthPath,
		HttpOnly: true, Expires: time.Unix(expiresAt, 0).UTC(), SameSite: http.SameSiteStrictMode,
	}
	// 管理网页和 API 分属两个站点。只有本机联调的 HTTP 来源可以使用非 Secure Cookie。
	if strings.HasPrefix(c.GetHeader("Origin"), "https://") {
		cookie.Secure = true
		cookie.SameSite = http.SameSiteNoneMode
		cookie.Partitioned = true
	}
	if token == "" {
		cookie.MaxAge = -1
	}
	http.SetCookie(c.Writer, cookie)
}

func browserLoginResponse(c *gin.Context, result *response.WechatLoginResponse) {
	setBrowserRefreshCookie(c, result.RefreshToken, result.RefreshTokenExpiresAt)
	helper.SuccessResponse(c, response.AdminBrowserLoginResponse{
		CanViewLogs:          result.CanViewLogs,
		CanViewTrails:        result.CanViewTrails,
		Token:                result.Token,
		AccessTokenExpiresAt: result.AccessTokenExpiresAt,
		UserInfo:             result.UserInfo,
	})
}

func (h *AuthHandler) BrowserRefresh(c *gin.Context) {
	token, err := c.Cookie(constant.AdminRefreshCookie)
	if err != nil || token == "" {
		helper.HandleErrCode(c, constant.AuthRefreshTokenSessionNotFound)
		return
	}
	result, err := h.authService.RefreshToken(c.Request.Context(), token, c.Request.UserAgent())
	if err != nil {
		appErr := apperr.FromError(err)
		// 其他标签页可能已轮换了 Cookie，迟到的旧请求不能清空新凭据。
		if appErr.HTTPStatus == http.StatusUnauthorized && appErr.Code != constant.AuthRefreshTokenExpired {
			setBrowserRefreshCookie(c, "", 0)
		}
		helper.HandleError(c, err)
		return
	}
	browserLoginResponse(c, result)
}

func (h *AuthHandler) RefreshToken(c *gin.Context) {
	var req request.RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.HandleError(c, apperr.Wrap(constant.CommonBadRequest, err))
		return
	}

	result, err := h.authService.RefreshToken(c.Request.Context(), req.RefreshToken, c.Request.UserAgent())
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	c.Set("user_id", result.UserInfo.ID)
	helper.SuccessResponse(c, result)
}

func (h *AuthHandler) Logout(c *gin.Context) {
	h.logout(c, false)
}

func (h *AuthHandler) BrowserLogout(c *gin.Context) {
	h.logout(c, true)
}

func (h *AuthHandler) logout(c *gin.Context, browser bool) {
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	sid := helper.GetAuthSessionID(c)
	if err := h.authService.Logout(c.Request.Context(), userID, sid); err != nil {
		helper.HandleError(c, err)
		return
	}

	if browser {
		setBrowserRefreshCookie(c, "", 0)
	}
	helper.SuccessResponse(c, gin.H{"message": "退出成功"})
}

func (h *AuthHandler) LogoutAll(c *gin.Context) {
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	deleted, err := h.authService.LogoutAll(c.Request.Context(), userID)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, gin.H{"message": "已退出全部设备", "deleted_session_count": deleted})
}

// GetUserSessions 获取用户会话列表
func (h *AuthHandler) GetUserSessions(c *gin.Context) {
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	currentSID := helper.GetAuthSessionID(c)
	sessions, err := h.authService.GetUserSessions(c.Request.Context(), userID, currentSID)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, gin.H{
		"sessions": sessions,
		"total":    len(sessions),
	})
}

// LogoutSession 退出指定会话
func (h *AuthHandler) LogoutSession(c *gin.Context) {
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	targetSID := c.Param("sid")
	if targetSID == "" {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}

	if err := h.authService.Logout(c.Request.Context(), userID, targetSID); err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, gin.H{"message": "已退出该设备"})
}

// GetProfile 获取用户资料
func (h *AuthHandler) GetProfile(c *gin.Context) {
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	user, err := h.authService.GetUserByID(c.Request.Context(), userID)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	// 路由上的 RequirePermission 已经读取了当前请求的角色快照。
	helper.SuccessResponse(c, response.NewUserProfile(*user, c.GetStringSlice("user_roles")))
}

// UpdateProfile 更新用户资料
func (h *AuthHandler) UpdateProfile(c *gin.Context) {
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	var req request.UpdateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.HandleError(c, apperr.Wrap(constant.CommonBadRequest, err))
		return
	}

	updates := make(map[string]any)
	if req.Nickname != nil {
		updates["nickname"] = *req.Nickname
	}
	if req.Avatar != nil {
		updates["avatar"] = *req.Avatar
	}
	if req.Phone != nil {
		updates["phone"] = *req.Phone
	}
	if req.StudentID != nil {
		updates["student_id"] = *req.StudentID
	}
	if req.RealName != nil {
		updates["real_name"] = *req.RealName
	}
	if req.College != nil {
		updates["college"] = *req.College
	}
	if req.Major != nil {
		updates["major"] = *req.Major
	}
	if req.ClassID != nil {
		updates["class_id"] = *req.ClassID
	}

	if err := h.authService.UpdateUserProfile(c.Request.Context(), userID, updates); err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, gin.H{"message": "更新成功"})
}

func (h *AuthHandler) KickUser(c *gin.Context) {
	targetUserID, err := parsePathUserID(c)
	if err != nil {
		helper.HandleError(c, apperr.Wrap(constant.CommonBadRequest, err))
		return
	}

	operatorUserID := helper.GetUserID(c)
	deleted, err := h.authService.KickUser(c.Request.Context(), operatorUserID, targetUserID)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, gin.H{"message": "用户已踢下线", "deleted_session_count": deleted})
}

func (h *AuthHandler) BanUser(c *gin.Context) {
	targetUserID, err := parsePathUserID(c)
	if err != nil {
		helper.HandleError(c, apperr.Wrap(constant.CommonBadRequest, err))
		return
	}

	var req request.BanUserRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		helper.HandleError(c, apperr.Wrap(constant.CommonBadRequest, err))
		return
	}

	operatorUserID := helper.GetUserID(c)
	deleted, err := h.authService.BanUser(c.Request.Context(), operatorUserID, targetUserID, req.DurationSeconds, req.Reason)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, gin.H{"message": "封禁成功", "deleted_session_count": deleted})
}

func (h *AuthHandler) UnbanUser(c *gin.Context) {
	targetUserID, err := parsePathUserID(c)
	if err != nil {
		helper.HandleError(c, apperr.Wrap(constant.CommonBadRequest, err))
		return
	}

	operatorUserID := helper.GetUserID(c)
	if err := h.authService.UnbanUser(c.Request.Context(), operatorUserID, targetUserID); err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, gin.H{"message": "解封成功"})
}

func (h *AuthHandler) GetUserDetail(c *gin.Context) {
	targetUserID, err := parsePathUserID(c)
	if err != nil {
		helper.HandleError(c, apperr.Wrap(constant.CommonBadRequest, err))
		return
	}

	result, err := h.authService.GetUserAuthDetail(c.Request.Context(), targetUserID)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, result)
}

func (h *AuthHandler) SetAdminLoginCredentials(c *gin.Context) {
	targetUserID, err := parsePathUserID(c)
	if err != nil {
		helper.HandleError(c, apperr.Wrap(constant.CommonBadRequest, err))
		return
	}

	operatorUserID := helper.GetUserID(c)
	if operatorUserID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	var req request.AdminLoginCredentialsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.HandleError(c, apperr.Wrap(constant.CommonBadRequest, err))
		return
	}

	if err := h.authService.SetAdminLoginCredentials(c.Request.Context(), operatorUserID, targetUserID, req.Phone, req.Password); err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, gin.H{"message": "后台登录凭据更新成功"})
}

func (h *AuthHandler) AdminLogoutSession(c *gin.Context) {
	targetUserID, err := parsePathUserID(c)
	if err != nil {
		helper.HandleError(c, apperr.Wrap(constant.CommonBadRequest, err))
		return
	}

	targetSID := c.Param("sid")
	if targetSID == "" {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}

	if err := h.authService.Logout(c.Request.Context(), targetUserID, targetSID); err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, gin.H{"message": "已退出该设备"})
}

func parsePathUserID(c *gin.Context) (uint, error) {
	userID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		return 0, errors.New("无效的用户ID")
	}
	return uint(userID), nil
}
