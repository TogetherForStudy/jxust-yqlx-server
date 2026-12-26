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

	"gorm.io/gorm"
)

type StudyTaskService struct {
	db *gorm.DB
}

func NewStudyTaskService(db *gorm.DB) *StudyTaskService {
	return &StudyTaskService{
		db: db,
	}
}

// CreateStudyTask 创建学习任务
func (s *StudyTaskService) CreateStudyTask(ctx context.Context, userID uint, req *request.CreateStudyTaskRequest) (*response.StudyTaskResponse, error) {

	// 解析截止日期
	var dueDate *time.Time
	if req.DueDate != "" {
		parsedTime, err := utils.ParseDateTime(req.DueDate)
		if err != nil {
			return nil, apperr.New(constant.StudyTaskDeadlineInvalid)
		}
		dueDate = parsedTime
	}

	// 创建学习任务
	task := models.StudyTask{
		UserID:      userID,
		Title:       req.Title,
		Description: req.Description,
		DueDate:     dueDate,
		Priority:    models.StudyTaskPriority(req.Priority),
		Status:      models.StudyTaskStatusPending,
	}

	if err := s.db.WithContext(ctx).Create(&task).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	return &response.StudyTaskResponse{
		ID:          task.ID,
		UserID:      task.UserID,
		Title:       task.Title,
		Description: task.Description,
		DueDate:     task.DueDate,
		Priority:    task.Priority,
		Status:      task.Status,
		CompletedAt: task.CompletedAt,
		CreatedAt:   task.CreatedAt,
		UpdatedAt:   task.UpdatedAt,
	}, nil
}

// GetStudyTasks 获取用户学习任务列表
func (s *StudyTaskService) GetStudyTasks(ctx context.Context, userID uint, req *request.GetStudyTasksRequest) (*response.PageResponse, error) {
	var total int64

	// 构建查询
	query := s.db.WithContext(ctx).Model(&models.StudyTask{}).Where("user_id = ?", userID)

	// 状态过滤
	if req.Status != nil {
		query = query.Where("status = ?", *req.Status)
	}

	// 优先级过滤
	if req.Priority != nil {
		query = query.Where("priority = ?", *req.Priority)
	}

	// 关键词搜索
	if req.Keyword != "" {
		query = query.Where("title LIKE ? OR description LIKE ?",
			"%"+req.Keyword+"%", "%"+req.Keyword+"%")
	}

	// 获取总数
	if err := query.Count(&total).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	offset := (req.Page - 1) * req.Size
	var items []response.StudyTaskResponse
	if int64(offset) < total {
		var err error
		items, err = studyTaskRows(ctx, query, offset, req.Size)
		if err != nil {
			return nil, err
		}
	}
	return &response.PageResponse{Data: items, Total: total, Page: req.Page, Size: req.Size}, nil
}

// 首页已通过统计取得待办数，首屏列表无需再次 COUNT。
func (s *StudyTaskService) homeTasks(ctx context.Context, userID uint) (*response.HomeTasks, error) {
	stats, err := s.GetStudyTaskStats(ctx, userID)
	if err != nil {
		return nil, err
	}
	result := &response.HomeTasks{Stats: stats, Pending: []response.StudyTaskResponse{}}
	if stats.PendingCount > 0 {
		query := s.db.Model(&models.StudyTask{}).Where("user_id = ? AND status = ?", userID, models.StudyTaskStatusPending)
		result.Pending, err = studyTaskRows(ctx, query, 0, constant.HomeTaskLimit)
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

func studyTaskRows(ctx context.Context, query *gorm.DB, offset, size int) ([]response.StudyTaskResponse, error) {
	var tasks []models.StudyTask
	if err := query.WithContext(ctx).Order("priority ASC, due_date ASC, updated_at DESC, created_at DESC").
		Offset(offset).Limit(size).Find(&tasks).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	// 转换为响应格式
	taskResponses := make([]response.StudyTaskResponse, 0, len(tasks))
	for _, task := range tasks {
		taskResponses = append(taskResponses, response.StudyTaskResponse{
			ID:          task.ID,
			UserID:      task.UserID,
			Title:       task.Title,
			Description: task.Description,
			DueDate:     task.DueDate,
			Priority:    task.Priority,
			Status:      task.Status,
			CompletedAt: task.CompletedAt,
			CreatedAt:   task.CreatedAt,
			UpdatedAt:   task.UpdatedAt,
		})
	}

	return taskResponses, nil
}

// GetStudyTaskByID 根据ID获取学习任务详情
func (s *StudyTaskService) GetStudyTaskByID(ctx context.Context, taskID uint, userID uint) (*response.StudyTaskResponse, error) {
	var task models.StudyTask
	if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", taskID, userID).First(&task).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperr.New(constant.StudyTaskNotAccessible)
		}
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	return &response.StudyTaskResponse{
		ID:          task.ID,
		UserID:      task.UserID,
		Title:       task.Title,
		Description: task.Description,
		DueDate:     task.DueDate,
		Priority:    task.Priority,
		Status:      task.Status,
		CompletedAt: task.CompletedAt,
		CreatedAt:   task.CreatedAt,
		UpdatedAt:   task.UpdatedAt,
	}, nil
}

// UpdateStudyTask 更新学习任务
func (s *StudyTaskService) UpdateStudyTask(ctx context.Context, taskID uint, userID uint, req *request.UpdateStudyTaskRequest) (*response.StudyTaskResponse, error) {
	// 查找任务
	var task models.StudyTask
	if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", taskID, userID).First(&task).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperr.New(constant.StudyTaskNotAccessible)
		}
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	// 更新字段
	updates := make(map[string]interface{})

	if req.Title != nil {
		updates["title"] = *req.Title
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.DueDate != nil && *req.DueDate != "" {
		dueDate, err := utils.ParseDateTime(*req.DueDate)
		if err != nil {
			return nil, apperr.New(constant.StudyTaskDateInvalid)
		}
		updates["due_date"] = dueDate
	}
	if req.Priority != nil {
		updates["priority"] = models.StudyTaskPriority(*req.Priority)
	}
	if req.Status != nil {
		updates["status"] = models.StudyTaskStatus(*req.Status)
		// 如果标记为已完成，设置完成时间
		if *req.Status == 2 { // 已完成
			now := utils.GetLocalTime()
			updates["completed_at"] = &now
		} else if *req.Status == 1 { // 重新设为待完成
			updates["completed_at"] = nil
		}
	}

	if len(updates) > 0 {
		if err := s.db.WithContext(ctx).Model(&task).Updates(updates).Error; err != nil {
			return nil, apperr.Wrap(constant.CommonInternal, err)
		}
	}

	return s.GetStudyTaskByID(ctx, taskID, userID)
}

// DeleteStudyTask 删除学习任务
func (s *StudyTaskService) DeleteStudyTask(ctx context.Context, taskID uint, userID uint) error {
	// 查找任务
	var task models.StudyTask
	if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", taskID, userID).First(&task).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return apperr.New(constant.StudyTaskNotAccessible)
		}
		return apperr.Wrap(constant.CommonInternal, err)
	}

	// 软删除
	if err := s.db.WithContext(ctx).Delete(&task).Error; err != nil {
		return apperr.Wrap(constant.CommonInternal, err)
	}
	return nil
}

// GetStudyTaskStats 获取用户学习任务统计
func (s *StudyTaskService) GetStudyTaskStats(ctx context.Context, userID uint) (*response.StudyTaskStatsResponse, error) {
	stats := &response.StudyTaskStatsResponse{}

	err := s.db.WithContext(ctx).Model(&models.StudyTask{}).
		Where("user_id = ?", userID).
		Select(`COUNT(*) AS total_count,
			COUNT(CASE WHEN status = ? THEN 1 END) AS pending_count,
			COUNT(CASE WHEN status = ? THEN 1 END) AS completed_count`,
			models.StudyTaskStatusPending, models.StudyTaskStatusCompleted).
		Scan(stats).Error
	if err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}
	return stats, nil
}

// GetCompletedTasks 获取已完成的任务（历史记录）
func (s *StudyTaskService) GetCompletedTasks(ctx context.Context, userID uint, page, size int) (*response.PageResponse, error) {
	var tasks []models.StudyTask
	var total int64

	// 构建查询
	query := s.db.WithContext(ctx).Model(&models.StudyTask{}).
		Where("user_id = ? AND status = ?", userID, models.StudyTaskStatusCompleted)

	// 获取总数
	if err := query.Count(&total).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	// 分页查询
	offset := (page - 1) * size
	if err := query.Order("completed_at DESC").
		Offset(offset).
		Limit(size).
		Find(&tasks).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}

	// 转换为响应格式
	var taskResponses []response.StudyTaskResponse
	for _, task := range tasks {
		taskResponses = append(taskResponses, response.StudyTaskResponse{
			ID:          task.ID,
			UserID:      task.UserID,
			Title:       task.Title,
			Description: task.Description,
			DueDate:     task.DueDate,
			Priority:    task.Priority,
			Status:      task.Status,
			CompletedAt: task.CompletedAt,
			CreatedAt:   task.CreatedAt,
			UpdatedAt:   task.UpdatedAt,
		})
	}

	return &response.PageResponse{
		Data:  taskResponses,
		Total: total,
		Page:  page,
		Size:  size,
	}, nil
}
