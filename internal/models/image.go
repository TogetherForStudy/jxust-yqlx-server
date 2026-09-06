package models

import (
	"time"

	"gorm.io/gorm"
)

// Image 本地 CDN 图片元数据。system_config 里存 filename 即可。
type Image struct {
	ID           uint           `json:"id" gorm:"type:int unsigned;primaryKey;comment:图片ID"`
	Filename     string         `json:"filename" gorm:"type:varchar(80);uniqueIndex:uidx_images_filename;not null;comment:存储文件名(sha256.ext)"`
	OriginalName string         `json:"original_name" gorm:"type:varchar(256);comment:原始文件名"`
	Sha256       string         `json:"sha256" gorm:"type:char(64);uniqueIndex:uidx_images_sha256;not null;comment:内容哈希"`
	MimeType     string         `json:"mime_type" gorm:"type:varchar(64);not null;comment:MIME"`
	Size         int64          `json:"size" gorm:"not null;comment:字节数"`
	Note         string         `json:"note" gorm:"type:varchar(200);comment:备注"`
	UploaderID   uint           `json:"uploader_id" gorm:"index:idx_images_uploader;comment:上传者用户ID"`
	CreatedAt    time.Time      `json:"created_at" gorm:"type:datetime;index:idx_images_created_at;comment:创建时间"`
	UpdatedAt    time.Time      `json:"updated_at" gorm:"type:datetime;comment:更新时间"`
	DeletedAt    gorm.DeletedAt `json:"-" gorm:"comment:软删除时间"`
}

func (Image) TableName() string {
	return "images"
}
