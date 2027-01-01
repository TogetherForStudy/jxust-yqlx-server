package services

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"

	json "github.com/bytedance/sonic"
	"gorm.io/gorm"
)

var backofficeRoleTags = []string{constant.RoleTagAdmin, constant.RoleTagOperator}

type AuthService struct {
	db        *gorm.DB
	cfg       *config.Config
	rbac      *RBACService
	cache     cache.Cache
	mcpTokens *MCPTokenService
}

func NewAuthService(db *gorm.DB, cfg *config.Config, rbac *RBACService, ca cache.Cache) *AuthService {
	return &AuthService{
		db:    db,
		cfg:   cfg,
		rbac:  rbac,
		cache: ca,
	}
}

func (s *AuthService) SetMCPTokenService(tokens *MCPTokenService) {
	if s == nil {
		return
	}
	s.mcpTokens = tokens
}

func (s *AuthService) revokeMCPTokens(ctx context.Context, userID uint) error {
	if s == nil || s.mcpTokens == nil {
		return nil
	}
	if _, err := s.mcpTokens.RevokeAll(ctx, userID); err != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("撤销 MCP Token 失败: %w", err))
	}
	return nil
}

// AdminLogin 后台手机号密码登录
func (s *AuthService) AdminLogin(ctx context.Context, phone, password, userAgent string) (*response.WechatLoginResponse, error) {
	phone = normalizePhone(phone)

	user, err := s.findAdminUserByPhone(ctx, phone)
	if err != nil {
		if appErr, ok := apperr.As(err); ok && appErr.Code == constant.AuthAdminLoginFailed {
			logger.WarnCtx(ctx, map[string]any{
				"action":  "auth_admin_login_failed",
				"message": "admin login rejected",
				"phone":   phone,
			})
			return nil, err
		}
		return nil, err
	}

	if user.Password == "" || !utils.CheckPassword(password, user.Password) {
		logger.WarnCtx(ctx, map[string]any{
			"action":  "auth_admin_login_failed",
			"message": "admin login password mismatch",
			"phone":   phone,
			"user_id": user.ID,
		})
		return nil, apperr.New(constant.AuthAdminLoginFailed)
	}

	return s.completeLoginWithAction(ctx, user, userAgent, "auth_admin_login_success")
}

// WechatLogin 微信小程序登录
func (s *AuthService) WechatLogin(ctx context.Context, code, userAgent string) (*response.WechatLoginResponse, error) {
	session, err := s.getWechatSession(ctx, code)
	if err != nil {
		logger.WarnCtx(ctx, map[string]any{
			"action":  "auth_login_failed",
			"message": "wechat session request failed",
			"error":   err.Error(),
		})
		return nil, err
	}

	if session.ErrCode != 0 {
		err := apperr.Wrap(constant.AuthWechatLoginFailed, fmt.Errorf("wechat errcode=%d errmsg=%s", session.ErrCode, session.ErrMsg))
		logger.WarnCtx(ctx, map[string]any{
			"action":  "auth_login_failed",
			"message": "wechat session returned error",
			"error":   err.Error(),
		})
		return nil, err
	}

	var user models.User
	err = s.db.WithContext(ctx).Where("open_id = ?", session.OpenID).First(&user).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			user = models.User{
				OpenID:    session.OpenID,
				UnionID:   session.UnionID,
				Status:    models.UserStatusNormal,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			}
			if err := s.db.WithContext(ctx).Create(&user).Error; err != nil {
				logger.ErrorCtx(ctx, map[string]any{
					"action":  "auth_login_failed",
					"message": "failed to create user during wechat login",
					"error":   err.Error(),
				})
				return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("创建用户失败: %w", err))
			}
		} else {
			logger.ErrorCtx(ctx, map[string]any{
				"action":  "auth_login_failed",
				"message": "failed to query user during wechat login",
				"error":   err.Error(),
			})
			return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询用户失败: %w", err))
		}
	}

	return s.completeLogin(ctx, &user, userAgent)
}

func (s *AuthService) completeLogin(ctx context.Context, user *models.User, userAgent string) (*response.WechatLoginResponse, error) {
	return s.completeLoginWithAction(ctx, user, userAgent, "auth_login_success")
}

func (s *AuthService) completeLoginWithAction(ctx context.Context, user *models.User, userAgent, action string) (*response.WechatLoginResponse, error) {
	if err := s.ensureDefaultRole(ctx, user.ID); err != nil {
		logger.ErrorCtx(ctx, map[string]any{
			"action":  action,
			"message": "failed to sync default role",
			"user_id": user.ID,
			"error":   err.Error(),
		})
		return nil, err
	}
	device := utils.ParseDeviceInfo(userAgent)
	record := authSessionRecord{
		SID: utils.NewSessionID(),
		Session: utils.AuthSession{
			UserID:     user.ID,
			DeviceType: device.DeviceType,
			ClientType: device.ClientType,
		},
	}
	return s.issueTokenPair(ctx, user, record, action)
}

func (s *AuthService) ensureDefaultRole(ctx context.Context, userID uint) error {
	if s.rbac == nil {
		return nil
	}
	if err := s.rbac.EnsureUserHasRoleByTag(ctx, userID, constant.RoleTagUserBasic); err != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("同步用户角色失败: %w", err))
	}
	return nil
}

func blockedError(blockInfo *utils.AuthBlockInfo) error {
	switch blockInfo.Type {
	case constant.AuthBlockTypeKick:
		return apperr.New(constant.AuthAccountKicked)
	case constant.AuthBlockTypeTempBan:
		return apperr.New(constant.AuthAccountTempBanned)
	default:
		return apperr.New(constant.AuthAccountDisabled)
	}
}

func (s *AuthService) issueTokenPair(ctx context.Context, user *models.User, record authSessionRecord, action string) (*response.WechatLoginResponse, error) {
	if user.Status == models.UserStatusDisabled {
		return nil, apperr.New(constant.AuthAccountDisabled)
	}
	if err := s.requireAuthCache(); err != nil {
		logger.ErrorCtx(ctx, map[string]any{
			"action":  action,
			"message": "auth cache is unavailable",
			"user_id": user.ID,
			"error":   err.Error(),
		})
		return nil, err
	}

	var roleTags []string
	var canViewLogs, canViewTrails bool
	if s.rbac != nil {
		snapshot, err := s.rbac.GetUserPermissionSnapshot(ctx, user.ID)
		if err != nil {
			return nil, apperr.Wrap(constant.CommonInternal, err)
		}
		roleTags = snapshot.RoleTags
		canViewLogs = snapshot.HasPermission(constant.PermissionStatisticManage)
		canViewTrails = canViewLogs && snapshot.HasPermission(constant.PermissionUserManage)
	}
	role := legacyRole(roleTags)
	if user.Role != role {
		if err := s.db.WithContext(ctx).Model(user).Update("role", role).Error; err != nil {
			return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("更新用户角色失败: %w", err))
		}
		user.Role = role
	}

	accessToken, err := newSessionToken(constant.AuthAccessPrefix, strconv.FormatUint(uint64(user.ID), 10))
	if err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("生成访问凭据失败: %w", err))
	}
	refreshToken, err := newSessionToken(constant.AuthRefreshPrefix, record.SID)
	if err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("生成续签凭据失败: %w", err))
	}

	now := time.Now()
	session := &record.Session
	sessionExpiry := now.Add(s.refreshTokenTTL()).Unix()
	accessExpiry := min(now.Add(s.accessTokenTTL()).Unix(), sessionExpiry)
	previous := session.RefreshHash
	if session.LegacyRefreshJTI != "" {
		previous = session.LegacyRefreshJTI
		session.LegacyRefreshJTI = ""
		// 只给已签发且仍在途的 JWT 留出原会话内的过渡窗口，后续续签不再延长。
		session.LegacyAccessUntil = min(session.ExpiresAt, accessExpiry)
	}
	if previous == "" {
		session.IssuedAt = now.Unix()
	}
	session.LastRefreshAt = now.Unix()
	session.ExpiresAt = sessionExpiry
	session.RefreshHash = tokenDigest(refreshToken)
	if err := s.storeSession(ctx, record, previous, accessToken, accessExpiry); err != nil {
		return nil, err
	}

	logger.DebugCtx(ctx, map[string]any{
		"action":      action,
		"message":     "issued session credentials",
		"user_id":     user.ID,
		"sid":         record.SID,
		"device_type": session.DeviceType,
		"client_type": session.ClientType,
	})

	return &response.WechatLoginResponse{
		CanViewLogs:           canViewLogs,
		CanViewTrails:         canViewTrails,
		Token:                 accessToken,
		RefreshToken:          refreshToken,
		RefreshTokenExpiresAt: sessionExpiry,
		AccessTokenExpiresAt:  accessExpiry,
		UserInfo:              response.NewUserProfile(*user, roleTags),
	}, nil
}

func (s *AuthService) accessTokenTTL() time.Duration {
	if s.cfg.AccessTokenTTL > 0 {
		return s.cfg.AccessTokenTTL
	}
	return constant.DefaultAccessTokenTTL
}

func (s *AuthService) refreshTokenTTL() time.Duration {
	if s.cfg.RefreshTokenTTL > 0 {
		return s.cfg.RefreshTokenTTL
	}
	return constant.DefaultRefreshTokenTTL
}

func (s *AuthService) requireAuthCache() error {
	if s.cache == nil {
		return apperr.New(constant.AuthCacheUnavailable)
	}
	return nil
}

// RefreshToken 刷新 AccessToken 和 RefreshToken。
func (s *AuthService) RefreshToken(ctx context.Context, refreshTokenString, userAgent string) (*response.WechatLoginResponse, error) {
	if err := s.requireAuthCache(); err != nil {
		return nil, err
	}

	record, err := s.refreshSession(ctx, refreshTokenString)
	if err != nil {
		return nil, err
	}
	session := record.Session
	user, err := s.GetUserByID(ctx, session.UserID)
	if err != nil {
		return nil, err
	}
	currentDevice := utils.ParseDeviceInfo(userAgent)
	if session.DeviceType != currentDevice.DeviceType || session.ClientType != currentDevice.ClientType {
		logger.WarnCtx(ctx, map[string]any{
			"action":              "auth_device_mismatch",
			"message":             "device summary changed during refresh",
			"user_id":             session.UserID,
			"sid":                 record.SID,
			"stored_device_type":  session.DeviceType,
			"stored_client_type":  session.ClientType,
			"current_device_type": currentDevice.DeviceType,
			"current_client_type": currentDevice.ClientType,
		})
	}

	return s.issueTokenPair(ctx, user, record, "auth_refresh_success")
}

// getWechatSession 获取微信session信息
func (s *AuthService) getWechatSession(ctx context.Context, code string) (*response.WechatSession, error) {
	url := fmt.Sprintf("https://api.weixin.qq.com/sns/jscode2session?appid=%s&secret=%s&js_code=%s&grant_type=authorization_code",
		s.cfg.WechatAppID, s.cfg.WechatAppSecret, code)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("创建请求失败: %w", err))
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("请求微信API失败: %w", err))
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("读取响应失败: %w", err))
	}

	var session response.WechatSession
	if err := json.Unmarshal(body, &session); err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("解析响应失败: %w", err))
	}

	return &session, nil
}

// GetUserByID 根据ID获取用户信息
func (s *AuthService) GetUserByID(ctx context.Context, userID uint) (*models.User, error) {
	var user models.User
	err := s.db.WithContext(ctx).First(&user, userID).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperr.New(constant.CommonUserNotFound)
		}
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}
	return &user, nil
}

func (s *AuthService) userRoleTags(ctx context.Context, userID uint) ([]string, error) {
	if s.rbac == nil {
		return nil, nil
	}
	return s.rbac.GetUserRoleTags(ctx, userID)
}

// UpdateUserProfile 更新用户资料
func (s *AuthService) UpdateUserProfile(ctx context.Context, userID uint, updates map[string]any) error {
	if len(updates) == 0 {
		return nil
	}

	if phoneRaw, ok := updates["phone"]; ok {
		phone, ok := phoneRaw.(string)
		if !ok {
			return apperr.New(constant.CommonBadRequest)
		}
		normalizedPhone := normalizePhone(phone)
		updates["phone"] = normalizedPhone

		isBackoffice, err := s.isBackofficeUser(ctx, userID, 0)
		if err != nil {
			return err
		}
		if isBackoffice {
			if normalizedPhone == "" {
				return apperr.New(constant.AuthAdminPhoneRequired)
			}
			if err := s.ensureAdminPhoneAvailable(ctx, normalizedPhone, userID); err != nil {
				return err
			}
		}
	}

	updates["updated_at"] = time.Now()
	if err := s.db.WithContext(ctx).Model(&models.User{}).Where("id = ?", userID).Updates(updates).Error; err != nil {
		return apperr.Wrap(constant.CommonInternal, err)
	}
	return nil
}

// SetAdminLoginCredentials 设置后台登录凭据
func (s *AuthService) SetAdminLoginCredentials(ctx context.Context, operatorUserID, targetUserID uint, phone, password string) error {
	phone = normalizePhone(phone)
	if phone == "" {
		return apperr.New(constant.AuthAdminPhoneRequired)
	}
	if err := validateAdminPassword(password); err != nil {
		return err
	}

	targetUser, err := s.GetUserByID(ctx, targetUserID)
	if err != nil {
		return err
	}

	isBackoffice, err := s.isBackofficeUser(ctx, targetUserID, targetUser.Role)
	if err != nil {
		return err
	}
	if !isBackoffice {
		return apperr.New(constant.AuthAdminTargetRoleInvalid)
	}

	if err := s.ensureAdminPhoneAvailable(ctx, phone, targetUserID); err != nil {
		return err
	}

	passwordHash, err := utils.HashPassword(password)
	if err != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("生成后台密码哈希失败: %w", err))
	}

	updates := map[string]any{
		"phone":      phone,
		"password":   passwordHash,
		"updated_at": time.Now(),
	}
	if err := s.db.WithContext(ctx).Model(&models.User{}).Where("id = ?", targetUserID).Updates(updates).Error; err != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("更新后台登录凭据失败: %w", err))
	}

	logger.InfoCtx(ctx, map[string]any{
		"action":           "auth_admin_credentials_updated",
		"message":          "updated admin login credentials",
		"operator_user_id": operatorUserID,
		"target_user_id":   targetUserID,
	})

	return nil
}

// MockWechatLogin 模拟微信小程序登录 - 仅用于测试
func (s *AuthService) MockWechatLogin(ctx context.Context, testUser, userAgent string) (*response.WechatLoginResponse, error) {
	var mockOpenID, mockUnionID, nickname, avatar string

	switch testUser {
	case "admin":
		mockOpenID = "mock_admin_openid_123456"
		mockUnionID = "mock_admin_unionid_123456"
		nickname = "测试管理员"
		avatar = "https://thirdwx.qlogo.cn/mmopen/vi_32/admin_avatar.png"
	case "basic":
		mockOpenID = "mock_basic_openid_789012"
		mockUnionID = "mock_basic_unionid_789012"
		nickname = "测试基本用户"
		avatar = "https://thirdwx.qlogo.cn/mmopen/vi_32/normal_avatar.png"
	case "active":
		mockOpenID = "mock_active_openid_345678"
		mockUnionID = "mock_active_unionid_345678"
		nickname = "测试活跃用户"
		avatar = "https://thirdwx.qlogo.cn/mmopen/vi_32/active_avatar.png"
	case "verified":
		mockOpenID = "mock_verified_openid_123456"
		mockUnionID = "mock_verified_unionid_123456"
		nickname = "测试认证用户"
		avatar = "https://thirdwx.qlogo.cn/mmopen/vi_32/verified_avatar.png"
	case "operator":
		mockOpenID = "mock_operator_openid_123456"
		mockUnionID = "mock_operator_unionid_123456"
		nickname = "测试运营"
		avatar = "https://thirdwx.qlogo.cn/mmopen/vi_32/operator_avatar.png"
	default:
		return nil, apperr.New(constant.AuthUnsupportedTestUserType)
	}

	var user models.User
	err := s.db.WithContext(ctx).Where("open_id = ?", mockOpenID).First(&user).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			user = models.User{
				OpenID:    mockOpenID,
				UnionID:   mockUnionID,
				Nickname:  nickname,
				Avatar:    avatar,
				StudentID: fmt.Sprintf("2023%06d", time.Now().UnixNano()%1000000),
				RealName:  nickname,
				College:   "计算机学院",
				Major:     "软件工程",
				ClassID:   "2023级1班",
				Status:    models.UserStatusNormal,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			}
			if err := s.db.WithContext(ctx).Create(&user).Error; err != nil {
				return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("创建测试用户失败: %w", err))
			}
		} else {
			return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询用户失败: %w", err))
		}
	}

	if s.rbac != nil {
		if err := s.rbac.EnsureUserHasRoleByTag(ctx, user.ID, constant.RoleTagUserBasic); err != nil {
			return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("同步测试用户基础角色失败: %w", err))
		}

		switch testUser {
		case "active":
			if err := s.rbac.EnsureUserHasRoleByTag(ctx, user.ID, constant.RoleTagUserActive); err != nil {
				return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("同步测试用户 active 角色失败: %w", err))
			}
		case "verified":
			if err := s.rbac.EnsureUserHasRoleByTag(ctx, user.ID, constant.RoleTagUserVerified); err != nil {
				return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("同步测试用户 verified 角色失败: %w", err))
			}
		case "operator":
			if err := s.rbac.EnsureUserHasRoleByTag(ctx, user.ID, constant.RoleTagOperator); err != nil {
				return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("同步测试用户 operator 角色失败: %w", err))
			}
		case "admin":
			if err := s.rbac.EnsureUserHasRoleByTag(ctx, user.ID, constant.RoleTagAdmin); err != nil {
				return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("同步测试用户 admin 角色失败: %w", err))
			}
		}
	}

	return s.completeLogin(ctx, &user, userAgent)
}

func (s *AuthService) GetUserSessions(ctx context.Context, userID uint, currentSID string) ([]response.AuthSessionSummary, error) {
	if err := s.requireAuthCache(); err != nil {
		return nil, err
	}

	records, err := s.loadUserSessions(ctx, userID)
	if err != nil {
		return nil, err
	}

	sessions := make([]response.AuthSessionSummary, 0, len(records))
	for _, record := range records {
		sessions = append(sessions, response.AuthSessionSummary{
			SID:           record.SID,
			DeviceType:    record.Session.DeviceType,
			ClientType:    record.Session.ClientType,
			IsCurrent:     record.SID == currentSID,
			IssuedAt:      record.Session.IssuedAt,
			LastRefreshAt: record.Session.LastRefreshAt,
			ExpiresAt:     record.Session.ExpiresAt,
		})
	}

	return sessions, nil
}

func (s *AuthService) Logout(ctx context.Context, userID uint, sid string) error {
	if err := s.requireAuthCache(); err != nil {
		return err
	}

	if sid == "" {
		return apperr.New(constant.AuthMissingSessionInfo)
	}

	keys := []string{userSessionsKey(userID), fmt.Sprintf(constant.AuthSessionKeyFormat, sid)}
	if err := s.cache.RunScript(ctx, removeAuthSession, keys, sid).Err(); err != nil {
		return apperr.Wrap(constant.AuthStateReadFailed, err)
	}

	logger.InfoCtx(ctx, map[string]any{
		"action":  "auth_logout",
		"message": "logout current session",
		"user_id": userID,
		"sid":     sid,
	})
	return nil
}

func (s *AuthService) LogoutAll(ctx context.Context, userID uint) (int, error) {
	deleted, err := s.revokeAllSessions(ctx, userID, nil, 0)
	if err != nil {
		return deleted, err
	}

	logger.InfoCtx(ctx, map[string]any{
		"action":                "auth_logout_all",
		"message":               "logout all sessions",
		"user_id":               userID,
		"deleted_session_count": deleted,
	})
	return deleted, nil
}

func (s *AuthService) KickUser(ctx context.Context, operatorUserID, targetUserID uint) (int, error) {
	if _, err := s.GetUserByID(ctx, targetUserID); err != nil {
		return 0, err
	}

	deleted, err := s.revokeAllSessions(ctx, targetUserID, nil, 0)
	if err != nil {
		return deleted, err
	}
	if err := s.revokeMCPTokens(ctx, targetUserID); err != nil {
		return deleted, err
	}

	logger.InfoCtx(ctx, map[string]any{
		"action":                "auth_admin_kick",
		"message":               "kicked user offline",
		"operator_user_id":      operatorUserID,
		"target_user_id":        targetUserID,
		"deleted_session_count": deleted,
	})
	return deleted, nil
}

func (s *AuthService) BanUser(ctx context.Context, operatorUserID, targetUserID uint, durationSeconds int64, reason string) (int, error) {
	user, err := s.GetUserByID(ctx, targetUserID)
	if err != nil {
		return 0, err
	}

	blockType := constant.AuthBlockTypePermanent
	blockTTL := s.accessTokenTTL()
	if durationSeconds > 0 {
		blockType = constant.AuthBlockTypeTempBan
		blockTTL = time.Duration(durationSeconds) * time.Second
	}

	expiresAt := time.Now().UTC().Add(blockTTL)
	blockInfo := utils.AuthBlockInfo{
		Type:           blockType,
		Reason:         reason,
		OperatorUserID: operatorUserID,
		ExpiresAt:      expiresAt.Unix(),
	}
	deleted, err := s.revokeAllSessions(ctx, targetUserID, &blockInfo, blockTTL)
	if err != nil {
		return deleted, err
	}
	// 先阻止新签发并撤销现有会话，再把永久禁用写入用户表。
	if blockType == constant.AuthBlockTypePermanent && user.Status != models.UserStatusDisabled {
		if err := s.db.WithContext(ctx).Model(user).Update("status", models.UserStatusDisabled).Error; err != nil {
			return deleted, apperr.Wrap(constant.CommonInternal, fmt.Errorf("更新用户状态失败: %w", err))
		}
	}
	if err := s.revokeMCPTokens(ctx, targetUserID); err != nil {
		return deleted, err
	}

	logger.InfoCtx(ctx, map[string]any{
		"action":                "auth_admin_ban",
		"message":               "user ban applied",
		"operator_user_id":      operatorUserID,
		"target_user_id":        targetUserID,
		"deleted_session_count": deleted,
		"block_type":            blockInfo.Type,
		"duration_seconds":      durationSeconds,
		"expires_at":            blockInfo.ExpiresAt,
		"reason":                reason,
	})
	return deleted, nil
}

func (s *AuthService) UnbanUser(ctx context.Context, operatorUserID, targetUserID uint) error {
	user, err := s.GetUserByID(ctx, targetUserID)
	if err != nil {
		return err
	}

	if err := s.clearBlockInfo(ctx, targetUserID); err != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("清除封禁状态失败: %w", err))
	}
	if user.Status == models.UserStatusDisabled {
		if err := s.db.WithContext(ctx).Model(user).Update("status", models.UserStatusNormal).Error; err != nil {
			return apperr.Wrap(constant.CommonInternal, fmt.Errorf("恢复用户状态失败: %w", err))
		}
	}

	logger.InfoCtx(ctx, map[string]any{
		"action":           "auth_admin_unban",
		"message":          "user unbanned",
		"operator_user_id": operatorUserID,
		"target_user_id":   targetUserID,
	})
	return nil
}

func (s *AuthService) GetUserAuthDetail(ctx context.Context, userID uint) (*response.UserAuthDetailResponse, error) {
	user, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	roleTags, err := s.userRoleTags(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	result := &response.UserAuthDetailResponse{
		UserInfo:      response.NewUserProfile(*user, roleTags),
		Devices:       make([]response.AuthSessionSummary, 0),
		Points:        user.Points,
		PomodoroCount: user.PomodoroCount,
	}

	blockInfo, err := s.getBlockInfo(ctx, userID)
	if err != nil {
		return nil, err
	}
	if blockInfo != nil {
		result.BlockType = blockInfo.Type
		result.BlockReason = blockInfo.Reason
		result.BlockExpiresAt = blockInfo.ExpiresAt
	}

	if s.cache == nil {
		return result, nil
	}

	records, err := s.loadUserSessions(ctx, userID)
	if err != nil {
		return nil, err
	}

	for _, record := range records {
		result.Devices = append(result.Devices, response.AuthSessionSummary{
			SID:           record.SID,
			DeviceType:    record.Session.DeviceType,
			ClientType:    record.Session.ClientType,
			IssuedAt:      record.Session.IssuedAt,
			LastRefreshAt: record.Session.LastRefreshAt,
			ExpiresAt:     record.Session.ExpiresAt,
		})
	}

	sort.Slice(result.Devices, func(i, j int) bool {
		return result.Devices[i].LastRefreshAt > result.Devices[j].LastRefreshAt
	})
	result.SessionCount = len(result.Devices)
	return result, nil
}

// legacyRole 保留既有 role 字段：1=普通用户，2=管理员，3=运营。
func legacyRole(tags []string) int8 {
	var role int8 = 1
	for _, tag := range tags {
		switch tag {
		case constant.RoleTagAdmin:
			return 2
		case constant.RoleTagOperator:
			role = 3
		}
	}
	return role
}

func (s *AuthService) findAdminUserByPhone(ctx context.Context, phone string) (*models.User, error) {
	if phone == "" {
		return nil, apperr.New(constant.AuthAdminLoginFailed)
	}

	var userIDs []uint
	if err := backofficeUsersByPhoneQuery(s.db.WithContext(ctx), phone).Pluck("users.id", &userIDs).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("按手机号查询后台用户失败: %w", err))
	}

	if len(userIDs) != 1 {
		return nil, apperr.New(constant.AuthAdminLoginFailed)
	}

	user, err := s.GetUserByID(ctx, userIDs[0])
	if err != nil {
		if appErr, ok := apperr.As(err); ok && appErr.Code == constant.CommonUserNotFound {
			return nil, apperr.New(constant.AuthAdminLoginFailed)
		}
		return nil, err
	}
	return user, nil
}

func (s *AuthService) ensureAdminPhoneAvailable(ctx context.Context, phone string, excludeUserID uint) error {
	if phone == "" {
		return apperr.New(constant.AuthAdminPhoneRequired)
	}

	var userIDs []uint
	query := backofficeUsersByPhoneQuery(s.db.WithContext(ctx), phone)
	if excludeUserID != 0 {
		query = query.Where("users.id <> ?", excludeUserID)
	}
	if err := query.Pluck("users.id", &userIDs).Error; err != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("校验后台手机号冲突失败: %w", err))
	}
	if len(userIDs) > 0 {
		return apperr.New(constant.AuthAdminPhoneConflict)
	}
	return nil
}

func (s *AuthService) isBackofficeUser(ctx context.Context, userID uint, legacyRole int8) (bool, error) {
	if s.rbac == nil {
		return legacyRole == 2 || legacyRole == 3, nil
	}

	snap, err := s.rbac.GetUserPermissionSnapshot(ctx, userID)
	if err != nil {
		return false, apperr.Wrap(constant.CommonInternal, fmt.Errorf("获取后台角色快照失败: %w", err))
	}

	for _, roleTag := range snap.RoleTags {
		if roleTag == constant.RoleTagAdmin || roleTag == constant.RoleTagOperator {
			return true, nil
		}
	}

	return false, nil
}

func normalizePhone(phone string) string {
	return strings.TrimSpace(phone)
}

func validateAdminPassword(password string) error {
	if len(password) < 8 {
		return apperr.New(constant.AuthAdminPasswordInvalid)
	}

	hasLetter := false
	hasDigit := false
	for _, r := range password {
		switch {
		case unicode.IsLetter(r):
			hasLetter = true
		case unicode.IsDigit(r):
			hasDigit = true
		}
	}

	if !hasLetter || !hasDigit {
		return apperr.New(constant.AuthAdminPasswordInvalid)
	}
	return nil
}
