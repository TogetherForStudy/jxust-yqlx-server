package services

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
)

func TestMaterialRankingSharesLoadButIsolatesResults(t *testing.T) {
	var ranking readSnapshot[int]
	var loads atomic.Int32
	load := func(ctx context.Context, limit int) ([]int, error) {
		loads.Add(1)
		rows := make([]int, limit)
		for i := range rows {
			rows[i] = i + 1
		}
		return rows, nil
	}
	var wg sync.WaitGroup
	for i := range 64 {
		wg.Go(func() {
			limit := 1 + i%50
			rows, err := cachedMaterialList(t.Context(), &ranking, limit, time.Minute, load)
			if err != nil || len(rows) != limit || rows[0] != 1 {
				t.Errorf("limit=%d rows=%v err=%v", limit, rows, err)
				return
			}
			rows[0] = -1
		})
	}
	wg.Wait()
	if loads.Load() != 1 {
		t.Fatalf("shared loads = %d", loads.Load())
	}
	rows, err := cachedMaterialList(t.Context(), &ranking, 80, time.Minute, load)
	if err != nil || len(rows) != 80 {
		t.Fatalf("large request returned %d rows, err=%v", len(rows), err)
	}
}

func TestRankingRefreshAndHardExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		snapshot := readSnapshot[int]{staleFor: time.Minute}
		loads := 0
		release := make(chan struct{})
		load := func(context.Context) ([]int, error) {
			loads++
			if loads == 2 {
				<-release
			}
			return []int{loads}, nil
		}
		check := func(want int) {
			t.Helper()
			rows, err := snapshot.get(t.Context(), time.Minute, load)
			if err != nil || len(rows) != 1 || rows[0] != want {
				t.Fatalf("want %d, got %v (%v)", want, rows, err)
			}
		}
		check(1)
		time.Sleep(time.Minute)
		check(1)
		synctest.Wait()
		check(1)
		close(release)
		synctest.Wait()
		check(2)
		time.Sleep(2 * time.Minute)
		check(3)
	})
}

func TestRankingPrewarm(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var snapshot readSnapshot[int]
		loads := 0
		load := func(context.Context) ([]int, error) {
			loads++
			if loads == 2 {
				return nil, errors.New("refresh failed")
			}
			return []int{loads}, nil
		}
		warm := func() error {
			_, err := snapshot.refresh(t.Context(), constant.MaterialWeekTopTTL, constant.MaterialRefreshAhead, load)
			return err
		}
		if warm() != nil || warm() != nil || loads != 1 {
			t.Fatal("fresh ranking reloaded")
		}
		time.Sleep(constant.MaterialWeekTopTTL - constant.MaterialRefreshAhead)
		if warm() == nil {
			t.Fatal("expected background refresh error")
		}
		rows, err := snapshot.get(t.Context(), constant.MaterialWeekTopTTL, load)
		if err != nil || rows[0] != 1 {
			t.Fatal("failed refresh evicted current ranking")
		}
		time.Sleep(constant.MaterialWarmInterval)
		if err := warm(); err != nil || loads != 3 {
			t.Fatal("scheduled retry did not refresh ranking")
		}
	})
}

func TestSnapshotInvalidationDuringLoad(t *testing.T) {
	var snapshot readSnapshot[int]
	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = snapshot.get(t.Context(), time.Minute, func(ctx context.Context) ([]int, error) {
			close(started)
			<-release
			return []int{1}, nil
		})
	}()
	<-started
	snapshot.clear()
	load := func(ctx context.Context) ([]int, error) { return []int{2}, nil }
	_, err := snapshot.get(t.Context(), time.Minute, load)
	close(release)
	<-done
	if err != nil {
		t.Fatal(err)
	}
	rows, err := snapshot.get(t.Context(), time.Minute, func(ctx context.Context) ([]int, error) {
		return nil, errors.New("fresh result evicted")
	})
	if err != nil || len(rows) != 1 || rows[0] != 2 {
		t.Fatalf("stale result after invalidation: %v, %v", rows, err)
	}
}

func TestSnapshotRetriesErrorsAndExpiry(t *testing.T) {
	var snapshot readSnapshot[int]
	failure := errors.New("temporary failure")
	_, err := snapshot.get(t.Context(), time.Minute, func(ctx context.Context) ([]int, error) {
		return nil, failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("unexpected error: %v", err)
	}
	_, err = snapshot.get(t.Context(), -time.Second, func(ctx context.Context) ([]int, error) {
		return []int{1}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := snapshot.get(t.Context(), time.Minute, func(ctx context.Context) ([]int, error) {
		return []int{2}, nil
	})
	if err != nil || len(rows) != 1 || rows[0] != 2 {
		t.Fatalf("expired result: %v, %v", rows, err)
	}
}

func TestMaterialSearchCacheIsBoundedAndInvalidated(t *testing.T) {
	service := NewMaterialService(nil)
	first := service.searchSnapshot("first")
	if service.searchSnapshot("first") != first {
		t.Fatal("repeated keyword missed the cache")
	}
	for i := range constant.MaterialSearchCacheSize {
		service.searchSnapshot(strconv.Itoa(i))
	}
	if len(service.searches) != constant.MaterialSearchCacheSize || service.searchSnapshot("first") == first {
		t.Fatal("oldest keyword was not evicted")
	}
	latest := service.searchSnapshot("first")
	service.clearMaterialLists()
	if service.searchSnapshot("first") == latest {
		t.Fatal("stale search after a material update")
	}
}
