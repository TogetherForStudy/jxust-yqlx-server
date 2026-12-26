package services

import (
	"context"
	"slices"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"

	json "github.com/bytedance/sonic"
	"gorm.io/gorm"
)

type ContributionService struct {
	db            *gorm.DB
	pointsService *PointsService
}

func NewContributionService(db *gorm.DB, pointsService *PointsService) *ContributionService {
	return &ContributionService{
		db:            db,
		pointsService: pointsService,
	}
}

// CreateContribution 创建投稿
func (s *ContributionService) CreateContribution(ctx context.Context, userID uint, req *request.CreateContributionRequest) error {

	content, err := PrepareNotificationContent(req.Content)
	if err != nil {
		return err
	}

	// 序列化分类
	categoriesJSON, err := json.Marshal(req.Categories)
	if err != nil {
		return apperr.Wrap(constant.CommonInternal, err)
	}

	// 创建投稿
	contribution := models.UserContribution{
		UserID:     userID,
		Title:      req.Title,
		Content:    content,
		Categories: categoriesJSON,
		Status:     models.UserContributionStatusPending,
	}

	if err := s.db.WithContext(ctx).Create(&contribution).Error; err != nil {
		return apperr.Wrap(constant.CommonInternal, err)
	}

	return nil
}

// GetContributions 获取投稿列表
func (s *ContributionService) GetContributions(ctx context.Context, userID uint, req *request.GetContributionsRequest) (*response.PageResponse, error) {
	var contributions []models.UserContribution
	var total int64

	// 构建查询
	query := s.db.WithContext(ctx).Model(&models.UserContribution{})

	// 普通用户只能看自己的投稿
	userRoleTags := utils.GetUserRoles(ctx)
	if !slices.Contains(userRoleTags, constant.RoleTagOperator) && !slices.Contains(userRoleTags, constant.RoleTagAdmin) {
		query = query.Where("user_id = ?", userID)
	} else if req.UserID != nil {
		// 管理员可以按用户ID过滤
		query = query.Where("user_id = ?", *req.UserID)
	}

	// 状态过滤
	if req.Status != nil {
		query = query.Where("status = ?", *req.Status)
	}

	// 获取总数
	if err := query.Count(&total).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	// 分页查询并预加载关联关系
	offset := (req.Page - 1) * req.Size
	if err := query.Order("created_at DESC").
		Offset(offset).
		Limit(req.Size).
		Preload("User", func(db *gorm.DB) *gorm.DB {
			return db.Select("id, nickname")
		}).
		Preload("Reviewer", func(db *gorm.DB) *gorm.DB {
			return db.Select("id, nickname")
		}).
		Preload("Notification", func(db *gorm.DB) *gorm.DB {
			return db.Omit("Content")
		}).
		Find(&contributions).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}
	contributionResponses, err := s.contributionResponses(ctx, contributions)
	if err != nil {
		return nil, err
	}

	return &response.PageResponse{
		Data:  contributionResponses,
		Total: total,
		Page:  req.Page,
		Size:  req.Size,
	}, nil
}

// GetContributionByID 根据ID获取投稿详情
func (s *ContributionService) GetContributionByID(ctx context.Context, contributionID uint, userID uint) (*response.ContributionResponse, error) {
	var contribution models.UserContribution
	if err := s.db.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id, nickname")
	}).Preload("Reviewer", func(db *gorm.DB) *gorm.DB {
		return db.Select("id, nickname")
	}).Preload("Notification", func(db *gorm.DB) *gorm.DB {
		return db.Omit("Content")
	}).WithContext(ctx).First(&contribution, contributionID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperr.New(constant.ContributionNotFound)
		}
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	// 普通用户试图请求其他ID时候禁止
	userRoleTags := utils.GetUserRoles(ctx)
	if !slices.Contains(userRoleTags, constant.RoleTagOperator) && !slices.Contains(userRoleTags, constant.RoleTagAdmin) && contribution.UserID != userID {
		return nil, apperr.New(constant.ContributionForbidden)
	}

	items, err := s.contributionResponses(ctx, []models.UserContribution{contribution})
	if err != nil {
		return nil, err
	}
	return &items[0], nil
}

// ReviewContribution 审核投稿
func (s *ContributionService) ReviewContribution(ctx context.Context, contributionID uint, reviewerID uint, req *request.ReviewContributionRequest) error {

	// 查找投稿
	var contribution models.UserContribution
	if err := s.db.WithContext(ctx).First(&contribution, contributionID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return apperr.New(constant.ContributionNotFound)
		}
		return apperr.Wrap(constant.CommonInternal, err)
	}

	// 检查状态
	if contribution.Status != models.UserContributionStatusPending {
		return apperr.New(constant.ContributionReviewStatusInvalid)
	}

	// 开启事务
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now()

		// 更新投稿状态
		updates := map[string]interface{}{
			"status":      models.UserContributionStatus(req.Status),
			"reviewer_id": reviewerID,
			"reviewed_at": &now,
		}

		// 如果提供了审核备注，则更新
		if req.ReviewNote != nil {
			updates["review_note"] = *req.ReviewNote
		}

		if req.Status == 2 { // 采纳
			// 如果提供了积分，则更新
			if req.Points != nil {
				updates["points_awarded"] = *req.Points
			}

			// 创建通知
			var title, content string
			if req.Title != nil {
				title = *req.Title
			} else {
				title = contribution.Title
			}
			if req.Content != nil {
				content = *req.Content
			} else {
				content = contribution.Content
			}
			content, err := PrepareNotificationContent(content)
			if err != nil {
				return err
			}

			notificationReq := &request.CreateNotificationRequest{
				Title:   title,
				Content: content,
			}

			if req.Categories != nil && len(*req.Categories) > 0 {
				notificationReq.Categories = *req.Categories
			} else {
				// 使用原分类
				var originalCategories []int
				if err := json.Unmarshal(contribution.Categories, &originalCategories); err != nil {
					return apperr.Wrap(constant.CommonInternal, err)
				}
				notificationReq.Categories = originalCategories
			}

			// 创建通知（使用投稿类型）
			categoriesJSON, err := json.Marshal(notificationReq.Categories)
			if err != nil {
				return apperr.Wrap(constant.CommonInternal, err)
			}

			notification := models.Notification{
				Title:         notificationReq.Title,
				Content:       notificationReq.Content,
				PublisherID:   reviewerID,
				PublisherType: models.NotificationPublisherUser,
				ContributorID: &contribution.UserID,
				Categories:    categoriesJSON,
				Status:        models.NotificationStatusPending, // 新投稿转换的通知需要审核
				PublishedAt:   nil,
			}

			if err := tx.Create(&notification).Error; err != nil {
				return apperr.Wrap(constant.CommonInternal, err)
			}

			updates["notification_id"] = notification.ID

			// 奖励积分
			if req.Points != nil && *req.Points > 0 {
				if err := s.pointsService.AddPoints(ctx, tx, contribution.UserID, int(*req.Points),
					models.PointsTransactionSourceContribution, "投稿被采纳", &contributionID); err != nil {
					return err
				}
			}
		}
		if err := tx.Model(&contribution).Updates(updates).Error; err != nil {
			return apperr.Wrap(constant.CommonInternal, err)
		}
		return nil
	})
}

// GetUserContributionStats 获取用户投稿统计
func (s *ContributionService) GetUserContributionStats(ctx context.Context, userID uint) (map[string]interface{}, error) {
	stats, err := s.contributionStats(ctx, &userID)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"total_count":    stats.TotalCount,
		"pending_count":  stats.PendingCount,
		"approved_count": stats.ApprovedCount,
		"rejected_count": stats.RejectedCount,
		"total_points":   stats.TotalPoints,
	}, nil
}

// GetAdminContributionStats 获取管理员投稿统计（全系统）
func (s *ContributionService) GetAdminContributionStats(ctx context.Context) (*response.AdminContributionStatsResponse, error) {
	return s.contributionStats(ctx, nil)
}

func (s *ContributionService) contributionStats(ctx context.Context, userID *uint) (*response.AdminContributionStatsResponse, error) {
	query := s.db.WithContext(ctx).Model(&models.UserContribution{})
	if userID != nil {
		query = query.Where("user_id = ?", *userID)
	}
	stats := &response.AdminContributionStatsResponse{}
	err := query.Select(`COUNT(*) AS total_count,
		COUNT(CASE WHEN status = ? THEN 1 END) AS pending_count,
		COUNT(CASE WHEN status = ? THEN 1 END) AS approved_count,
		COUNT(CASE WHEN status = ? THEN 1 END) AS rejected_count,
		COALESCE(SUM(CASE WHEN status = ? THEN points_awarded END), 0) AS total_points`,
		models.UserContributionStatusPending, models.UserContributionStatusApproved,
		models.UserContributionStatusRejected, models.UserContributionStatusApproved).
		Scan(stats).Error
	if err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}
	return stats, nil
}

func (s *ContributionService) contributionResponses(ctx context.Context, contributions []models.UserContribution) ([]response.ContributionResponse, error) {
	groups := make([][]uint, len(contributions))
	for i, contribution := range contributions {
		if len(contribution.Categories) > 0 {
			if err := json.Unmarshal(contribution.Categories, &groups[i]); err != nil {
				return nil, apperr.Wrap(constant.CommonInternal, err)
			}
		}
	}
	categories, err := loadCategoryGroups(ctx, s.db, groups)
	if err != nil {
		return nil, err
	}
	var items []response.ContributionResponse
	for i := range contributions {
		items = append(items, toContributionResponse(&contributions[i], categories[i]))
	}
	return items, nil
}

func toContributionResponse(contribution *models.UserContribution, categories []response.NotificationCategoryResponse) response.ContributionResponse {
	// 使用预加载的用户信息
	var user *response.UserSimpleResponse
	if contribution.User != nil {
		user = &response.UserSimpleResponse{
			ID:       contribution.User.ID,
			Nickname: contribution.User.Nickname,
		}
	}

	// 使用预加载的审核者信息
	var reviewer *response.UserSimpleResponse
	if contribution.Reviewer != nil {
		reviewer = &response.UserSimpleResponse{
			ID:       contribution.Reviewer.ID,
			Nickname: contribution.Reviewer.Nickname,
		}
	}

	// 使用预加载的通知信息
	var notification *response.NotificationSimpleResponse
	if contribution.Notification != nil {
		// 解析日程数据
		var scheduleData *models.ScheduleData
		if contribution.Notification.Schedule != nil {
			var schedule models.ScheduleData
			if err := json.Unmarshal(contribution.Notification.Schedule, &schedule); err == nil {
				scheduleData = &schedule
			}
		}

		notification = &response.NotificationSimpleResponse{
			ID:          contribution.Notification.ID,
			Title:       contribution.Notification.Title,
			Categories:  categories,
			PublisherID: contribution.Notification.PublisherID,
			Schedule:    scheduleData,
			Status:      contribution.Notification.Status,
			ViewCount:   contribution.Notification.ViewCount,
			PublishedAt: contribution.Notification.PublishedAt,
			CreatedAt:   contribution.Notification.CreatedAt,
		}
	}

	return response.ContributionResponse{
		ID:             contribution.ID,
		UserID:         contribution.UserID,
		User:           user,
		Title:          contribution.Title,
		Content:        contribution.Content,
		Categories:     categories,
		Status:         contribution.Status,
		ReviewerID:     contribution.ReviewerID,
		Reviewer:       reviewer,
		ReviewNote:     contribution.ReviewNote,
		NotificationID: contribution.NotificationID,
		Notification:   notification,
		PointsAwarded:  contribution.PointsAwarded,
		ReviewedAt:     contribution.ReviewedAt,
		CreatedAt:      contribution.CreatedAt,
		UpdatedAt:      contribution.UpdatedAt,
	}
}
