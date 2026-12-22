package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"

	"gorm.io/gorm"
)

type ImageService struct {
	db         *gorm.DB
	dir        string
	publicBase string
	signSecret string
	ginMode    string
	maxBytes   int64
}

func NewImageService(db *gorm.DB, cfg *config.Config) *ImageService {
	dir := resolveImageDir(strings.TrimSpace(cfg.ImageDir))
	maxBytes := cfg.ImageMaxBytes
	if maxBytes <= 0 {
		maxBytes = constant.DefaultImageMaxBytes
	}
	ginMode := ""
	if cfg != nil {
		ginMode = strings.TrimSpace(cfg.GinMode)
	}
	svc := &ImageService{
		db:         db,
		dir:        dir,
		publicBase: resolveImagePublicBase(cfg),
		signSecret: strings.TrimSpace(cfg.ImageSignSecret),
		ginMode:    ginMode,
		maxBytes:   maxBytes,
	}
	if err := os.MkdirAll(filepath.Join(svc.dir, constant.ImageTmpDirName), 0o755); err != nil {
		logger.Warnf("创建图片目录失败 dir=%s: %v", svc.dir, err)
	} else {
		logger.Infof("本地图片存储 dir=%s public_base=%s max_bytes=%d", svc.dir, svc.publicBase, svc.maxBytes)
	}
	if svc.signSecret == "" && isReleaseGinMode(svc.ginMode) {
		logger.Warnf("IMAGE_SIGN_SECRET 未配置，release 模式下将拒绝出图")
	}
	return svc
}

func (s *ImageService) Dir() string {
	return s.dir
}

func (s *ImageService) MaxBytes() int64 {
	return s.maxBytes
}

func (s *ImageService) SignRequired() bool {
	return s.signSecret != ""
}

// AllowUnsignedServe 仅 debug 且未配置密钥时允许无签名出图。
// release 下密钥为空则失败关闭，避免和 /images/sign 行为相反。
func (s *ImageService) AllowUnsignedServe() bool {
	return s.signSecret == "" && !isReleaseGinMode(s.ginMode)
}

func isReleaseGinMode(mode string) bool {
	return strings.EqualFold(strings.TrimSpace(mode), "release")
}

func (s *ImageService) SignMarkdownImages(content string) string {
	if s == nil {
		return content
	}
	return SignMarkdownLocalImages(s.signSecret, s.publicBase, content, constant.DefaultImageSignTTL, time.Now())
}

func (s *ImageService) Sign(uri string, expireSeconds int64) (*response.SignImageResponse, error) {
	ttl := time.Duration(expireSeconds) * time.Second
	sign, expireAt, signedURL, err := SignLocalImage(s.signSecret, s.publicBase, uri, ttl, time.Now())
	if err != nil {
		return nil, err
	}
	return &response.SignImageResponse{
		Sign:      sign,
		ExpireAt:  expireAt,
		SignedURL: signedURL,
	}, nil
}

func (s *ImageService) VerifySign(uri, sign string) error {
	return VerifyLocalImageSign(s.signSecret, uri, sign, time.Now())
}

func (s *ImageService) Save(ctx context.Context, r io.Reader, originalName, note string, uploaderID uint) (*response.ImageResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, apperr.Wrap(constant.StoreFileStoreFailed, err)
	}

	limited := io.LimitReader(r, s.maxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, apperr.Wrap(constant.StoreFileStoreFailed, err)
	}
	if int64(len(data)) > s.maxBytes {
		return nil, apperr.New(constant.StoreImageTooLarge)
	}
	if len(data) == 0 {
		return nil, apperr.New(constant.StoreFileUploadFailed)
	}

	rel, mimeType, hash, err := s.persistFile(data)
	if err != nil {
		return nil, err
	}

	rec, err := s.upsertRecord(ctx, hash, rel, mimeType, int64(len(data)), originalName, note, uploaderID)
	if err != nil {
		return nil, err
	}
	out := s.toResponse(rec)
	return &out, nil
}

func (s *ImageService) List(ctx context.Context, query string, page, size int) ([]response.ImageResponse, int64, error) {
	var list []models.Image
	var total int64
	q := s.db.WithContext(ctx).Model(&models.Image{})
	if query = strings.TrimSpace(query); query != "" {
		like := "%" + query + "%"
		q = q.Where("filename LIKE ? OR original_name LIKE ? OR note LIKE ?", like, like, like)
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, apperr.Wrap(constant.CommonInternal, err)
	}
	pagination := utils.GetPagination(page, size)
	if err := q.Order("id DESC").Offset(pagination.Offset).Limit(pagination.Size).Find(&list).Error; err != nil {
		return nil, 0, apperr.Wrap(constant.CommonInternal, err)
	}
	out := make([]response.ImageResponse, 0, len(list))
	for i := range list {
		out = append(out, s.toResponse(&list[i]))
	}
	return out, total, nil
}

func (s *ImageService) Get(ctx context.Context, id uint) (*response.ImageResponse, error) {
	rec, err := s.find(ctx, id)
	if err != nil {
		return nil, err
	}
	out := s.toResponse(rec)
	return &out, nil
}

func (s *ImageService) Update(ctx context.Context, id uint, note, originalName *string) (*response.ImageResponse, error) {
	rec, err := s.find(ctx, id)
	if err != nil {
		return nil, err
	}
	updates := map[string]any{}
	if note != nil {
		updates["note"] = truncateString(strings.TrimSpace(*note), 200)
	}
	if originalName != nil {
		updates["original_name"] = sanitizeOriginalName(*originalName)
	}
	if len(updates) == 0 {
		out := s.toResponse(rec)
		return &out, nil
	}
	if err := s.db.WithContext(ctx).Model(rec).Updates(updates).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}
	rec, err = s.find(ctx, id)
	if err != nil {
		return nil, err
	}
	out := s.toResponse(rec)
	return &out, nil
}

func (s *ImageService) Delete(ctx context.Context, id uint) error {
	rec, err := s.find(ctx, id)
	if err != nil {
		return err
	}
	if err := s.db.WithContext(ctx).Delete(rec).Error; err != nil {
		return apperr.Wrap(constant.StoreFileDeleteFailed, err)
	}
	dest := filepath.Join(s.dir, rec.Filename)
	if pathInside(s.dir, dest) {
		_ = os.Remove(dest)
	}
	return nil
}

func (s *ImageService) persistFile(data []byte) (rel, mimeType, hash string, err error) {
	mimeType, ext, ok := sniffImage(data)
	if !ok {
		return "", "", "", apperr.New(constant.StoreImageTypeNotAllowed)
	}
	sum := sha256.Sum256(data)
	hash = hex.EncodeToString(sum[:])
	rel = hash + "." + ext
	dest := filepath.Join(s.dir, rel)
	if !pathInside(s.dir, dest) {
		return "", "", "", apperr.New(constant.StoreFileStoreFailed)
	}
	if err := os.MkdirAll(filepath.Join(s.dir, constant.ImageTmpDirName), 0o755); err != nil {
		return "", "", "", apperr.Wrap(constant.StoreImageDirUnavailable, err)
	}
	if _, statErr := os.Stat(dest); statErr == nil {
		return rel, mimeType, hash, nil
	}

	tmp, err := os.CreateTemp(filepath.Join(s.dir, constant.ImageTmpDirName), "up-*")
	if err != nil {
		return "", "", "", apperr.Wrap(constant.StoreImageDirUnavailable, err)
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()

	if _, err := io.Copy(tmp, bytes.NewReader(data)); err != nil {
		_ = tmp.Close()
		return "", "", "", apperr.Wrap(constant.StoreFileStoreFailed, err)
	}
	if err := tmp.Close(); err != nil {
		return "", "", "", apperr.Wrap(constant.StoreFileStoreFailed, err)
	}
	if err := os.Rename(tmpName, dest); err != nil {
		return "", "", "", apperr.Wrap(constant.StoreFileStoreFailed, err)
	}
	_ = os.Chmod(dest, 0o644)
	return rel, mimeType, hash, nil
}

func (s *ImageService) upsertRecord(ctx context.Context, hash, filename, mimeType string, size int64, originalName, note string, uploaderID uint) (*models.Image, error) {
	if s.db == nil {
		return nil, apperr.New(constant.CommonInternal)
	}
	originalName = sanitizeOriginalName(originalName)
	note = truncateString(strings.TrimSpace(note), 200)

	var rec models.Image
	err := s.db.WithContext(ctx).Unscoped().Where("sha256 = ?", hash).First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		rec = models.Image{
			Filename:     filename,
			OriginalName: originalName,
			Sha256:       hash,
			MimeType:     mimeType,
			Size:         size,
			Note:         note,
			UploaderID:   uploaderID,
		}
		if err := s.db.WithContext(ctx).Create(&rec).Error; err != nil {
			return nil, apperr.Wrap(constant.StoreFileStoreFailed, err)
		}
		return &rec, nil
	}
	if err != nil {
		return nil, apperr.Wrap(constant.StoreFileStoreFailed, err)
	}

	updates := map[string]any{
		"filename":  filename,
		"mime_type": mimeType,
		"size":      size,
	}
	if originalName != "" {
		updates["original_name"] = originalName
	}
	if note != "" {
		updates["note"] = note
	}
	if uploaderID != 0 {
		updates["uploader_id"] = uploaderID
	}
	tx := s.db.WithContext(ctx).Unscoped().Model(&rec)
	if rec.DeletedAt.Valid {
		updates["deleted_at"] = nil
	}
	if err := tx.Updates(updates).Error; err != nil {
		return nil, apperr.Wrap(constant.StoreFileStoreFailed, err)
	}
	if err := s.db.WithContext(ctx).First(&rec, rec.ID).Error; err != nil {
		return nil, apperr.Wrap(constant.StoreFileStoreFailed, err)
	}
	return &rec, nil
}

func (s *ImageService) find(ctx context.Context, id uint) (*models.Image, error) {
	if id == 0 {
		return nil, apperr.New(constant.ImageNotFound)
	}
	var rec models.Image
	if err := s.db.WithContext(ctx).First(&rec, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.New(constant.ImageNotFound)
		}
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}
	return &rec, nil
}

func (s *ImageService) toResponse(rec *models.Image) response.ImageResponse {
	path := constant.DefaultImageURLPath + "/" + rec.Filename
	out := response.ImageResponse{
		ID:           rec.ID,
		Filename:     rec.Filename,
		OriginalName: rec.OriginalName,
		Path:         path,
		URL:          s.publicBase + "/" + rec.Filename,
		MimeType:     rec.MimeType,
		Size:         rec.Size,
		Note:         rec.Note,
		UploaderID:   rec.UploaderID,
		CreatedAt:    rec.CreatedAt,
		UpdatedAt:    rec.UpdatedAt,
	}
	if s.signSecret != "" {
		if _, _, signed, err := SignLocalImage(s.signSecret, s.publicBase, path, constant.ImageSignAdminTTL, time.Now()); err == nil {
			out.SignedURL = signed
		}
	}
	return out
}

func resolveImageDir(configured string) string {
	if configured == "" {
		configured = constant.DefaultImageDir
	}
	if fileExists("/app/gojxust") && configured == constant.DefaultImageDir {
		return "/app/images"
	}
	return configured
}

func resolveImagePublicBase(cfg *config.Config) string {
	if cfg == nil {
		return "https://wx.ntrun.com" + constant.DefaultImageURLPath
	}
	if base := strings.TrimRight(strings.TrimSpace(cfg.ImageBaseURL), "/"); base != "" {
		return base
	}
	scheme := strings.TrimSpace(cfg.Scheme)
	if scheme == "" {
		scheme = "https"
	}
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		host = "wx.ntrun.com"
	}
	return scheme + "://" + host + constant.DefaultImageURLPath
}

func sniffImage(b []byte) (mimeType, ext string, ok bool) {
	if len(b) >= 3 && b[0] == 0xff && b[1] == 0xd8 && b[2] == 0xff {
		return "image/jpeg", "jpg", true
	}
	if len(b) >= 8 && bytes.Equal(b[:8], []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}) {
		return "image/png", "png", true
	}
	if len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP" {
		return "image/webp", "webp", true
	}
	if len(b) >= 6 && (string(b[:6]) == "GIF87a" || string(b[:6]) == "GIF89a") {
		return "image/gif", "gif", true
	}
	return "", "", false
}

func pathInside(root, target string) bool {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func sanitizeOriginalName(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	name = strings.ReplaceAll(name, "\x00", "")
	if name == "." || name == ".." {
		return ""
	}
	return truncateString(name, 256)
}

func truncateString(s string, max int) string {
	if max <= 0 || s == "" {
		return s
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max])
}
