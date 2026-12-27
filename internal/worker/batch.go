package worker

import (
	"context"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"
)

// Batch 在确认前可重复领取。处理器需在持有数据库行锁后检查 Current，
// 避免另一个实例已经提交此批次并继续处理后续批次。
type Batch struct {
	ID      string
	Data    []string
	Current func(context.Context) (bool, error)
}

type BatchQueue interface {
	Claim(ctx context.Context, key string, limit int) (*Batch, error)
	Ack(ctx context.Context, key, id string) error
}

type BatchProcessor interface {
	ProcessBatch(ctx context.Context, batch *Batch) error
}

// BatchStats 统计已确认的批次，耗时覆盖领取、处理和确认。
type BatchStats struct {
	Batches, Tasks, EmptyPolls, Failures int
	MaxSize                              int
	TotalDuration, MaxDuration           time.Duration
}

func (w *Worker) recordBatch(n int, err error, duration time.Duration) {
	w.statsMu.Lock()
	defer w.statsMu.Unlock()
	switch {
	case err != nil:
		w.stats.Failures++
	case n == 0:
		w.stats.EmptyPolls++
	default:
		w.stats.Batches++
		w.stats.Tasks += n
		w.stats.MaxSize = max(w.stats.MaxSize, n)
		w.stats.TotalDuration += duration
		w.stats.MaxDuration = max(w.stats.MaxDuration, duration)
	}
}

func (w *Worker) TakeBatchStats() BatchStats {
	w.statsMu.Lock()
	defer w.statsMu.Unlock()
	stats := w.stats
	w.stats = BatchStats{}
	return stats
}

func (w *Worker) processBatches(queue BatchQueue, processor BatchProcessor) int {
	attempt := 0
	processed := 0
	for w.ctx.Err() == nil {
		limit := constant.MaxTaskBatchSize
		if w.config.BatchSize > 0 {
			limit = min(limit, w.config.BatchSize-processed)
			if limit <= 0 {
				return processed
			}
		}

		start := time.Now()
		n, err := w.processBatch(queue, processor, limit)
		w.recordBatch(n, err, time.Since(start))
		if err != nil {
			if !w.waitForRetry(err, attempt) {
				return processed
			}
			attempt++
			continue
		}
		attempt = 0
		processed += n
		if n < limit {
			return processed
		}
	}
	return processed
}

// 提交成功才确认。失败时保留原批次，下一轮按批次 ID 幂等重试。
func (w *Worker) processBatch(queue BatchQueue, processor BatchProcessor, limit int) (int, error) {
	batch, err := queue.Claim(w.ctx, w.config.QueueKey, limit)
	if err != nil || batch == nil {
		return 0, err
	}
	if err := processor.ProcessBatch(w.ctx, batch); err != nil {
		return 0, err
	}
	return len(batch.Data), queue.Ack(w.ctx, w.config.QueueKey, batch.ID)
}

func (w *Worker) waitForRetry(err error, attempt int) bool {
	if w.ctx.Err() != nil {
		return false
	}
	backoff := time.Second << min(attempt, max(0, w.config.MaxRetries))
	logger.ErrorCtx(w.ctx, map[string]any{
		"action": "batch_retry_waiting", "worker_name": w.config.WorkerName,
		"backoff_secs": backoff.Seconds(), "error": err.Error(),
	})
	select {
	case <-w.ctx.Done():
		return false
	case <-time.After(backoff):
		return true
	}
}
