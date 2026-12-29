package services

import (
	"context"
	"fmt"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"

	"gorm.io/gorm"
)

type ReviewService struct {
	db            *gorm.DB
	pointsService *PointsService
}

func NewReviewService(db *gorm.DB, pointsService *PointsService) *ReviewService {
	return &ReviewService{
		db:            db,
		pointsService: pointsService,
	}
}

// CreateReview 创建教师评价
func (s *ReviewService) CreateReview(ctx context.Context, userID uint, req *request.CreateReviewRequest) error {
	// 检查是否已经评价过该教师的这门课程
	var existingReview models.TeacherReview
	err := s.db.WithContext(ctx).Where("user_id = ? AND teacher_name = ? AND course_name = ?", userID, req.TeacherName, req.CourseName).First(&existingReview).Error
	if err == nil {
		return apperr.New(constant.ReviewDuplicate)
	} else if err != gorm.ErrRecordNotFound {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("检查评价记录失败: %w", err))
	}

	// 创建评价
	review := &models.TeacherReview{
		UserID:      userID,
		TeacherName: req.TeacherName,
		Campus:      req.Campus,
		CourseName:  req.CourseName,
		Content:     req.Content,
		Attitude:    req.Attitude,
		Status:      models.TeacherReviewStatusPending,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	if err := s.db.WithContext(ctx).Create(review).Error; err != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("创建评价失败: %w", err))
	}
	return nil
}

// GetReviews 获取评价列表
func (s *ReviewService) GetReviews(ctx context.Context, page, size int, teacherName string, status models.TeacherReviewStatus) ([]models.TeacherReview, int64, error) {
	var reviews []models.TeacherReview
	var total int64

	query := s.db.WithContext(ctx).Model(&models.TeacherReview{})

	// 按教师名称筛选
	if teacherName != "" {
		query = query.Where("teacher_name LIKE ?", "%"+teacherName+"%")
	}

	// 按状态筛选
	if status > 0 {
		query = query.Where("status = ?", status)
	}

	// 获取总数
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, apperr.Wrap(constant.CommonInternal, err)
	}

	// 获取分页数据
	pagination := utils.GetPagination(page, size)
	err := query.Order("created_at DESC").
		Offset(pagination.Offset).
		Limit(pagination.Size).
		Find(&reviews).Error

	if err != nil {
		return nil, 0, apperr.Wrap(constant.CommonInternal, err)
	}
	return reviews, total, nil
}

// GetReviewsByTeacher 获取指定教师的评价
func (s *ReviewService) GetReviewsByTeacher(ctx context.Context, teacherName string, page, size int) (response.TeacherReviewPage, error) {
	pagination := utils.GetPagination(page, size)
	result := response.TeacherReviewPage{Page: pagination.Page, Size: pagination.Size}
	query := s.db.WithContext(ctx).Model(&models.TeacherReview{}).
		Where("teacher_name = ? AND status = ?", teacherName, models.TeacherReviewStatusApproved).
		Session(&gorm.Session{})

	err := query.Select("COUNT(*), COUNT(CASE WHEN attitude = ? THEN 1 END)", models.AttitudeRecommend).
		Row().Scan(&result.Total, &result.Recommended)
	if err != nil {
		return result, apperr.Wrap(constant.CommonInternal, err)
	}
	err = query.Order("created_at DESC, id DESC").Offset(pagination.Offset).Limit(pagination.Size).Find(&result.Data).Error
	if err != nil {
		return result, apperr.Wrap(constant.CommonInternal, err)
	}
	return result, nil
}

// GetUserReviews 获取用户的评价记录
func (s *ReviewService) GetUserReviews(ctx context.Context, userID uint, page, size int) ([]models.TeacherReview, int64, error) {
	var reviews []models.TeacherReview
	var total int64

	query := s.db.WithContext(ctx).Model(&models.TeacherReview{}).
		Where("user_id = ?", userID)

	// 获取总数
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, apperr.Wrap(constant.CommonInternal, err)
	}

	// 获取分页数据
	pagination := utils.GetPagination(page, size)
	err := query.Order("created_at DESC").
		Offset(pagination.Offset).
		Limit(pagination.Size).
		Find(&reviews).Error

	if err != nil {
		return nil, 0, apperr.Wrap(constant.CommonInternal, err)
	}
	return reviews, total, nil
}

// ApproveReview 审核通过评价
func (s *ReviewService) ApproveReview(ctx context.Context, reviewID uint, adminNote string) error {
	// 获取评价信息
	var review models.TeacherReview
	if err := s.db.WithContext(ctx).First(&review, reviewID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return apperr.New(constant.ReviewNotFound)
		}
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询评价失败: %w", err))
	}

	// 检查是否已经审核通过
	if review.Status == models.TeacherReviewStatusApproved {
		return apperr.New(constant.ReviewApproved)
	}

	// 开启事务
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 更新评价状态
		if err := tx.Model(&models.TeacherReview{}).
			Where("id = ?", reviewID).
			Updates(map[string]any{
				"status":     models.TeacherReviewStatusApproved,
				"admin_note": adminNote,
				"updated_at": time.Now(),
			}).Error; err != nil {
			return apperr.Wrap(constant.CommonInternal, fmt.Errorf("更新评价失败：%w", err))
		}

		// 给投稿用户加50积分
		reviewIDPtr := &reviewID
		if err := s.pointsService.AddPoints(
			ctx,
			tx,
			review.UserID,
			50,
			models.PointsTransactionSourceReview,
			fmt.Sprintf("教师评价审核通过（教师：%s，课程：%s）", review.TeacherName, review.CourseName),
			reviewIDPtr,
		); err != nil {
			return err
		}

		return nil
	})
}

// RejectReview 审核拒绝评价
func (s *ReviewService) RejectReview(ctx context.Context, reviewID uint, adminNote string) error {
	err := s.db.WithContext(ctx).Model(&models.TeacherReview{}).
		Where("id = ?", reviewID).
		Updates(map[string]any{
			"status":     models.TeacherReviewStatusRejected,
			"admin_note": adminNote,
			"updated_at": time.Now(),
		}).Error
	if err != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("更新评价状态失败: %w", err))
	}
	return nil
}

// DeleteReview 删除评价
func (s *ReviewService) DeleteReview(ctx context.Context, reviewID uint) error {
	err := s.db.WithContext(ctx).Delete(&models.TeacherReview{}, reviewID).Error
	if err != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("删除评价失败: %w", err))
	}
	return nil
}

// GetReviewByID 根据ID获取评价
func (s *ReviewService) GetReviewByID(ctx context.Context, reviewID uint) (*models.TeacherReview, error) {
	var review models.TeacherReview
	err := s.db.WithContext(ctx).First(&review, reviewID).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperr.New(constant.ReviewNotFound)
		}
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}
	return &review, nil
}
