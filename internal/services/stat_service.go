package services

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type StatService struct {
	db *gorm.DB
}

func NewStatService(db *gorm.DB) *StatService {
	return &StatService{db: db}
}

// GetSystemOnlineCount 获取系统在线人数
// 使用 Sorted Set，只统计最近1分钟内有活动的用户
// 不主动清理过期数据，只统计有效范围内的用户，过期数据不影响统计结果
func (s *StatService) GetSystemOnlineCount(ctx context.Context) (int64, error) {
	if cache.GlobalCache == nil {
		return 0, apperr.New(constant.StatServiceUnavailable)
	}

	key := "online:system"
	now := float64(time.Now().Unix())
	// 只统计最近1分钟内的用户（score >= now - 60）
	minScore := now - 60
	maxScore := now + 1 // 包含当前时间

	// 统计最近1分钟内的用户数量（不清理过期数据，只统计有效范围）
	count, err := cache.GlobalCache.ZCount(ctx, key, minScore, maxScore)
	if err != nil {
		return 0, apperr.Wrap(constant.StatServiceUnavailable, err)
	}

	return count, nil
}

// GetProjectOnlineCount 获取项目在线人数
// 使用 Sorted Set，只统计最近1分钟内有活动的用户
// 不主动清理过期数据，只统计有效范围内的用户，过期数据不影响统计结果
// 如果传入了userID（>0），则在统计前先更新该用户的在线状态
func (s *StatService) GetProjectOnlineCount(ctx context.Context, projectID uint, userID ...uint) (int64, error) {
	if cache.GlobalCache == nil {
		return 0, apperr.New(constant.StatServiceUnavailable)
	}

	key := fmt.Sprintf("online:project:%d", projectID)
	now := float64(time.Now().Unix())

	// 如果传入了userID，先更新该用户的在线状态
	if len(userID) > 0 && userID[0] > 0 {
		userIDStr := fmt.Sprintf("%d", userID[0])
		_ = cache.GlobalCache.ZAdd(ctx, key, now, userIDStr)
	}

	// 只统计最近1分钟内的用户（score >= now - 60）
	minScore := now - 60
	maxScore := now + 1 // 包含当前时间

	// 统计最近1分钟内的用户数量（不清理过期数据，只统计有效范围）
	count, err := cache.GlobalCache.ZCount(ctx, key, minScore, maxScore)
	if err != nil {
		return 0, apperr.Wrap(constant.StatServiceUnavailable, err)
	}

	return count, nil
}

// GetAllProjectsOnlineCount 获取所有启用项目的在线人数
func (s *StatService) GetAllProjectsOnlineCount(ctx context.Context) ([]response.AllProjectsOnlineStatItem, error) {
	if cache.GlobalCache == nil {
		return nil, apperr.New(constant.StatServiceUnavailable)
	}

	// 查询所有启用的项目
	var projects []struct {
		ID   uint
		Name string
	}
	if err := s.db.WithContext(ctx).Table("question_projects").
		Select("id, name").
		Where("is_active = ? AND deleted_at IS NULL", true).
		Order("sort ASC, id ASC").
		Scan(&projects).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询启用项目列表失败: %w", err))
	}

	now := time.Now().Unix()
	minScore := strconv.FormatInt(now-60, 10)
	maxScore := strconv.FormatInt(now+1, 10)
	pipe := cache.GlobalCache.Pipeline()
	counts := make([]*redis.IntCmd, len(projects))
	for i, project := range projects {
		key := fmt.Sprintf("online:project:%d", project.ID)
		counts[i] = pipe.ZCount(ctx, key, minScore, maxScore)
	}
	// 每条命令单独取值，失败的项目仍按 0 返回。
	_, _ = pipe.Exec(ctx)
	items := make([]response.AllProjectsOnlineStatItem, len(projects))
	for i, project := range projects {
		items[i] = response.AllProjectsOnlineStatItem{
			ProjectID:   project.ID,
			ProjectName: project.Name,
			OnlineCount: counts[i].Val(),
		}
	}

	return items, nil
}

// GetMealStats 按推荐发生的北京时间统计人数，跨零点的夜宵按实际使用日期计入。
func (s *StatService) GetMealStats(ctx context.Context) (*response.MealStatsResponse, error) {
	if s.db == nil {
		return nil, apperr.New(constant.StatServiceUnavailable)
	}
	db := s.db.WithContext(ctx)
	stats := response.MealStatsResponse{
		TopLikes:    []response.MealRankingItem{},
		TopDislikes: []response.MealRankingItem{},
	}
	now := s.db.NowFunc().In(utils.GetChinaLocation())
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	// 驱动以 loc=Local 读写 DATETIME。逐日传入北京时间边界，一次查询返回含零值的各天人数。
	days := make([]string, constant.MealStatsDays)
	args := make([]any, 0, len(days)*3)
	for i := range days {
		start := today.AddDate(0, 0, -i)
		days[i] = `SELECT ? AS date, COUNT(DISTINCT user_id) AS user_count
			FROM meal_draws WHERE created_at >= ? AND created_at < ?`
		args = append(args, start.Format(time.DateOnly), start, start.AddDate(0, 0, 1))
	}
	if err := db.Raw(strings.Join(days, " UNION ALL ")+" ORDER BY date DESC", args...).Scan(&stats.DailyUsers).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("统计每日推荐人数失败: %w", err))
	}

	var rankings []struct {
		response.MealRankingItem
		Rating int8
	}
	err := db.Raw(`WITH ranked AS (
		SELECT meal_id, rating, COUNT(*) AS votes,
			ROW_NUMBER() OVER (PARTITION BY rating ORDER BY COUNT(*) DESC, meal_id ASC) AS position_in_rank
		FROM meal_votes WHERE rating IN (1, -1)
		GROUP BY rating, meal_id
	)
	SELECT m.id, m.name, m.campus, m.location, m.tip, m.enabled, r.rating, r.votes
	FROM ranked AS r JOIN meals AS m ON m.id = r.meal_id
	WHERE r.position_in_rank <= ?
	ORDER BY r.rating DESC, r.position_in_rank`, constant.MealRankingLimit).Scan(&rankings).Error
	if err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询菜品投票排行失败: %w", err))
	}
	for _, item := range rankings {
		if item.Rating == 1 {
			stats.TopLikes = append(stats.TopLikes, item.MealRankingItem)
		} else {
			stats.TopDislikes = append(stats.TopDislikes, item.MealRankingItem)
		}
	}
	return &stats, nil
}

func (s *StatService) GetCountdownCountsByUser(ctx context.Context, page, pageSize int) ([]response.AdminUserCountStatResponse, int64, error) {
	return s.getUserCountStats(ctx, "countdowns", page, pageSize)
}

func (s *StatService) GetStudyTaskCountsByUser(ctx context.Context, page, pageSize int) ([]response.AdminUserCountStatResponse, int64, error) {
	return s.getUserCountStats(ctx, "study_tasks", page, pageSize)
}

func (s *StatService) GetGPABackupCountsByUser(ctx context.Context, page, pageSize int) ([]response.AdminUserCountStatResponse, int64, error) {
	return s.getUserCountStats(ctx, "gpa_backups", page, pageSize)
}

func (s *StatService) getUserCountStats(ctx context.Context, tableName string, page, pageSize int) ([]response.AdminUserCountStatResponse, int64, error) {
	if s.db == nil {
		return nil, 0, apperr.New(constant.StatServiceUnavailable)
	}

	var total int64
	groupedQuery := s.db.WithContext(ctx).Table(tableName).Select("user_id").Group("user_id")
	if err := s.db.WithContext(ctx).Table("(?) AS grouped", groupedQuery).Count(&total).Error; err != nil {
		return nil, 0, apperr.Wrap(constant.CommonInternal, fmt.Errorf("统计 %s 用户分组总数失败: %w", tableName, err))
	}

	pagination := utils.GetPagination(page, pageSize)
	var result []response.AdminUserCountStatResponse
	if err := s.db.WithContext(ctx).Table(tableName).
		Select("user_id, COUNT(*) AS count").
		Group("user_id").
		Order("count DESC, user_id ASC").
		Offset(pagination.Offset).
		Limit(pagination.Size).
		Scan(&result).Error; err != nil {
		return nil, 0, apperr.Wrap(constant.CommonInternal, fmt.Errorf("统计 %s 用户分组失败: %w", tableName, err))
	}

	return result, total, nil
}
