package bootstrap

import (
	"context"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/worker"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"

	"gorm.io/gorm"
)

// 每分钟汇总一次，数据库等待和批次计数均为本周期增量。
func reportRuntimeStats(ctx context.Context, db *gorm.DB, manager *worker.WorkerManager) {
	pool, err := db.DB()
	if err != nil {
		logger.Warnf("Database pool stats unavailable: %v", err)
		return
	}
	syncWorker, _ := manager.GetWorker(constant.QuestionSyncWorker)
	prev := pool.Stats()
	ticker := time.NewTicker(constant.RuntimeStatsInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		stats := pool.Stats()
		fields := map[string]any{
			"action":        "runtime_stats",
			"db_max_open":   stats.MaxOpenConnections,
			"db_open":       stats.OpenConnections,
			"db_in_use":     stats.InUse,
			"db_idle":       stats.Idle,
			"db_wait_count": stats.WaitCount - prev.WaitCount,
			"db_wait_us":    (stats.WaitDuration - prev.WaitDuration).Microseconds(),
		}
		prev = stats
		if syncWorker != nil {
			batch := syncWorker.TakeBatchStats()
			fields["worker_name"] = constant.QuestionSyncWorker
			fields["batches"] = batch.Batches
			fields["tasks"] = batch.Tasks
			fields["batch_max_size"] = batch.MaxSize
			fields["batch_total_us"] = batch.TotalDuration.Microseconds()
			fields["batch_max_us"] = batch.MaxDuration.Microseconds()
			fields["empty_polls"] = batch.EmptyPolls
			fields["batch_failures"] = batch.Failures
			fields["batch_limit"] = config.GlobalConfig().SyncWorkerBatchSize
			length, err := cache.GlobalCache.LLen(ctx, constant.QuestionUsageQueue)
			if err == nil {
				fields["queue_depth"] = length
			} else {
				fields["queue_depth_error"] = true
			}
		}
		logger.InfoCtx(ctx, fields)
	}
}
