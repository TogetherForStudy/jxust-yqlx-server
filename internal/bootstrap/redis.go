package bootstrap

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/redis"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"

	"gorm.io/gorm"
)

// InitRedisCache 初始化Redis客户端并建立缓存连接。
// 当Redis不可用时会优雅降级，相关功能（幂等性等）将被禁用。
func InitRedisCache(cfg *config.Config) {
	if cfg.RedisHost == "" {
		logger.Warnf("Redis host not configured, idempotency feature will be disabled")
		return
	}

	redisCli := redis.NewRedisCli(cfg)
	if redisCli == nil {
		logger.Warnf("Failed to create Redis client, idempotency feature will be disabled")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := redisCli.GetRedisCli().Ping(ctx).Err(); err != nil {
		logger.Warnf("Redis connection failed: %v, idempotency feature will be disabled", err)
		return
	}

	cache.NewRedisCache(redisCli)
	logger.Infof("Redis cache initialized successfully, idempotency feature enabled")
}

const redisSAddChunkSize = 2000

// InitProjectRedisDataAsync 在后台回填刷题热数据，不挡住 HTTP 端口。
func InitProjectRedisDataAsync(db *gorm.DB) {
	if db == nil || cache.GlobalCache == nil {
		return
	}
	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				logger.Errorf("project redis warmup panic: %v", rec)
			}
		}()
		InitProjectRedisData(db)
	}()
}

// InitProjectRedisData 将缺失的项目热数据从数据库补进 Redis。
// project:usage:{id} 已存在则跳过该项目（重启 apiserver 不会清 Redis，运行中 Incr 是准的）。
// 不删除已有键，避免覆盖启动后已经打进来的计数。
func InitProjectRedisData(db *gorm.DB) {
	if cache.GlobalCache == nil {
		return
	}

	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	logger.Info("Initializing project Redis data from database...")

	var projects []models.QuestionProject
	const maxRetries = 3
	for i := 0; i < maxRetries; i++ {
		if err := db.WithContext(ctx).Where("is_active = ?", true).Select("id").Find(&projects).Error; err != nil {
			if i < maxRetries-1 {
				wait := time.Duration(i+1) * time.Second
				logger.Warnf("Failed to load projects (attempt %d/%d): %v, retrying in %v...", i+1, maxRetries, err, wait)
				time.Sleep(wait)
				continue
			}
			logger.Warnf("Failed to load projects after %d attempts: %v", maxRetries, err)
			return
		}
		break
	}

	if len(projects) == 0 {
		logger.Info("No active projects found, skipping Redis data initialization")
		return
	}

	projectIDs := make([]uint, len(projects))
	for i, p := range projects {
		projectIDs[i] = p.ID
	}

	missing := projectsMissingUsageKeys(ctx, cache.GlobalCache, projectIDs)
	cached := len(projectIDs) - len(missing)
	logger.Infof("project redis warmup: %d active, %d already cached, %d to backfill", len(projectIDs), cached, len(missing))
	if len(missing) == 0 {
		logger.Infof("project redis warmup skipped, keys already present (%s)", time.Since(start).Truncate(time.Millisecond))
		return
	}

	projectUserSets := syncProjectUserSets(ctx, db, missing)
	projectUsageCounts := syncProjectUsageCounts(ctx, db, missing)

	noExpiration := time.Duration(0)
	for _, projectID := range missing {
		userSetKey := fmt.Sprintf("project:users:%d", projectID)
		usageKey := fmt.Sprintf("project:usage:%d", projectID)

		if userIDs := projectUserSets[projectID]; len(userIDs) > 0 {
			if err := saddUserIDs(ctx, userSetKey, userIDs); err != nil {
				logger.Warnf("Failed to populate user set for project %d: %v", projectID, err)
			}
		}

		exists, err := cache.GlobalCache.Exists(ctx, usageKey)
		if err != nil {
			logger.Warnf("Failed to check usage key for project %d: %v", projectID, err)
			continue
		}
		if exists {
			continue
		}
		usageCount := projectUsageCounts[projectID]
		if err := cache.GlobalCache.Set(ctx, usageKey, strconv.FormatInt(usageCount, 10), &noExpiration); err != nil {
			logger.Warnf("Failed to set usage count for project %d: %v", projectID, err)
		}
	}

	logger.Infof("project redis warmup backfilled %d projects in %s", len(missing), time.Since(start).Truncate(time.Millisecond))
}

type keyExistence interface {
	Exists(ctx context.Context, key string) (bool, error)
}

func projectsMissingUsageKeys(ctx context.Context, ca keyExistence, ids []uint) []uint {
	if ca == nil || len(ids) == 0 {
		return nil
	}
	missing := make([]uint, 0, len(ids))
	for _, id := range ids {
		ok, err := ca.Exists(ctx, fmt.Sprintf("project:usage:%d", id))
		if err != nil {
			logger.Warnf("Failed to check usage key for project %d: %v", id, err)
			missing = append(missing, id)
			continue
		}
		if !ok {
			missing = append(missing, id)
		}
	}
	return missing
}

func saddUserIDs(ctx context.Context, key string, userIDs []uint) error {
	for i := 0; i < len(userIDs); i += redisSAddChunkSize {
		end := i + redisSAddChunkSize
		if end > len(userIDs) {
			end = len(userIDs)
		}
		members := make([]interface{}, end-i)
		for j, uid := range userIDs[i:end] {
			members[j] = strconv.FormatUint(uint64(uid), 10)
		}
		if _, err := cache.GlobalCache.SAdd(ctx, key, members...); err != nil {
			return err
		}
	}
	return nil
}

// syncProjectUserSets 批量查询所有活跃项目的用户集合。
// idx_user_project_usages_project_id 索引保证 WHERE project_id IN (...) 走索引。
func syncProjectUserSets(ctx context.Context, db *gorm.DB, projectIDs []uint) map[uint][]uint {
	result := make(map[uint][]uint, len(projectIDs))

	type row struct {
		ProjectID uint
		UserID    uint
	}
	var rows []row
	if err := db.WithContext(ctx).Model(&models.UserProjectUsage{}).
		Select("project_id, user_id").
		Where("project_id IN ?", projectIDs).
		Find(&rows).Error; err != nil {
		logger.Warnf("Failed to load project user sets: %v", err)
		return result
	}

	for _, r := range rows {
		result[r.ProjectID] = append(result[r.ProjectID], r.UserID)
	}
	return result
}

// syncProjectUsageCounts 按项目汇总刷题次数。
// INNER JOIN 从 usages 出发，避免 LEFT JOIN 对无记录题目做空探测。
// 调用方已把 result 预置为 0，没有 usage 的项目保持 0。
func syncProjectUsageCounts(ctx context.Context, db *gorm.DB, projectIDs []uint) map[uint]int64 {
	result := make(map[uint]int64, len(projectIDs))
	// 初始化所有项目为 0
	for _, id := range projectIDs {
		result[id] = 0
	}

	type row struct {
		ProjectID uint
		Total     int64
	}
	var rows []row
	if err := db.WithContext(ctx).Table("user_question_usages uq").
		Select("q.project_id, SUM(uq.study_count + uq.practice_count) AS total").
		Joins("INNER JOIN questions q ON q.id = uq.question_id").
		Where("q.is_active = ? AND q.project_id IN ?", true, projectIDs).
		Group("q.project_id").
		Scan(&rows).Error; err != nil {
		logger.Warnf("Failed to load project usage counts: %v", err)
		return result
	}

	for _, r := range rows {
		result[r.ProjectID] = r.Total
	}
	return result
}
