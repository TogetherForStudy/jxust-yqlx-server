package services

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"
)

const bindLimitUserBatchSize = 500

// RecordBindLimitContact 在选班前拦截时，仍让客服能查到主动申请重置的账号。
func (s *CourseTableService) RecordBindLimitContact(ctx context.Context, userID uint) error {
	count, err := s.GetUserBindCount(ctx, userID)
	if err != nil {
		return err
	}
	if count >= constant.CourseTableBindLimit {
		s.recordCourseTableBindLimitTrigger(ctx, userID)
	}
	return nil
}

func (s *CourseTableService) recordCourseTableBindLimitTrigger(ctx context.Context, userID uint) {
	if s.cache == nil || userID == 0 {
		return
	}

	writeCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()

	key := constant.CacheKeyCourseTableBindLimitRecords
	now := time.Now()
	cutoff := float64(now.Add(-constant.CourseTableBindLimitRecordTTL).UnixMilli())

	if _, err := s.cache.ZRemRangeByScore(writeCtx, key, math.Inf(-1), cutoff); err != nil {
		logger.Warnf("清理课表绑定上限记录失败: %v", err)
	}
	if err := s.cache.ZAdd(writeCtx, key, float64(now.UnixMilli()), strconv.FormatUint(uint64(userID), 10)); err != nil {
		logger.Warnf("记录课表绑定上限触发失败 user_id=%d: %v", userID, err)
		return
	}
	if err := s.cache.Expire(writeCtx, key, constant.CourseTableBindLimitRecordTTL); err != nil {
		logger.Warnf("设置课表绑定上限记录过期时间失败: %v", err)
	}
}

func (s *CourseTableService) removeCourseTableBindLimitRecord(ctx context.Context, userID uint) {
	if s.cache == nil || userID == 0 {
		return
	}

	writeCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()

	if _, err := s.cache.ZRem(writeCtx, constant.CacheKeyCourseTableBindLimitRecords, strconv.FormatUint(uint64(userID), 10)); err != nil {
		logger.Warnf("删除课表绑定上限记录失败 user_id=%d: %v", userID, err)
	}
}

func (s *CourseTableService) ListCourseTableBindLimitRecords(ctx context.Context, req *request.AdminListBindLimitRecordsRequest) ([]response.AdminBindLimitRecordResponse, int64, error) {
	empty := make([]response.AdminBindLimitRecordResponse, 0)
	if s.cache == nil {
		return empty, 0, nil
	}
	if req == nil {
		req = &request.AdminListBindLimitRecordsRequest{}
	}

	now := time.Now()
	minScore := float64(now.Add(-constant.CourseTableBindLimitRecordTTL).UnixMilli())
	records, err := s.cache.ZRangeByScoreWithScores(ctx, constant.CacheKeyCourseTableBindLimitRecords, minScore, math.Inf(1))
	if err != nil {
		return nil, 0, apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询课表绑定上限记录失败: %w", err))
	}
	if len(records) == 0 {
		return empty, 0, nil
	}

	sort.Slice(records, func(i, j int) bool {
		return records[i].Score > records[j].Score
	})

	userIDs := make([]uint, 0, len(records))
	scores := make(map[uint]float64, len(records))
	for _, record := range records {
		id, err := strconv.ParseUint(record.Member, 10, 64)
		if err != nil || id == 0 {
			continue
		}
		userID := uint(id)
		if _, exists := scores[userID]; exists {
			continue
		}
		userIDs = append(userIDs, userID)
		scores[userID] = record.Score
	}
	if len(userIDs) == 0 {
		return empty, 0, nil
	}

	usersByID, bindCounts, err := s.loadCourseTableBindLimitUsers(ctx, userIDs)
	if err != nil {
		return nil, 0, err
	}

	keyword := strings.ToLower(strings.TrimSpace(req.Keyword))
	items := make([]response.AdminBindLimitRecordResponse, 0, len(userIDs))
	for _, userID := range userIDs {
		user, ok := usersByID[userID]
		if !ok {
			continue
		}
		bindCount := bindCounts[userID]
		if bindCount < constant.CourseTableBindLimit {
			continue
		}
		if keyword != "" && !matchesCourseTableBindLimitKeyword(user, userID, keyword) {
			continue
		}

		items = append(items, response.AdminBindLimitRecordResponse{
			UserID:          user.ID,
			StudentID:       user.StudentID,
			RealName:        user.RealName,
			Nickname:        user.Nickname,
			ClassID:         user.ClassID,
			BindCount:       bindCount,
			LastTriggeredAt: time.UnixMilli(int64(scores[userID])),
		})
	}

	total := int64(len(items))
	pagination := utils.GetPaginationWithLimit(req.Page, req.PageSize, 20, 100)
	start := pagination.Offset
	if start > len(items) {
		start = len(items)
	}
	end := start + pagination.Size
	if end > len(items) {
		end = len(items)
	}

	return items[start:end], total, nil
}

func (s *CourseTableService) loadCourseTableBindLimitUsers(ctx context.Context, userIDs []uint) (map[uint]models.User, map[uint]int, error) {
	usersByID := make(map[uint]models.User, len(userIDs))
	bindCounts := make(map[uint]int, len(userIDs))

	for start := 0; start < len(userIDs); start += bindLimitUserBatchSize {
		end := start + bindLimitUserBatchSize
		if end > len(userIDs) {
			end = len(userIDs)
		}
		chunk := userIDs[start:end]

		var users []models.User
		if err := s.db.WithContext(ctx).
			Select("id", "student_id", "real_name", "nickname", "class_id").
			Where("id IN ?", chunk).
			Find(&users).Error; err != nil {
			return nil, nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询绑定上限用户信息失败: %w", err))
		}
		for _, user := range users {
			usersByID[user.ID] = user
		}

		var bindRecords []models.BindRecord
		if err := s.db.WithContext(ctx).
			Select("user_id", "bind_count").
			Where("user_id IN ?", chunk).
			Find(&bindRecords).Error; err != nil {
			return nil, nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询绑定次数失败: %w", err))
		}
		for _, record := range bindRecords {
			bindCounts[record.UserID] = record.BindCount
		}
	}

	return usersByID, bindCounts, nil
}

func matchesCourseTableBindLimitKeyword(user models.User, userID uint, keyword string) bool {
	if strings.Contains(strconv.FormatUint(uint64(userID), 10), keyword) {
		return true
	}
	fields := []string{user.StudentID, user.RealName, user.Nickname, user.ClassID}
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), keyword) {
			return true
		}
	}
	return false
}
