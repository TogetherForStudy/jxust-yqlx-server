package services

import (
	"context"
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

type NotificationService struct {
	db          *gorm.DB
	rbacService *RBACService
	home        readSnapshot[response.HomeNotification]
}

func NewNotificationService(db *gorm.DB, rbacService *RBACService) *NotificationService {
	return &NotificationService{
		db:          db,
		rbacService: rbacService,
	}
}

// CreateNotification 创建通知（管理员专用）
func (s *NotificationService) CreateNotification(ctx context.Context, userID uint, req *request.CreateNotificationRequest) (*response.NotificationResponse, error) {

	content, err := PrepareNotificationContent(req.Content)
	if err != nil {
		return nil, err
	}

	// 序列化分类
	categoriesJSON, err := json.Marshal(req.Categories)
	if err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	// 创建通知
	notification := models.Notification{
		Title:         req.Title,
		Content:       content,
		PublisherID:   userID,
		PublisherType: models.NotificationPublisherOperator,
		Categories:    categoriesJSON,
		Status:        models.NotificationStatusDraft,
	}

	if err := s.db.WithContext(ctx).Create(&notification).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	return s.GetNotificationAdminByID(ctx, notification.ID)
}

// UpdateNotification 更新通知
func (s *NotificationService) UpdateNotification(ctx context.Context, notificationID uint, userID uint, req *request.UpdateNotificationRequest) (*response.NotificationResponse, error) {
	// 查找通知
	var notification models.Notification
	if err := s.db.WithContext(ctx).First(&notification, notificationID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperr.New(constant.NotificationNotFound)
		}
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	// 检查状态
	if notification.Status == models.NotificationStatusDeleted {
		return nil, apperr.New(constant.NotificationDeletedCannotModify)
	}

	// 权限校验：管理员无限制，运营人员只能修改草稿状态且是自己创建的通知
	if !utils.IsAdmin(ctx) && !utils.HasUserRole(ctx, constant.RoleTagOperator) {
		if notification.PublisherID != userID {
			return nil, apperr.New(constant.NotificationNoPermissionModify)
		}
	}

	// 更新字段
	updates := make(map[string]interface{})
	if req.Title != nil {
		updates["title"] = *req.Title
	}
	if req.Content != nil {
		content, err := PrepareNotificationContent(*req.Content)
		if err != nil {
			return nil, err
		}
		updates["content"] = content
	}
	if req.Categories != nil {
		// 序列化分类
		categoriesJSON, err := json.Marshal(*req.Categories)
		if err != nil {
			return nil, apperr.Wrap(constant.CommonInternal, err)
		}
		updates["categories"] = categoriesJSON
	}

	if len(updates) > 0 {
		if err := s.db.WithContext(ctx).Model(&notification).Updates(updates).Error; err != nil {
			return nil, apperr.Wrap(constant.CommonInternal, err)
		}
		s.home.clear()
	}

	return s.GetNotificationAdminByID(ctx, notificationID)
}

// PublishNotification 发布通知
func (s *NotificationService) PublishNotification(ctx context.Context, notificationID uint, userID uint) error {

	// 查找通知
	var notification models.Notification
	if err := s.db.WithContext(ctx).First(&notification, notificationID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return apperr.New(constant.NotificationNotFound)
		}
		return apperr.Wrap(constant.CommonInternal, err)
	}

	// 检查状态
	if notification.Status != models.NotificationStatusDraft {
		return apperr.New(constant.NotificationDraftOnlyPublish)
	}

	// 更新状态
	now := time.Now()
	if err := s.db.WithContext(ctx).Model(&notification).Updates(map[string]interface{}{
		"status":       models.NotificationStatusPending,
		"publisher_id": userID,
		"published_at": &now,
	}).Error; err != nil {
		return apperr.Wrap(constant.CommonInternal, err)
	}
	return nil
}

// PublishNotificationAdmin 管理员直接发布通知（跳过审核流程）
func (s *NotificationService) PublishNotificationAdmin(ctx context.Context, notificationID uint, userID uint) error {

	// 查找通知
	var notification models.Notification
	if err := s.db.WithContext(ctx).First(&notification, notificationID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return apperr.New(constant.NotificationNotFound)
		}
		return apperr.Wrap(constant.CommonInternal, err)
	}

	// 直接更新为已发布状态，跳过审核流程
	now := time.Now()
	if err := s.db.WithContext(ctx).Model(&notification).Updates(map[string]interface{}{
		"status":       models.NotificationStatusPublished,
		"publisher_id": userID,
		"published_at": &now,
	}).Error; err != nil {
		return apperr.Wrap(constant.CommonInternal, err)
	}
	s.home.clear()
	return nil
}

// 首页仅在时间段唯一时展示截止信息，日程详情和分类在打开详情时读取。
func (s *NotificationService) homeNotifications(ctx context.Context) ([]response.HomeNotification, error) {
	return s.home.get(ctx, constant.HomeNotificationTTL, func(ctx context.Context) ([]response.HomeNotification, error) {
		rows := make([]response.HomeNotification, 0, constant.HomeNotificationLimit)
		err := s.db.WithContext(ctx).Model(&models.Notification{}).
			Select(`id, title, is_pinned, view_count, COALESCE(published_at, created_at) AS published_at,
				COALESCE(JSON_LENGTH(schedule, '$.time_slots'), 0) > 0 AS has_schedule,
				CASE WHEN JSON_LENGTH(schedule, '$.time_slots') = 1
					THEN JSON_EXTRACT(schedule, '$.time_slots[0]') END AS deadline`).
			Where("status = ?", models.NotificationStatusPublished).
			Order("is_pinned DESC, pinned_at DESC, published_at DESC").
			Limit(constant.HomeNotificationLimit).Find(&rows).Error
		return rows, err
	})
}

// GetNotifications 获取通知列表
func (s *NotificationService) GetNotifications(ctx context.Context, req *request.GetNotificationsRequest) (*response.PageResponse, error) {
	var notifications []models.Notification
	var total int64

	// 构建查询
	query := s.db.WithContext(ctx).Model(&models.Notification{}).Where("status = ?", models.NotificationStatusPublished)

	// 分类过滤
	if len(req.Categories) > 0 {
		// 将uint8切片转换为JSON格式的字符串
		categoriesJSON, err := json.Marshal(req.Categories)
		if err != nil {
			return nil, apperr.Wrap(constant.CommonInternal, err)
		}
		query = query.Where("JSON_OVERLAPS(categories, ?)", string(categoriesJSON))
	}

	// 关键词搜索
	if req.Keyword != "" {
		query = query.Where("title LIKE ? OR content LIKE ?", "%"+req.Keyword+"%", "%"+req.Keyword+"%")
	}

	// 获取总数
	if err := query.Count(&total).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	// 分页查询，排序规则：置顶优先（按置顶时间倒序），然后非置顶按发布时间倒序
	offset := (req.Page - 1) * req.Size
	if err := query.Omit("Content").Order("is_pinned DESC, pinned_at DESC, published_at DESC").
		Offset(offset).
		Limit(req.Size).
		Find(&notifications).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	return s.notificationPage(ctx, notifications, total, req)
}

// notificationPage 为整页加载一次分类。公开列表已在 SQL 中限制为已发布状态。
func (s *NotificationService) notificationPage(ctx context.Context, notifications []models.Notification, total int64, req *request.GetNotificationsRequest) (*response.PageResponse, error) {
	var items []response.NotificationSimpleResponse
	var itemCategories [][]uint8
	var pending []uint
	for _, notification := range notifications {
		var ids []uint8
		if err := json.Unmarshal(notification.Categories, &ids); err != nil {
			continue
		}
		itemCategories = append(itemCategories, ids)
		if notification.Status == models.NotificationStatusPending {
			pending = append(pending, notification.ID)
		}
		var scheduleData *models.ScheduleData
		if notification.Schedule != nil {
			var schedule models.ScheduleData
			if err := json.Unmarshal(notification.Schedule, &schedule); err == nil {
				scheduleData = &schedule
			}
		}
		items = append(items, response.NotificationSimpleResponse{
			ID:          notification.ID,
			Title:       notification.Title,
			PublisherID: notification.PublisherID,
			Status:      notification.Status,
			Schedule:    scheduleData,
			ViewCount:   notification.ViewCount,
			IsPinned:    notification.IsPinned,
			PinnedAt:    notification.PinnedAt,
			PublishedAt: notification.PublishedAt,
			CreatedAt:   notification.CreatedAt,
		})
	}

	categories, _ := loadCategoryGroups(ctx, s.db, itemCategories)
	approvals := s.approvalsByNotification(ctx, pending)
	for i := range items {
		items[i].Categories = categories[i]
		items[i].ApprovalSummary = approvals[items[i].ID].summary
	}
	return &response.PageResponse{Data: items, Total: total, Page: req.Page, Size: req.Size}, nil
}

// GetNotificationByID 根据ID获取通知详情
func (s *NotificationService) GetNotificationByID(ctx context.Context, notificationID uint) (*response.NotificationResponse, error) {
	var notification models.Notification
	if err := s.db.WithContext(ctx).First(&notification, notificationID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperr.New(constant.NotificationNotFound)
		}
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}
	if notification.Status != models.NotificationStatusPublished {
		return nil, apperr.New(constant.NotificationNotPublished)
	}

	// 如果是已发布的通知，增加查看次数
	if notification.Status == models.NotificationStatusPublished {
		s.db.WithContext(ctx).Model(&notification).UpdateColumn("view_count", gorm.Expr("view_count + ?", 1))
	}

	// 解析分类
	var categoryIDs []uint8
	if err := json.Unmarshal(notification.Categories, &categoryIDs); err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	categories, err := s.getCategoriesByIDs(ctx, categoryIDs)
	if err != nil {
		return nil, err // getCategoriesByIDs 内部已包装
	}

	// 解析日程数据
	var scheduleData *models.ScheduleData
	if notification.Schedule != nil {
		var schedule models.ScheduleData
		if err := json.Unmarshal(notification.Schedule, &schedule); err == nil {
			scheduleData = &schedule
		}
	}

	var publisher *response.UserSimpleResponse
	var contributor *response.UserSimpleResponse

	return &response.NotificationResponse{
		ID:            notification.ID,
		Title:         notification.Title,
		Content:       notification.Content,
		PublisherID:   notification.PublisherID,
		PublisherType: notification.PublisherType,
		Publisher:     publisher,
		ContributorID: notification.ContributorID,
		Contributor:   contributor,
		Categories:    categories,
		Status:        notification.Status,
		Schedule:      scheduleData,
		ViewCount:     notification.ViewCount,
		IsPinned:      notification.IsPinned,
		PinnedAt:      notification.PinnedAt,
		PublishedAt:   notification.PublishedAt,
		CreatedAt:     notification.CreatedAt,
		UpdatedAt:     notification.UpdatedAt,
	}, nil
}

// GetNotificationByID 根据ID获取通知详情
func (s *NotificationService) GetNotificationAdminByID(ctx context.Context, notificationID uint) (*response.NotificationResponse, error) {
	var notification models.Notification
	if err := s.db.Preload("Publisher", func(db *gorm.DB) *gorm.DB {
		return db.Select("id, nickname")
	}).Preload("Contributor", func(db *gorm.DB) *gorm.DB {
		return db.Select("id, nickname")
	}).WithContext(ctx).First(&notification, notificationID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperr.New(constant.NotificationNotFound)
		}
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	// 如果是已发布的通知，增加查看次数
	if notification.Status == models.NotificationStatusPublished {
		s.db.WithContext(ctx).Model(&notification).UpdateColumn("view_count", gorm.Expr("view_count + ?", 1))
	}

	// 解析分类
	var categoryIDs []uint8
	if err := json.Unmarshal(notification.Categories, &categoryIDs); err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	categories, err := s.getCategoriesByIDs(ctx, categoryIDs)
	if err != nil {
		return nil, err // getCategoriesByIDs 内部已包装
	}

	// 解析日程数据
	var scheduleData *models.ScheduleData
	if notification.Schedule != nil {
		var schedule models.ScheduleData
		if err := json.Unmarshal(notification.Schedule, &schedule); err == nil {
			scheduleData = &schedule
		}
	}

	var publisher *response.UserSimpleResponse
	var contributor *response.UserSimpleResponse
	var approvals []response.NotificationApprovalResponse
	var approvalSummary *response.NotificationApprovalSummary

	// 使用预加载的发布者信息
	if notification.Publisher != nil {
		publisher = &response.UserSimpleResponse{
			ID:       notification.Publisher.ID,
			Nickname: notification.Publisher.Nickname,
		}
	}

	// 使用预加载的投稿者信息
	if notification.Contributor != nil {
		contributor = &response.UserSimpleResponse{
			ID:       notification.Contributor.ID,
			Nickname: notification.Contributor.Nickname,
		}
	}

	// 获取审核记录
	if notification.Status == models.NotificationStatusPending || notification.Status == models.NotificationStatusPublished {
		info := s.approvalsByNotification(ctx, []uint{notification.ID})[notification.ID]
		approvals = info.records
		approvalSummary = info.summary
	}

	return &response.NotificationResponse{
		ID:              notification.ID,
		Title:           notification.Title,
		Content:         notification.Content,
		PublisherID:     notification.PublisherID,
		PublisherType:   notification.PublisherType,
		Publisher:       publisher,
		ContributorID:   notification.ContributorID,
		Contributor:     contributor,
		Categories:      categories,
		Status:          notification.Status,
		Schedule:        scheduleData,
		ViewCount:       notification.ViewCount,
		IsPinned:        notification.IsPinned,
		PinnedAt:        notification.PinnedAt,
		PublishedAt:     notification.PublishedAt,
		CreatedAt:       notification.CreatedAt,
		UpdatedAt:       notification.UpdatedAt,
		Approvals:       approvals,
		ApprovalSummary: approvalSummary,
	}, nil
}

// ConvertToSchedule 转换通知为日程
func (s *NotificationService) ConvertToSchedule(ctx context.Context, notificationID uint, req *request.ConvertToScheduleRequest) error {

	// 查找通知
	var notification models.Notification
	if err := s.db.WithContext(ctx).First(&notification, notificationID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return apperr.New(constant.NotificationNotFound)
		}
		return apperr.Wrap(constant.CommonInternal, err)
	}

	// 创建日程数据
	scheduleData := models.ScheduleData{
		Title:       req.Title,
		Description: req.Description,
		TimeSlots:   make([]models.ScheduleTimeSlot, len(req.TimeSlots)),
	}

	for i, timeSlot := range req.TimeSlots {
		scheduleData.TimeSlots[i] = models.ScheduleTimeSlot{
			Name:      timeSlot.Name,
			StartDate: timeSlot.StartDate,
			EndDate:   timeSlot.EndDate,
			StartTime: timeSlot.StartTime,
			EndTime:   timeSlot.EndTime,
			IsAllDay:  timeSlot.IsAllDay,
		}
	}

	// 序列化日程数据
	scheduleJSON, err := json.Marshal(scheduleData)
	if err != nil {
		return apperr.Wrap(constant.CommonInternal, err)
	}

	// 更新通知的日程字段
	if err := s.db.WithContext(ctx).Model(&notification).Update("schedule", scheduleJSON).Error; err != nil {
		return apperr.Wrap(constant.CommonInternal, err)
	}
	s.home.clear()
	return nil
}

// CreateCategory 创建分类
func (s *NotificationService) CreateCategory(ctx context.Context, req *request.CreateCategoryRequest) (*response.NotificationCategoryResponse, error) {
	category := models.NotificationCategory{
		Name:     req.Name,
		Sort:     req.Sort,
		IsActive: req.IsActive,
	}

	if err := s.db.WithContext(ctx).Create(&category).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	return &response.NotificationCategoryResponse{
		ID:        category.ID,
		Name:      category.Name,
		Sort:      category.Sort,
		IsActive:  category.IsActive,
		CreatedAt: category.CreatedAt,
		UpdatedAt: category.UpdatedAt,
	}, nil
}

// GetCategories 获取所有分类
func (s *NotificationService) GetCategories(ctx context.Context) ([]response.NotificationCategoryResponse, error) {
	var categories []models.NotificationCategory
	if err := s.db.WithContext(ctx).Where("is_active = ?", true).Order("sort ASC, id ASC").Find(&categories).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	var responses []response.NotificationCategoryResponse
	for _, category := range categories {
		responses = append(responses, response.NotificationCategoryResponse{
			ID:        category.ID,
			Name:      category.Name,
			Sort:      category.Sort,
			IsActive:  category.IsActive,
			CreatedAt: category.CreatedAt,
			UpdatedAt: category.UpdatedAt,
		})
	}

	return responses, nil
}

// UpdateCategory 更新分类
func (s *NotificationService) UpdateCategory(ctx context.Context, categoryID uint8, req *request.UpdateCategoryRequest) (*response.NotificationCategoryResponse, error) {
	var category models.NotificationCategory
	if err := s.db.WithContext(ctx).First(&category, categoryID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperr.New(constant.CategoryNotFound)
		}
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	// 更新字段
	updates := make(map[string]interface{})
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Sort != nil {
		updates["sort"] = *req.Sort
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}

	if len(updates) > 0 {
		if err := s.db.WithContext(ctx).Model(&category).Updates(updates).Error; err != nil {
			return nil, apperr.Wrap(constant.CommonInternal, err)
		}
	}

	return &response.NotificationCategoryResponse{
		ID:        category.ID,
		Name:      category.Name,
		Sort:      category.Sort,
		IsActive:  category.IsActive,
		CreatedAt: category.CreatedAt,
		UpdatedAt: category.UpdatedAt,
	}, nil
}

// DeleteNotification 删除通知（软删除）
func (s *NotificationService) DeleteNotification(ctx context.Context, notificationID uint, userID uint) error {

	// 查找通知
	var notification models.Notification
	if err := s.db.WithContext(ctx).First(&notification, notificationID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return apperr.New(constant.NotificationNotFound)
		}
		return apperr.Wrap(constant.CommonInternal, err)
	}

	// 软删除
	if err := s.db.WithContext(ctx).Delete(&notification).Error; err != nil {
		return apperr.Wrap(constant.CommonInternal, err)
	}
	s.home.clear()
	return nil
}

// ApproveNotification 审核通知
func (s *NotificationService) ApproveNotification(ctx context.Context, notificationID uint, reviewerID uint, req *request.ApproveNotificationRequest) error {
	// 查找通知
	var notification models.Notification
	if err := s.db.WithContext(ctx).First(&notification, notificationID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return apperr.New(constant.NotificationNotFound)
		}
		return apperr.Wrap(constant.CommonInternal, err)
	}

	// 检查通知状态
	if notification.Status != models.NotificationStatusPending {
		return apperr.New(constant.NotificationReviewStatusInvalid)
	}

	// 检查是否已经审核过
	var existingApproval models.NotificationApproval
	if err := s.db.WithContext(ctx).Where("notification_id = ? AND reviewer_id = ?", notificationID, reviewerID).First(&existingApproval).Error; err == nil {
		return apperr.New(constant.NotificationAlreadyReviewed)
	}

	// 创建审核记录
	approval := models.NotificationApproval{
		NotificationID: notificationID,
		ReviewerID:     reviewerID,
		Status:         models.NotificationApprovalStatus(req.Status),
		Note:           req.Note,
	}

	// 开始事务
	tx := s.db.WithContext(ctx).Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// 保存审核记录
	if err := tx.Create(&approval).Error; err != nil {
		tx.Rollback()
		return apperr.Wrap(constant.CommonInternal, err)
	}

	// 如果是同意，检查是否达到发布条件
	if req.Status == request.NotificationApprovalStatusRequestApproved {
		// 获取管理员和运营人员总数
		totalAdminCount, err := s.getAdminAndOperatorCount(ctx)
		if err != nil {
			tx.Rollback()
			return apperr.Wrap(constant.CommonInternal, err)
		}

		// 获取已通过审核的人数
		approvedCount, err := s.getApprovedCount(ctx, notificationID)
		if err != nil {
			tx.Rollback()
			return apperr.Wrap(constant.CommonInternal, err)
		}
		approvedCount++

		// 检查是否达到50%通过率
		approvalRate := float64(approvedCount) / float64(totalAdminCount)
		if approvalRate >= 0.5 {
			// 达到50%通过率，正式发布
			now := time.Now()
			if err := tx.Model(&notification).Updates(map[string]interface{}{
				"status":       models.NotificationStatusPublished,
				"published_at": &now,
			}).Error; err != nil {
				tx.Rollback()
				return apperr.Wrap(constant.CommonInternal, err)
			}
		}
		// 未达到50%通过率，保持待审核状态，等待更多审核
	}

	// 拒绝操作只记录审核结果，不改变通知状态
	// 通知会继续保持待审核状态，等待其他管理员审核

	if err := tx.Commit().Error; err != nil {
		return apperr.Wrap(constant.CommonInternal, err)
	}
	s.home.clear()
	return nil
}

// getAdminAndOperatorCount 获取管理员和运营人员总数
func (s *NotificationService) getAdminAndOperatorCount(ctx context.Context) (int64, error) {
	var count int64
	// 统计拥有管理员或运营角色的唯一用户数
	if err := s.db.WithContext(ctx).
		Table("user_roles").
		Where("role_id IN (?)", []int{4, 5}). // 根据RBAC系统角色ID调整此处
		Select("COUNT(DISTINCT user_id)").
		Count(&count).Error; err != nil {
		return 0, apperr.Wrap(constant.CommonInternal, err)
	}
	return count, nil
}

// getApprovedCount 获取某通知已通过审核的人数
func (s *NotificationService) getApprovedCount(ctx context.Context, notificationID uint) (int64, error) {
	var count int64
	if err := s.db.WithContext(ctx).Model(&models.NotificationApproval{}).Where("notification_id = ? AND status = ?", notificationID, models.NotificationApprovalStatusApproved).Count(&count).Error; err != nil {
		return 0, apperr.Wrap(constant.CommonInternal, err)
	}
	return count, nil
}

type notificationApprovals struct {
	records []response.NotificationApprovalResponse
	summary *response.NotificationApprovalSummary
}

// 审核信息是附加字段。整页共用审核记录、审核人总数和当前审核人名单。
func (s *NotificationService) approvalsByNotification(ctx context.Context, ids []uint) map[uint]notificationApprovals {
	if len(ids) == 0 {
		return nil
	}
	var rows []struct {
		models.NotificationApproval `gorm:"embedded"`
		UserID                      *uint
		Nickname                    string
	}
	err := s.db.WithContext(ctx).Model(&models.NotificationApproval{}).
		Select("notification_approvals.*, users.id AS user_id, users.nickname").
		Joins("LEFT JOIN users ON users.id = notification_approvals.reviewer_id AND users.deleted_at IS NULL").
		Where("notification_id IN ?", ids).
		Scan(&rows).Error
	if err != nil {
		return nil
	}

	result := make(map[uint]notificationApprovals, len(ids))
	for _, id := range ids {
		result[id] = notificationApprovals{summary: &response.NotificationApprovalSummary{RequiredRate: 0.5}}
	}
	for _, row := range rows {
		info := result[row.NotificationID]
		// 已注销审核人的审核仍计入票数，但不返回其用户信息。
		if row.Status == models.NotificationApprovalStatusApproved {
			info.summary.ApprovedCount++
		} else if row.Status == models.NotificationApprovalStatusRejected {
			info.summary.RejectedCount++
		}
		if row.UserID == nil {
			continue
		}
		reviewer := response.UserSimpleResponse{ID: *row.UserID, Nickname: row.Nickname}
		info.records = append(info.records, response.NotificationApprovalResponse{
			ID: row.ID, Reviewer: reviewer, Status: row.Status, Note: row.Note, CreatedAt: row.CreatedAt,
		})
		result[row.NotificationID] = info
	}

	total, countErr := s.getAdminAndOperatorCount(ctx)
	reviewers, usersErr := s.rbacService.GetUsersByRoleTags(ctx, []string{constant.RoleTagAdmin, constant.RoleTagOperator})
	for id, info := range result {
		if countErr != nil || usersErr != nil {
			info.summary = nil
			result[id] = info
			continue
		}
		summary := info.summary
		summary.TotalReviewers = total
		summary.PendingCount = total - summary.ApprovedCount - summary.RejectedCount
		if total > 0 {
			summary.ApprovalRate = float64(summary.ApprovedCount) / float64(total)
		}
		summary.CanPublish = summary.ApprovalRate >= summary.RequiredRate
		reviewed := make(map[uint]bool, len(info.records))
		for _, record := range info.records {
			reviewed[record.Reviewer.ID] = true
			switch record.Status {
			case models.NotificationApprovalStatusApproved:
				summary.ApprovedUsers = append(summary.ApprovedUsers, record.Reviewer)
			case models.NotificationApprovalStatusRejected:
				summary.RejectedUsers = append(summary.RejectedUsers, record.Reviewer)
			}
		}
		for _, reviewer := range reviewers {
			if !reviewed[reviewer.ID] {
				summary.PendingUsers = append(summary.PendingUsers, response.UserSimpleResponse{ID: reviewer.ID, Nickname: reviewer.Nickname})
			}
		}
	}
	return result
}

// GetAdminNotifications 获取管理员通知列表（包括所有状态的通知）
func (s *NotificationService) GetAdminNotifications(ctx context.Context, req *request.GetNotificationsRequest) (*response.PageResponse, error) {
	var notifications []models.Notification
	var total int64

	// 构建查询
	query := s.db.WithContext(ctx).Model(&models.Notification{})

	// 状态过滤
	if req.Status != nil {
		query = query.Where("status = ?", *req.Status)
	} else {
		// 如果没有指定状态，显示所有非删除状态的通知
		query = query.Where("status != ?", models.NotificationStatusDeleted)
	}

	// 分类过滤
	if len(req.Categories) > 0 {
		// 将uint8切片转换为JSON格式的字符串
		categoriesJSON, err := json.Marshal(req.Categories)
		if err != nil {
			return nil, apperr.Wrap(constant.CommonInternal, err)
		}
		query = query.Where("JSON_OVERLAPS(categories, ?)", string(categoriesJSON))
	}

	// 关键词搜索
	if req.Keyword != "" {
		query = query.Where("title LIKE ? OR content LIKE ?", "%"+req.Keyword+"%", "%"+req.Keyword+"%")
	}

	// 获取总数
	if err := query.Count(&total).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	// 分页查询，排序规则：置顶优先（按置顶时间倒序），然后非置顶按发布时间倒序，最后按更新时间倒序
	offset := (req.Page - 1) * req.Size
	if err := query.Omit("Content").Order("is_pinned DESC, pinned_at DESC, published_at DESC, updated_at DESC").
		Offset(offset).
		Limit(req.Size).
		Find(&notifications).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	return s.notificationPage(ctx, notifications, total, req)
}

// GetNotificationStats 获取通知统计信息
func (s *NotificationService) GetNotificationStats(ctx context.Context) (*response.NotificationStatsResponse, error) {
	stats := &response.NotificationStatsResponse{}

	err := s.db.WithContext(ctx).Model(&models.Notification{}).
		Select(`COUNT(*) AS total_count,
			COUNT(CASE WHEN status = ? THEN 1 END) AS draft_count,
			COUNT(CASE WHEN status = ? THEN 1 END) AS pending_count,
			COUNT(CASE WHEN status = ? THEN 1 END) AS published_count`,
			models.NotificationStatusDraft, models.NotificationStatusPending, models.NotificationStatusPublished).
		Scan(stats).Error
	if err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}
	return stats, nil
}

func (s *NotificationService) getCategoriesByIDs(ctx context.Context, categoryIDs []uint8) ([]response.NotificationCategoryResponse, error) {
	groups, err := loadCategoryGroups(ctx, s.db, [][]uint8{categoryIDs})
	return groups[0], err
}

// 公告和投稿共用分类表，历史 JSON 分别使用 uint8 和 uint。按页查一次，
// 同一条记录内的重复分类只返回一次，空数组和无匹配的非空数组保持原有区别。
func loadCategoryGroups[T uint8 | uint](ctx context.Context, db *gorm.DB, groups [][]T) ([][]response.NotificationCategoryResponse, error) {
	result := make([][]response.NotificationCategoryResponse, len(groups))
	var ids []uint
	positions := make(map[uint][]int)
	for i, group := range groups {
		if len(group) == 0 {
			result[i] = []response.NotificationCategoryResponse{}
		}
		for _, rawID := range group {
			id := uint(rawID)
			rows := positions[id]
			if len(rows) == 0 {
				ids = append(ids, id)
			} else if rows[len(rows)-1] == i {
				continue
			}
			positions[id] = append(rows, i)
		}
	}
	if len(ids) == 0 {
		return result, nil
	}
	var categories []response.NotificationCategoryResponse
	if err := db.WithContext(ctx).Model(&models.NotificationCategory{}).
		Where("id IN ?", ids).Order("id").Find(&categories).Error; err != nil {
		return result, apperr.Wrap(constant.CommonInternal, err)
	}
	for _, category := range categories {
		for _, i := range positions[category.ID] {
			result[i] = append(result[i], category)
		}
	}
	return result, nil
}

// PinNotification 置顶通知（管理员专用）
func (s *NotificationService) PinNotification(ctx context.Context, notificationID uint) error {
	// 查找通知
	var notification models.Notification
	if err := s.db.WithContext(ctx).First(&notification, notificationID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return apperr.New(constant.NotificationNotFound)
		}
		return apperr.Wrap(constant.CommonInternal, err)
	}

	// 检查状态，只有已发布的通知才能置顶
	if notification.Status != models.NotificationStatusPublished {
		return apperr.New(constant.NotificationOnlyPublishedCanPin)
	}

	// 检查是否已经置顶
	if notification.IsPinned {
		return apperr.New(constant.NotificationAlreadyPinned)
	}

	// 更新置顶状态
	now := time.Now()
	if err := s.db.WithContext(ctx).Model(&notification).Updates(map[string]interface{}{
		"is_pinned":  true,
		"pinned_at":  &now,
		"updated_at": now,
	}).Error; err != nil {
		return apperr.Wrap(constant.CommonInternal, err)
	}
	s.home.clear()
	return nil
}

// UnpinNotification 取消置顶通知（管理员专用）
func (s *NotificationService) UnpinNotification(ctx context.Context, notificationID uint) error {
	// 查找通知
	var notification models.Notification
	if err := s.db.WithContext(ctx).First(&notification, notificationID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return apperr.New(constant.NotificationNotFound)
		}
		return apperr.Wrap(constant.CommonInternal, err)
	}

	// 检查是否已经置顶
	if !notification.IsPinned {
		return apperr.New(constant.NotificationNotPinned)
	}

	// 更新置顶状态
	now := time.Now()
	if err := s.db.WithContext(ctx).Model(&notification).Updates(map[string]interface{}{
		"is_pinned":  false,
		"pinned_at":  nil,
		"updated_at": now,
	}).Error; err != nil {
		return apperr.Wrap(constant.CommonInternal, err)
	}
	s.home.clear()
	return nil
}
