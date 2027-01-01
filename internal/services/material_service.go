package services

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"

	"gorm.io/gorm"
)

type MaterialService struct {
	db       *gorm.DB
	hotWords readSnapshot[response.HotWordsResponse]
	totalTop readSnapshot[response.MaterialListResponse]
	weekTop  readSnapshot[response.MaterialListResponse]

	searchMu sync.Mutex
	searches []*materialSearch
}

func NewMaterialService(db *gorm.DB) *MaterialService {
	return &MaterialService{
		db:       db,
		hotWords: readSnapshot[response.HotWordsResponse]{staleFor: constant.MaterialRefreshGrace},
		totalTop: readSnapshot[response.MaterialListResponse]{staleFor: constant.MaterialRefreshGrace},
		weekTop:  readSnapshot[response.MaterialListResponse]{staleFor: constant.MaterialRefreshGrace},
	}
}

// ==================== 资料管理 ====================

// GetMaterialList 获取资料列表（按热度排序）
func (s *MaterialService) GetMaterialList(ctx context.Context, req *request.MaterialListRequest) ([]response.MaterialListResponse, int64, error) {
	var materials []response.MaterialListResponse
	var total int64

	// 获取总数（简单 COUNT DISTINCT md5，避免执行 materialPublicQuery 的 JOIN+子查询）
	countQuery := s.db.WithContext(ctx).Model(&models.Material{}).Select("COUNT(DISTINCT md5)")
	if req.CategoryID != nil {
		countQuery = countQuery.Where("category_id = ?", *req.CategoryID)
	}
	if err := countQuery.Scan(&total).Error; err != nil {
		return nil, 0, apperr.Wrap(constant.CommonInternal, fmt.Errorf("获取资料总数失败: %w", err))
	}

	offset := (req.Page - 1) * req.PageSize
	if int64(offset) >= total {
		return nil, total, nil
	}

	order := "COALESCE(MAX(material_desc_stats.total_hotness), 0) DESC, materials.id DESC"
	if req.SortBy == "time" {
		order = "materials.created_at DESC, materials.id DESC"
	}
	query := s.materialPublicQuery(ctx, req.CategoryID)
	if err := query.Order(order).Offset(offset).Limit(req.PageSize).Scan(&materials).Error; err != nil {
		return nil, 0, apperr.Wrap(constant.CommonInternal, fmt.Errorf("获取资料列表失败: %w", err))
	}

	return materials, total, nil
}

// GetMaterialByMD5 根据MD5获取资料详情
func (s *MaterialService) GetMaterialByMD5(ctx context.Context, md5 string, userID *uint) (*response.MaterialDetailResponse, error) {
	var material models.Material
	if err := s.db.WithContext(ctx).Where("md5 = ?", md5).Preload("Category").Preload("Desc").First(&material).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperr.New(constant.MaterialNotFound)
		}
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("获取资料详情失败: %w", err))
	}

	// 使用预加载的资料描述
	var desc models.MaterialDesc
	if material.Desc != nil {
		desc = *material.Desc
	}

	// 获取用户评分（如果用户已登录）
	var userRating *int
	if userID != nil {
		var log models.MaterialLog
		err := s.db.WithContext(ctx).Model(&models.MaterialLog{}).Select("rating").Where("user_id = ? AND material_md5 = ? AND type = ?",
			*userID, md5, models.MaterialLogTypeRating).First(&log).Error
		if err == nil && log.Rating != nil {
			userRating = log.Rating
		}
	}

	// 构建完整响应
	return &response.MaterialDetailResponse{
		ID:            material.ID,
		MD5:           material.MD5,
		FileName:      material.FileName,
		FileSize:      material.FileSize,
		CategoryID:    material.CategoryID,
		CategoryName:  material.Category.Name,
		CategoryPath:  s.buildCategoryPath(ctx, material.CategoryID),
		Tags:          desc.Tags,
		Description:   desc.Description,
		ExternalLink:  desc.ExternalLink,
		TotalHotness:  desc.TotalHotness,
		ViewCount:     desc.ViewCount,
		DownloadCount: desc.DownloadCount,
		Rating:        desc.Rating,
		RatingCount:   desc.RatingCount,
		UserRating:    userRating,
		IsRecommended: desc.IsRecommended,
		CreatedAt:     material.CreatedAt,
	}, nil
}

// DeleteMaterial 删除资料（管理员）
func (s *MaterialService) DeleteMaterial(ctx context.Context, md5 string) error {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 删除资料
		if err := tx.Where("md5 = ?", md5).Delete(&models.Material{}).Error; err != nil {
			return apperr.Wrap(constant.CommonInternal, fmt.Errorf("删除资料失败: %w", err))
		}

		// 删除资料描述
		if err := tx.Where("md5 = ?", md5).Delete(&models.MaterialDesc{}).Error; err != nil {
			return apperr.Wrap(constant.CommonInternal, fmt.Errorf("删除资料描述失败: %w", err))
		}

		// 删除资料日志
		if err := tx.Where("material_md5 = ?", md5).Delete(&models.MaterialLog{}).Error; err != nil {
			return apperr.Wrap(constant.CommonInternal, fmt.Errorf("删除资料日志失败: %w", err))
		}
		return nil
	})
	if err == nil {
		s.clearMaterialLists()
	}
	return err
}

type materialSearchRow struct {
	response.MaterialListResponse `gorm:"embedded"`
	Total                         int64
}

type materialSearch struct {
	pattern string
	rows    readSnapshot[materialSearchRow]
}

// 只保留最近加入的有限个搜索词，分页大小不同的请求也能复用前 50 条。
func (s *MaterialService) searchSnapshot(pattern string) *readSnapshot[materialSearchRow] {
	s.searchMu.Lock()
	defer s.searchMu.Unlock()
	for _, search := range s.searches {
		if search.pattern == pattern {
			return &search.rows
		}
	}
	if len(s.searches) >= constant.MaterialSearchCacheSize {
		s.searches = slices.Delete(s.searches, 0, 1)
	}
	search := &materialSearch{pattern: pattern}
	s.searches = append(s.searches, search)
	return &search.rows
}

// SearchMaterials 搜索资料。只复用公共结果，用户搜索行为仍由调用方逐次记录。
func (s *MaterialService) SearchMaterials(ctx context.Context, req *request.MaterialSearchRequest) (*response.MaterialSearchResponse, error) {
	pattern := "%" + req.Keywords + "%"
	offset := (req.Page - 1) * req.PageSize
	load := func(ctx context.Context, limit int) ([]materialSearchRow, error) {
		var rows []materialSearchRow
		// 在去重后、分页前计数，避免每个关键词执行两遍全库模糊匹配。
		err := s.materialSearchQuery(ctx, pattern).
			Select(materialListColumns() + ", COUNT(*) OVER() AS total").
			Order("COALESCE(MAX(material_desc_stats.total_hotness), 0) DESC, materials.id DESC").
			Offset(offset).Limit(limit).Scan(&rows).Error
		return rows, err
	}

	var rows []materialSearchRow
	var err error
	if req.Page == 1 && req.PageSize > 0 && req.PageSize <= constant.MaterialCacheRowLimit {
		rows, err = cachedMaterialList(ctx, s.searchSnapshot(pattern), req.PageSize, constant.MaterialListTTL, load)
	} else {
		rows, err = load(ctx, req.PageSize)
	}
	if err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("搜索资料失败: %w", err))
	}

	result := &response.MaterialSearchResponse{Page: req.Page, PageSize: req.PageSize, Keywords: req.Keywords}
	if len(rows) > 0 {
		result.Total = rows[0].Total
		result.Materials = make([]response.MaterialListResponse, len(rows))
		for i, row := range rows {
			result.Materials[i] = row.MaterialListResponse
		}
	} else if offset > 0 {
		// 越界页没有可读取窗口计数的行。
		matches := s.materialSearchQuery(ctx, pattern).Select("materials.id")
		if err := s.db.WithContext(ctx).Table("(?) AS matches_page", matches).Count(&result.Total).Error; err != nil {
			return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("获取搜索结果总数失败: %w", err))
		}
	}
	return result, nil
}

// GetTopMaterials 获取TOP热门资料
func (s *MaterialService) GetTopMaterials(ctx context.Context, req *request.TopMaterialsRequest) ([]response.MaterialListResponse, error) {
	return s.topMaterials(ctx, req, 0)
}

func (s *MaterialService) topMaterials(ctx context.Context, req *request.TopMaterialsRequest, ahead time.Duration) ([]response.MaterialListResponse, error) {
	ranking := &s.totalTop
	ttl := constant.MaterialTotalTopTTL
	column := "material_desc_stats.total_hotness"
	if req.Type == 7 {
		ranking = &s.weekTop
		ttl = constant.MaterialWeekTopTTL
		column = "material_desc_stats.period_hotness"
	}
	return materialSnapshot(ctx, ranking, req.Limit, ttl, ahead, func(ctx context.Context, limit int) ([]response.MaterialListResponse, error) {
		var rows []response.MaterialListResponse
		if err := s.materialPublicQuery(ctx, nil).
			Where(column+" >= ?", 1).
			Order("MAX(" + column + ") DESC, materials.id DESC").
			Limit(limit).Scan(&rows).Error; err != nil {
			return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("获取热门资料失败: %w", err))
		}
		return rows, nil
	})
}

// 每种列表只缓存前 50 条。不同 limit 复用同一份快照，MCP 的大请求仍按原数目查询。
func cachedMaterialList[T any](ctx context.Context, ranking *readSnapshot[T], limit int, ttl time.Duration, load func(context.Context, int) ([]T, error)) ([]T, error) {
	return materialSnapshot(ctx, ranking, limit, ttl, 0, load)
}

func materialSnapshot[T any](ctx context.Context, ranking *readSnapshot[T], limit int, ttl, ahead time.Duration, load func(context.Context, int) ([]T, error)) ([]T, error) {
	if limit <= 0 || limit > constant.MaterialCacheRowLimit {
		return load(ctx, limit)
	}
	rows, err := ranking.refresh(ctx, ttl, ahead, func(ctx context.Context) ([]T, error) {
		return load(ctx, constant.MaterialCacheRowLimit)
	})
	return slices.Clone(rows[:min(limit, len(rows))]), err
}

// WarmMaterialLists 只预热固定的三个公共榜单。依次回源，避免同时做多次全表聚合。
func (s *MaterialService) WarmMaterialLists(ctx context.Context) error {
	const limit = constant.MaterialCacheRowLimit
	const ahead = constant.MaterialRefreshAhead
	_, words := materialSnapshot(ctx, &s.hotWords, limit, constant.MaterialHotWordsTTL, ahead, s.loadHotWords)
	_, total := s.topMaterials(ctx, &request.TopMaterialsRequest{Limit: limit}, ahead)
	_, week := s.topMaterials(ctx, &request.TopMaterialsRequest{Limit: limit, Type: 7}, ahead)
	return errors.Join(words, total, week)
}

func (s *MaterialService) clearMaterialLists() {
	s.totalTop.clear()
	s.weekTop.clear()
	s.searchMu.Lock()
	s.searches = nil
	s.searchMu.Unlock()
}

// ==================== 资料描述管理 ====================

// UpdateMaterialDesc 更新资料描述（管理员，不存在时自动创建）
func (s *MaterialService) UpdateMaterialDesc(ctx context.Context, md5 string, req *request.MaterialDescUpdateRequest) error {
	// 检查记录是否存在
	var existing models.MaterialDesc
	err := s.db.WithContext(ctx).Model(&models.MaterialDesc{}).Select("md5").Where("md5 = ?", md5).First(&existing).Error

	if err == gorm.ErrRecordNotFound {
		// 记录不存在，创建新记录
		desc := models.MaterialDesc{
			MD5:       md5,
			UpdatedAt: time.Now(),
		}

		// 设置字段值
		if req.Tags != nil {
			desc.Tags = *req.Tags
		}
		if req.Description != nil {
			desc.Description = *req.Description
		}
		if req.ExternalLink != nil {
			desc.ExternalLink = *req.ExternalLink
		}
		if req.IsRecommended != nil {
			desc.IsRecommended = *req.IsRecommended
		}

		if err := s.db.WithContext(ctx).Create(&desc).Error; err != nil {
			return apperr.Wrap(constant.CommonInternal, fmt.Errorf("创建资料描述失败: %w", err))
		}
		s.clearMaterialLists()
		return nil
	} else if err != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询资料描述失败: %w", err))
	}

	// 记录存在，更新记录
	updates := make(map[string]interface{})

	if req.Tags != nil {
		updates["tags"] = *req.Tags
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.ExternalLink != nil {
		updates["external_link"] = *req.ExternalLink
	}
	if req.IsRecommended != nil {
		updates["is_recommended"] = *req.IsRecommended
	}
	updates["updated_at"] = time.Now()

	if err := s.db.WithContext(ctx).Model(&models.MaterialDesc{}).Where("md5 = ?", md5).Updates(updates).Error; err != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("更新资料描述失败: %w", err))
	}
	s.clearMaterialLists()
	return nil
}

// GetMaterialDesc 获取资料描述
func (s *MaterialService) GetMaterialDesc(ctx context.Context, md5 string) (*response.MaterialDescResponse, error) {
	var desc models.MaterialDesc
	if err := s.db.WithContext(ctx).Model(&models.MaterialDesc{}).Where("md5 = ?", md5).First(&desc).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperr.New(constant.MaterialDescriptionNotFound)
		}
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询资料描述失败: %w", err))
	}

	return &response.MaterialDescResponse{
		MD5:           desc.MD5,
		Tags:          desc.Tags,
		Description:   desc.Description,
		ExternalLink:  desc.ExternalLink,
		TotalHotness:  desc.TotalHotness,
		PeriodHotness: desc.PeriodHotness,
		ViewCount:     desc.ViewCount,
		DownloadCount: desc.DownloadCount,
		Rating:        desc.Rating,
		RatingCount:   desc.RatingCount,
		IsRecommended: desc.IsRecommended,
		UpdatedAt:     desc.UpdatedAt,
	}, nil
}

// ==================== 分类管理 ====================

// GetCategoriesByParent 通过上级分类ID获取分类（只获取第一层子分类）
func (s *MaterialService) GetCategoriesByParent(ctx context.Context, parentID *uint) ([]response.MaterialCategoryResponse, error) {
	var categories []models.MaterialCategory

	query := s.db.WithContext(ctx).Order("sort ASC, name ASC")
	if parentID != nil {
		query = query.Where("parent_id = ?", *parentID)
	} else {
		query = query.Where("parent_id = 0")
	}

	if err := query.Find(&categories).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("获取分类失败: %w", err))
	}

	// 批量查询所有分类的资料数量
	var categoryIDs []uint
	for _, category := range categories {
		categoryIDs = append(categoryIDs, category.ID)
	}

	// 批量统计资料数量
	var countResults []struct {
		CategoryID    uint  `gorm:"column:category_id"`
		MaterialCount int64 `gorm:"column:material_count"`
	}
	if len(categoryIDs) > 0 {
		s.db.WithContext(ctx).Model(&models.Material{}).
			Select("category_id, COUNT(*) as material_count").
			Where("category_id IN ?", categoryIDs).
			Group("category_id").
			Scan(&countResults)
	}

	// 创建映射
	countMap := make(map[uint]int64)
	for _, result := range countResults {
		countMap[result.CategoryID] = result.MaterialCount
	}

	// 转换为响应格式
	var result []response.MaterialCategoryResponse
	for _, category := range categories {
		materialCount := countMap[category.ID] // 默认为0

		item := response.MaterialCategoryResponse{
			ID:            category.ID,
			Name:          category.Name,
			ParentID:      category.ParentID,
			Level:         category.Level,
			Sort:          category.Sort,
			CreatedAt:     category.CreatedAt,
			MaterialCount: int(materialCount),
		}

		result = append(result, item)
	}

	return result, nil
}

// ==================== 资料日志管理 ====================

// CreateMaterialLog 创建资料日志
func (s *MaterialService) CreateMaterialLog(ctx context.Context, userID uint, req *request.MaterialLogCreateRequest) error {
	// 对于查看、下载和搜索行为，如果同一用户的相同记录已存在，则增加count
	if req.Type == int(models.MaterialLogTypeView) || req.Type == int(models.MaterialLogTypeDownload) {
		// 查看和下载：按用户ID + 资料MD5 + 类型查找
		var existingLog models.MaterialLog
		err := s.db.WithContext(ctx).Select("id").Where("user_id = ? AND material_md5 = ? AND type = ?",
			userID, req.MaterialMD5, req.Type).First(&existingLog).Error

		if err == nil {
			// 记录已存在，增加count
			if err := s.db.WithContext(ctx).Model(&existingLog).UpdateColumn("count", gorm.Expr("count + 1")).Error; err != nil {
				return apperr.Wrap(constant.CommonInternal, fmt.Errorf("更新日志计数失败: %w", err))
			}
		} else if err == gorm.ErrRecordNotFound {
			// 记录不存在，创建新记录，初始count为1
			log := models.MaterialLog{
				UserID:      userID,
				Type:        models.MaterialLogType(req.Type),
				MaterialMD5: req.MaterialMD5,
				Count:       1,
				CreatedAt:   time.Now(),
			}
			if err := s.db.WithContext(ctx).Create(&log).Error; err != nil {
				return apperr.Wrap(constant.CommonInternal, fmt.Errorf("创建日志失败: %w", err))
			}
		} else {
			return apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询日志失败: %w", err))
		}
	} else if req.Type == int(models.MaterialLogTypeSearch) {
		// 搜索：按用户ID + 关键词 + 类型查找
		var existingLog models.MaterialLog
		err := s.db.WithContext(ctx).Select("id").Where("user_id = ? AND keywords = ? AND type = ?",
			userID, req.Keywords, req.Type).First(&existingLog).Error

		if err == nil {
			// 记录已存在，增加count
			if err := s.db.WithContext(ctx).Model(&existingLog).UpdateColumn("count", gorm.Expr("count + 1")).Error; err != nil {
				return apperr.Wrap(constant.CommonInternal, fmt.Errorf("更新日志计数失败: %w", err))
			}
		} else if err == gorm.ErrRecordNotFound {
			// 记录不存在，创建新记录，初始count为1
			log := models.MaterialLog{
				UserID:    userID,
				Type:      models.MaterialLogType(req.Type),
				Keywords:  req.Keywords,
				Count:     1,
				CreatedAt: time.Now(),
			}
			if err := s.db.WithContext(ctx).Create(&log).Error; err != nil {
				return apperr.Wrap(constant.CommonInternal, fmt.Errorf("创建日志失败: %w", err))
			}
		} else {
			return apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询日志失败: %w", err))
		}
	} else {
		// 评分行为，每次都创建新记录（或在RateMaterial中处理更新）
		log := models.MaterialLog{
			UserID:      userID,
			Type:        models.MaterialLogType(req.Type),
			MaterialMD5: req.MaterialMD5,
			Rating:      req.Rating,
			Count:       1,
			CreatedAt:   time.Now(),
		}

		if err := s.db.WithContext(ctx).Create(&log).Error; err != nil {
			return apperr.Wrap(constant.CommonInternal, fmt.Errorf("创建日志失败: %w", err))
		}
	}

	// 如果是评分，更新资料描述的评分统计
	if req.Type == int(models.MaterialLogTypeRating) && req.Rating != nil && req.MaterialMD5 != "" {
		if err := s.updateMaterialRating(ctx, req.MaterialMD5, *req.Rating); err != nil {
			// 评分统计更新失败不影响日志创建
			fmt.Printf("更新评分统计失败: %v", err)
		}
	}

	// 如果是查看或下载，增加相应计数（不存在则创建）
	if req.MaterialMD5 != "" {
		if req.Type == int(models.MaterialLogTypeView) {
			s.ensureDescExists(ctx, req.MaterialMD5)
			s.db.WithContext(ctx).Model(&models.MaterialDesc{}).Where("md5 = ?", req.MaterialMD5).
				UpdateColumn("view_count", gorm.Expr("view_count + 1"))
		} else if req.Type == int(models.MaterialLogTypeDownload) {
			s.ensureDescExists(ctx, req.MaterialMD5)
			s.db.WithContext(ctx).Model(&models.MaterialDesc{}).Where("md5 = ?", req.MaterialMD5).
				UpdateColumn("download_count", gorm.Expr("download_count + 1"))
			s.clearMaterialLists()
		}
	}

	return nil
}

// RateMaterial 为资料评分
func (s *MaterialService) RateMaterial(ctx context.Context, userID uint, md5 string, rating int) error {
	// 检查用户是否已经对该资料评过分
	var existingLog models.MaterialLog
	err := s.db.WithContext(ctx).Model(&models.MaterialLog{}).Where("user_id = ? AND material_md5 = ? AND type = ?",
		userID, md5, models.MaterialLogTypeRating).First(&existingLog).Error

	if err == nil {
		// 已评分，更新评分
		existingLog.Rating = &rating
		if err := s.db.WithContext(ctx).Save(&existingLog).Error; err != nil {
			return apperr.Wrap(constant.CommonInternal, fmt.Errorf("更新评分失败: %w", err))
		}
	} else if err == gorm.ErrRecordNotFound {
		// 未评分，创建新评分
		req := &request.MaterialLogCreateRequest{
			Type:        int(models.MaterialLogTypeRating),
			MaterialMD5: md5,
			Rating:      &rating,
		}
		return s.CreateMaterialLog(ctx, userID, req)
	} else {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询评分记录失败: %w", err))
	}

	// 重新计算平均评分
	return s.updateMaterialRating(ctx, md5, rating)
}

// GetHotWords 获取搜索热词
func (s *MaterialService) GetHotWords(ctx context.Context, limit int) ([]response.HotWordsResponse, error) {
	return cachedMaterialList(ctx, &s.hotWords, limit, constant.MaterialHotWordsTTL, s.loadHotWords)
}

func (s *MaterialService) loadHotWords(ctx context.Context, limit int) ([]response.HotWordsResponse, error) {
	var rows []response.HotWordsResponse
	if err := s.db.WithContext(ctx).Model(&models.MaterialLog{}).
		Select("keywords, SUM(count) AS count").
		Where("type = ? AND keywords != ''", models.MaterialLogTypeSearch).
		Group("keywords").
		Having("COUNT(DISTINCT user_id) >= ?", 50).
		Order("count DESC, keywords ASC").
		Limit(limit).Scan(&rows).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("获取热词失败: %w", err))
	}
	return rows, nil
}

// ==================== 定时任务相关 ====================

// CalculateHotness 计算热度（定时任务调用）
func (s *MaterialService) CalculateHotness(ctx context.Context) error {
	// 一次聚合同时计算总热度和七日热度，只更新已有且未删除的描述。
	weights := gorm.Expr("CASE type WHEN ? THEN count WHEN ? THEN count * 3 WHEN ? THEN count * 2 ELSE 0 END",
		models.MaterialLogTypeView, models.MaterialLogTypeDownload, models.MaterialLogTypeRating)
	now := time.Now()
	scores := s.db.WithContext(ctx).Model(&models.MaterialLog{}).
		Select("material_md5, SUM(?) AS total, SUM(CASE WHEN created_at >= ? THEN ? ELSE 0 END) AS recent",
			weights, now.AddDate(0, 0, -7), weights).
		Where("material_md5 != ''").
		Group("material_md5")

	err := s.db.WithContext(ctx).Exec(`
		UPDATE material_descs AS d JOIN (?) AS scores ON scores.material_md5 = d.md5
		SET d.total_hotness = scores.total, d.period_hotness = scores.recent, d.updated_at = ?
		WHERE d.deleted_at IS NULL`, scores, now).Error
	if err != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("更新资料热度失败: %w", err))
	}
	s.clearMaterialLists()
	return nil
}

// ==================== 私有辅助方法 ====================

func (s *MaterialService) materialPublicQuery(ctx context.Context, categoryID *uint) *gorm.DB {
	canonicalMaterials := s.db.WithContext(ctx).Model(&models.Material{}).
		Select("MAX(id) AS id").
		Group("md5")
	if categoryID != nil {
		canonicalMaterials = canonicalMaterials.Where("category_id = ?", *categoryID)
	}

	// 对选中的资料按主键聚合，兼容历史重复描述，避免每个分类都扫描整张描述表。
	return s.db.WithContext(ctx).Model(&models.Material{}).
		Select(materialListColumns()).
		Joins("JOIN (?) AS canonical_materials ON canonical_materials.id = materials.id", canonicalMaterials).
		Joins("LEFT JOIN material_descs AS material_desc_stats ON materials.md5 = material_desc_stats.md5 AND material_desc_stats.deleted_at IS NULL").
		Group("materials.id")
}

func materialListColumns() string {
	return `materials.id, materials.md5, materials.file_name, materials.file_size,
		materials.category_id, materials.created_at, MAX(material_desc_stats.tags) AS tags,
		MAX(material_desc_stats.total_hotness) AS total_hotness,
		MAX(material_desc_stats.period_hotness) AS period_hotness,
		MAX(material_desc_stats.download_count) AS download_count`
}

func (s *MaterialService) materialSearchQuery(ctx context.Context, searchPattern string) *gorm.DB {
	categoryMatches := s.db.WithContext(ctx).Model(&models.Material{}).
		Select("materials.md5").
		Joins("JOIN material_categories ON materials.category_id = material_categories.id").
		Where("material_categories.name LIKE ?", searchPattern).
		Group("materials.md5")

	return s.materialPublicQuery(ctx, nil).
		Joins("LEFT JOIN (?) AS material_category_matches ON material_category_matches.md5 = materials.md5", categoryMatches).
		Where("materials.file_name LIKE ? OR material_desc_stats.tags LIKE ? OR material_desc_stats.description LIKE ? OR material_category_matches.md5 IS NOT NULL",
			searchPattern, searchPattern, searchPattern)
}

// buildCategoryPath 构建分类路径字符串
func (s *MaterialService) buildCategoryPath(ctx context.Context, categoryID uint) string {
	path := s.getCategoryPath(ctx, categoryID)
	var names []string
	for _, category := range path {
		names = append(names, category.Name)
	}
	return strings.Join(names, " > ")
}

// getCategoryPath 获取分类路径数组
func (s *MaterialService) getCategoryPath(ctx context.Context, categoryID uint) []response.MaterialCategoryResponse {
	var path []response.MaterialCategoryResponse
	var currentID uint = categoryID

	for currentID > 0 {
		var category models.MaterialCategory
		if err := s.db.WithContext(ctx).First(&category, currentID).Error; err != nil {
			break
		}

		pathItem := response.MaterialCategoryResponse{
			ID:        category.ID,
			Name:      category.Name,
			ParentID:  category.ParentID,
			Level:     category.Level,
			Sort:      category.Sort,
			CreatedAt: category.CreatedAt,
		}

		path = append([]response.MaterialCategoryResponse{pathItem}, path...)
		currentID = category.ParentID
	}

	return path
}

// updateMaterialRating 更新资料评分统计
func (s *MaterialService) updateMaterialRating(ctx context.Context, md5 string, newRating int) error {
	// 确保描述记录存在
	s.ensureDescExists(ctx, md5)

	// 计算平均评分
	var result struct {
		AvgRating float64
		Count     int64
	}

	if err := s.db.WithContext(ctx).Model(&models.MaterialLog{}).
		Select("AVG(CAST(rating AS DECIMAL(3,2))) as avg_rating, COUNT(*) as count").
		Where("material_md5 = ? AND type = ? AND rating IS NOT NULL", md5, models.MaterialLogTypeRating).
		Scan(&result).Error; err != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("计算平均评分失败: %w", err))
	}

	// 更新资料描述的评分信息
	if err := s.db.WithContext(ctx).Model(&models.MaterialDesc{}).Where("md5 = ?", md5).Updates(map[string]interface{}{
		"rating":       result.AvgRating,
		"rating_count": result.Count,
		"updated_at":   time.Now(),
	}).Error; err != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("更新评分信息失败: %w", err))
	}
	return nil
}

// ensureDescExists 确保资料描述记录存在，不存在则创建
func (s *MaterialService) ensureDescExists(ctx context.Context, md5 string) {
	var existing models.MaterialDesc
	err := s.db.WithContext(ctx).Model(&models.MaterialDesc{}).Select("md5").Where("md5 = ?", md5).First(&existing).Error

	if err == gorm.ErrRecordNotFound {
		// 记录不存在，创建默认记录
		desc := models.MaterialDesc{
			MD5:       md5,
			UpdatedAt: time.Now(),
		}
		s.db.WithContext(ctx).Create(&desc)
	}
}
