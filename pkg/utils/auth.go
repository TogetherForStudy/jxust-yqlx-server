package utils

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type DeviceInfo struct {
	DeviceType string `json:"device_type"`
	ClientType string `json:"client_type"`
}

type AuthSession struct {
	UserID        uint   `json:"user_id"`
	RefreshHash   string `json:"refresh_hash,omitempty"`
	DeviceType    string `json:"device_type"`
	ClientType    string `json:"client_type"`
	IssuedAt      int64  `json:"issued_at"`
	LastRefreshAt int64  `json:"last_refresh_at"`
	ExpiresAt     int64  `json:"expires_at"`

	// 旧会话首次续签时清除 JTI，只允许存量访问令牌在原有效期内过渡。
	LegacyRefreshJTI  string `json:"refresh_jti,omitempty"`
	LegacyAccessUntil int64  `json:"legacy_access_until,omitempty"`
}

type AuthBlockInfo struct {
	Type           string `json:"type"`
	Reason         string `json:"reason,omitempty"`
	OperatorUserID uint   `json:"operator_user_id,omitempty"`
	ExpiresAt      int64  `json:"expires_at"`
}

const MCPKeyPrefix = "sk-yqlx-"

// GenerateMCPApiKey 生成 sk- 风格的 API Key 及其 SHA256 哈希值与 TokenID
func GenerateMCPApiKey() (plainKey string, keyHash string, tokenID string, err error) {
	bytes := make([]byte, 24) // 24 bytes = 48 hex chars
	if _, err := rand.Read(bytes); err != nil {
		return "", "", "", err
	}
	tokenID = uuid.NewString()
	plainKey = MCPKeyPrefix + hex.EncodeToString(bytes)
	keyHash = HashMCPKey(plainKey)
	return plainKey, keyHash, tokenID, nil
}

// HashMCPKey 计算 MCP Key 的 SHA256 哈希值
func HashMCPKey(plainKey string) string {
	hash := sha256.Sum256([]byte(strings.TrimSpace(plainKey)))
	return hex.EncodeToString(hash[:])
}

func NewSessionID() string {
	return uuid.NewString()
}

func ParseDeviceInfo(userAgent string) DeviceInfo {
	ua := strings.ToLower(userAgent)
	info := DeviceInfo{
		DeviceType: constant.AuthDeviceTypeUnknown,
		ClientType: constant.AuthClientTypeUnknown,
	}

	switch {
	case strings.Contains(ua, "iphone") || strings.Contains(ua, "ios") || strings.Contains(ua, "ipad"):
		info.DeviceType = constant.AuthDeviceTypeIOS
	case strings.Contains(ua, "android"):
		info.DeviceType = constant.AuthDeviceTypeAndroid
	case strings.Contains(ua, "windows"):
		info.DeviceType = constant.AuthDeviceTypeWindows
	case strings.Contains(ua, "mac os") || strings.Contains(ua, "macintosh"):
		info.DeviceType = constant.AuthDeviceTypeMac
	case strings.Contains(ua, "linux"):
		info.DeviceType = constant.AuthDeviceTypeLinux
	}

	if strings.Contains(ua, "miniprogram") || strings.Contains(ua, "mini program") || strings.Contains(ua, "micromessenger") {
		info.ClientType = constant.AuthClientTypeMiniProgram
	}

	return info
}

// HashPassword 密码加密
func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(bytes), err
}

// CheckPassword 验证密码
func CheckPassword(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

// GenerateRandomString 生成随机字符串
func GenerateRandomString(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

// Pagination 分页参数
// Page 和 Size 由请求传入，Offset 由分页器推导。
type Pagination struct {
	Page   int `form:"page" json:"page"`
	Size   int `form:"size" json:"size"`
	Offset int `json:"-"`
}

// GetPagination 获取分页参数
func GetPagination(page, size int) *Pagination {
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 100 {
		size = 10
	}

	return &Pagination{
		Page:   page,
		Size:   size,
		Offset: (page - 1) * size,
	}
}

// GetPaginationWithLimit 按指定默认值和上限构造分页参数。
// size 未传或非法时回落 defaultSize；超出 maxSize 时截断为 maxSize。
func GetPaginationWithLimit(page, size, defaultSize, maxSize int) *Pagination {
	if page <= 0 {
		page = 1
	}
	if defaultSize <= 0 {
		defaultSize = 10
	}
	if maxSize < defaultSize {
		maxSize = defaultSize
	}
	if size <= 0 {
		size = defaultSize
	}
	if size > maxSize {
		size = maxSize
	}

	return &Pagination{
		Page:   page,
		Size:   size,
		Offset: (page - 1) * size,
	}
}
