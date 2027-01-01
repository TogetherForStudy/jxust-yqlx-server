package bootstrap

import (
	"context"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/metrics"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/worker"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"

	"gorm.io/gorm"
)

// Align windows to wall-clock minutes. Sample the primary only. The bridge still
// flushes its own request counters after the proxy drains its connections.
func (a *App) reportRuntimeStats(ctx context.Context, archive *metrics.Archive) {
	sample := runtimeSampler(a.db, a.workerManager)
	syncTimer := time.NewTicker(time.Second)
	defer syncTimer.Stop()
	end := time.Now().Truncate(time.Minute).Add(constant.RuntimeStatsInterval)
	timer := time.NewTimer(time.Until(end))
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			flushStats(archive, time.Now().Add(time.Second), sample())
			if archive != nil {
				archive.Close(&metrics.Default)
			}
			return
		case <-syncTimer.C:
			if err := metrics.Default.Sync(); err != nil {
				logger.Errorf("Cannot sync metrics journal: %v", err)
			}
		case <-timer.C:
			flushStats(archive, end, sample())
			if archive == nil && a.cfg.MetricsDir() != "" {
				archive = a.openArchive()
			}
			end = time.Now().Truncate(time.Minute).Add(constant.RuntimeStatsInterval)
			timer.Reset(time.Until(end))
		}
	}
}

func flushStats(archive *metrics.Archive, before time.Time, stats map[string]any) {
	for _, m := range metrics.Default.Take(before, stats) {
		if archive != nil {
			if err := archive.Save(m); err == nil {
				continue
			} else {
				logger.Errorf("Cannot save metrics for %d: %v", m.Time, err)
			}
		}
		// Retain basic diagnostics even with a read-only or full log volume.
		logger.L().Infow("runtime_stats", "minute", m.Time, "runtime", m.Runtime, "requests", m.Seconds,
			"study", m.Study.Count, "practice", m.Practice.Count)
	}
}

func runtimeSampler(db *gorm.DB, manager *worker.WorkerManager) func() map[string]any {
	if manager == nil {
		return func() map[string]any { return nil }
	}
	pool, err := db.DB()
	if err != nil {
		logger.Warnf("Database pool stats unavailable: %v", err)
		return func() map[string]any { return nil }
	}
	syncWorker, _ := manager.GetWorker(constant.QuestionSyncWorker)
	prev := pool.Stats()
	previousHost := readHostStats()
	return func() map[string]any {
		stats := pool.Stats()
		fields := map[string]any{
			"db_max_open":   stats.MaxOpenConnections,
			"db_open":       stats.OpenConnections,
			"db_in_use":     stats.InUse,
			"db_idle":       stats.Idle,
			"db_wait_count": stats.WaitCount - prev.WaitCount,
			"db_wait_us":    (stats.WaitDuration - prev.WaitDuration).Microseconds(),
		}
		prev = stats
		host := readHostStats()
		host.record(previousHost, fields)
		previousHost = host
		if syncWorker != nil {
			batch := syncWorker.TakeBatchStats()
			fields["batches"] = batch.Batches
			fields["tasks"] = batch.Tasks
			fields["batch_max_size"] = batch.MaxSize
			fields["batch_total_us"] = batch.TotalDuration.Microseconds()
			fields["batch_max_us"] = batch.MaxDuration.Microseconds()
			fields["empty_polls"] = batch.EmptyPolls
			fields["batch_failures"] = batch.Failures
			fields["batch_limit"] = config.GlobalConfig().SyncWorkerBatchSize
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			length, err := cache.GlobalCache.LLen(ctx, constant.QuestionUsageQueue)
			if err == nil {
				fields["queue_depth"] = length
			} else {
				fields["queue_depth_error"] = true
			}
		}
		return fields
	}
}
