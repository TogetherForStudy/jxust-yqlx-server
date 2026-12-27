package services

import (
	"context"
	"sync"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
)

// readSnapshot 只保留一份只读列表。同一时间的请求共用一次查询，可各自取消等待。
type readSnapshot[T any] struct {
	mu       sync.Mutex
	current  *snapshotEntry[T]
	loading  *snapshotEntry[T]
	staleFor time.Duration // 仅允许榜单在刷新期间短暂使用上次成功的结果。
}

type snapshotEntry[T any] struct {
	ready   chan struct{}
	expires time.Time
	rows    []T
	err     error
}

func (s *readSnapshot[T]) get(ctx context.Context, ttl time.Duration, load func(context.Context) ([]T, error)) ([]T, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.Lock()
	now := time.Now()
	current := s.current
	if current != nil && now.Before(current.expires) {
		s.mu.Unlock()
		return current.rows, nil
	}
	entry := s.loading
	if entry == nil {
		entry = &snapshotEntry[T]{ready: make(chan struct{})}
		s.loading = entry
		go func() {
			loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), constant.SnapshotLoadTimeout)
			defer cancel()
			entry.rows, entry.err = load(loadCtx)

			s.mu.Lock()
			defer s.mu.Unlock()
			if s.loading == entry {
				s.loading = nil
				if entry.err == nil {
					entry.expires = time.Now().Add(ttl)
					s.current = entry
				}
			}
			close(entry.ready)
		}()
	}
	s.mu.Unlock()
	if current != nil && now.Before(current.expires.Add(s.staleFor)) {
		return current.rows, nil
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-entry.ready:
		return entry.rows, entry.err
	}
}

// clear 丢弃现有条目，包括尚未完成的查询，避免旧查询覆盖新数据。
func (s *readSnapshot[T]) clear() {
	s.mu.Lock()
	s.current = nil
	s.loading = nil
	s.mu.Unlock()
}
