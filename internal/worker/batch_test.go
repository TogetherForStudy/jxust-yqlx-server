package worker

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
)

type testBatchQueue struct {
	QueueProvider
	TaskProcessor
	batches chan *Batch
}

func (q *testBatchQueue) Claim(context.Context, string, int) (*Batch, error) {
	select {
	case b := <-q.batches:
		return b, nil
	default:
		return nil, nil
	}
}

func (q *testBatchQueue) ProcessBatch(context.Context, *Batch) error { return nil }

func (q *testBatchQueue) Ack(context.Context, string, string) error {
	return nil
}

func TestBatchIdleWakeAndStats(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		wake := make(chan struct{}, 1)
		queue := &testBatchQueue{batches: make(chan *Batch, 1)}
		w := NewWorker(WorkerConfig{
			ProcessInterval: constant.QuestionSyncInterval,
			MaxIdleInterval: constant.QuestionSyncIdleInterval,
			Wake:            wake,
		}, queue, queue)
		w.Start(t.Context())
		defer w.Stop(time.Second)
		synctest.Wait()
		time.Sleep(time.Second)
		synctest.Wait()
		// 空轮询发生在 25、75、175、375、625、875ms。
		if stats := w.TakeBatchStats(); stats.EmptyPolls != 6 {
			t.Fatalf("unexpected idle stats: %+v", stats)
		}
		queue.batches <- &Batch{Data: []string{"one", "two"}}
		wake <- struct{}{}
		synctest.Wait()
		if stats := w.TakeBatchStats(); stats.Tasks != 2 || stats.Batches != 1 || stats.MaxSize != 2 {
			t.Fatalf("wake did not drain the batch: %+v", stats)
		}
		queue.batches <- &Batch{Data: []string{"three"}}
		time.Sleep(constant.QuestionSyncInterval)
		synctest.Wait()
		if stats := w.TakeBatchStats(); stats.Tasks != 1 || stats.Batches != 1 || stats.MaxSize != 1 {
			t.Fatalf("active poll did not resume: %+v", stats)
		}
	})
}
