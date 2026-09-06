package constant

import "time"

const DefaultPresignedURLExpiration = 30 * time.Minute

// 本地图片落盘（OpenResty /images/ 直出，或 API 进程兜底）
const (
	DefaultImageDir      = "/opt/gojxust/images"
	DefaultImageURLPath  = "/images"
	DefaultImageMaxBytes = 5 << 20 // 5MiB
	ImageTmpDirName      = ".tmp"

	// 本地图防盗链（与又拍云 _upt 分开）
	ImageSignQueryKey   = "_ims"
	DefaultImageSignTTL = 10 * time.Minute
	ImageSignAdminTTL   = 2 * time.Hour
	MaxImageSignTTL     = 24 * time.Hour
)
