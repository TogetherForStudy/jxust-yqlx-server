package services

import (
	"context"
	"math/rand"
	"strings"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"

	"gorm.io/gorm"
)

const (
	FailRateDefaultPageSize = 10
	FailRateMaxPageSize     = 50
	FailRateMaxWindow       = 50
)

var failRateLikeEscaper = strings.NewReplacer(
	"!", "!!",
	"%", "!%",
	"_", "!_",
)

type FailRateService struct {
	db *gorm.DB
}

func NewFailRateService(db *gorm.DB) *FailRateService {
	return &FailRateService{db: db}
}

func escapeFailRateLike(keyword string) string {
	return "%" + failRateLikeEscaper.Replace(keyword) + "%"
}

func buildFailRateSearchQuery(db *gorm.DB, keyword string) *gorm.DB {
	query := db.Model(&models.FailRate{})
	trimmed := strings.TrimSpace(keyword)
	if trimmed != "" {
		query = query.Where("course_name LIKE ? ESCAPE '!'", escapeFailRateLike(trimmed))
	}
	return query
}

// resolveFailRateSearchWindow 计算安全的分页窗口，限制单页大小和最大可翻页深度（最多返回前 50 条）
func resolveFailRateSearchWindow(page, size int) (offset, limit, clampedPage, clampedSize int, outOfRange bool) {
	pagination := utils.GetPaginationWithLimit(page, size, FailRateDefaultPageSize, FailRateMaxPageSize)
	if pagination.Page > FailRateMaxWindow || pagination.Offset < 0 || pagination.Offset >= FailRateMaxWindow {
		return pagination.Offset, 0, pagination.Page, pagination.Size, true
	}
	limit = pagination.Size
	if remaining := FailRateMaxWindow - pagination.Offset; limit > remaining {
		limit = remaining
	}
	return pagination.Offset, limit, pagination.Page, pagination.Size, false
}

// Semesters 返回关键词匹配的所有学期，不受分页窗口和已选学期限制。
func (s *FailRateService) Semesters(ctx context.Context, keyword string) ([]string, error) {
	var semesters []string
	err := buildFailRateSearchQuery(s.db.WithContext(ctx), keyword).
		Where("semester <> ''").Distinct("semester").Order("semester DESC").Pluck("semester", &semesters).Error
	if err != nil {
		return nil, apperr.Wrap(constant.FailRateQueryFailed, err)
	}
	return semesters, nil
}

// Search 按课程名关键词分页查询，默认按 failrate 降序，单次查询窗口最多暴露前 50 条
func (s *FailRateService) Search(ctx context.Context, keyword, semester string, page, size int) ([]models.FailRate, int64, error) {
	var list []models.FailRate
	var total int64

	query := buildFailRateSearchQuery(s.db.WithContext(ctx), keyword)

	if semester != "" {
		query = query.Where("semester = ?", semester)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, apperr.Wrap(constant.FailRateQueryFailed, err)
	}
	if total > FailRateMaxWindow {
		total = FailRateMaxWindow
	}

	offset, limit, _, _, outOfRange := resolveFailRateSearchWindow(page, size)
	if outOfRange || total == 0 {
		return []models.FailRate{}, total, nil
	}

	if err := query.Order("fail_rate DESC, id ASC").
		Offset(offset).
		Limit(limit).
		Find(&list).Error; err != nil {
		return nil, 0, apperr.Wrap(constant.FailRateQueryFailed, err)
	}

	return list, total, nil
}

// Rand 获取随机 N 条（无筛选）- 全表均匀抽样，避免使用 ORDER BY RAND()
func (s *FailRateService) Rand(ctx context.Context, limit int) ([]models.FailRate, error) {
	if limit <= 0 {
		limit = 10
	}

	// 1. 获取总记录数
	var total int64
	if err := s.db.WithContext(ctx).Model(&models.FailRate{}).Count(&total).Error; err != nil {
		return nil, apperr.Wrap(constant.FailRateQueryFailed, err)
	}

	// 如果总数不够，直接返回所有记录
	if total <= int64(limit) {
		var list []models.FailRate
		if err := s.db.WithContext(ctx).Model(&models.FailRate{}).Find(&list).Error; err != nil {
			return nil, apperr.Wrap(constant.FailRateQueryFailed, err)
		}
		return list, nil
	}

	// 2. 生成不重复的随机偏移集合，从全表均匀抽样 N 条
	uniqueOffsets := make(map[int]struct{}, limit)
	maxIndex := int(total) - 1
	for len(uniqueOffsets) < limit {
		idx := rand.Intn(maxIndex + 1)
		uniqueOffsets[idx] = struct{}{}
	}

	list := make([]models.FailRate, 0, limit)
	for offset := range uniqueOffsets {
		var item models.FailRate
		if err := s.db.WithContext(ctx).Model(&models.FailRate{}).
			Order("id").
			Offset(offset).
			Limit(1).
			Find(&item).Error; err != nil {
			return nil, apperr.Wrap(constant.FailRateQueryFailed, err)
		}
		list = append(list, item)
	}

	return list, nil
}
