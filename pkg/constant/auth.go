package constant

import "time"

const (
	AuthTokenTypeAccess  = "access"
	AuthTokenTypeRefresh = "refresh"
	AuthAccessPrefix     = "a_"
	AuthRefreshPrefix    = "r_"
	AuthTokenRandomBytes = 32

	AuthBlockTypeKick      = "kick"
	AuthBlockTypeTempBan   = "temp_ban"
	AuthBlockTypePermanent = "permanent_ban"

	AuthClientTypeMiniProgram = "wechat_mini_program"
	AuthClientTypeUnknown     = "unknown"

	AuthDeviceTypeIOS     = "ios"
	AuthDeviceTypeAndroid = "android"
	AuthDeviceTypeWindows = "windows"
	AuthDeviceTypeMac     = "mac"
	AuthDeviceTypeLinux   = "linux"
	AuthDeviceTypeUnknown = "unknown"

	AuthContextSessionID = "auth_session_id"
	AuthContextTokenJTI  = "auth_token_jti"

	AdminBrowserAuthPath = "/api/v0/admin/auth/browser"
	AdminRefreshCookie   = "jxust_admin_refresh"

	AdminLoginIPLimit      = 30
	AdminLoginIPWindow     = time.Minute
	AdminLoginFailureLimit = 5
	AdminLoginCooldown     = 10 * time.Minute
	AdminLoginBodyLimit    = 16 << 10
	AdminLoginIPKey        = "auth:login:ip:"
	AdminLoginAccountKey   = "auth:login:account:"
)

const (
	AuthAccessKeyFormat       = "auth:access:%s"
	AuthSessionKeyFormat      = "auth:session:%s"
	AuthUserSessionsKeyFormat = "auth:user_sessions:%d"
	AuthBlockedKeyFormat      = "auth:blocked:%d"
	// 仅在旧 JWT 过渡期读取，由原有 TTL 自动清理。
	AuthRevokedSessionKeyFormat = "auth:revoked_session:%s"
	AuthRevokedBeforeKeyFormat  = "auth:revoked_before:%d"
)

const (
	DefaultAccessTokenTTL  = 2 * time.Hour
	DefaultRefreshTokenTTL = 30 * 24 * time.Hour

	MCPProtocolPath      = "/api/mcp"
	MCPHeartbeatInterval = 20 * time.Second
)
