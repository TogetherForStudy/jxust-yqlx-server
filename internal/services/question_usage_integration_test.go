package services

import (
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/redis/go-redis/v9"
)

func TestQuestionUsageRetry(t *testing.T) {
	addr := os.Getenv("GOJXUST_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set GOJXUST_TEST_REDIS_ADDR for Redis integration")
	}
	ctx := t.Context()
	client := redis.NewClient(&redis.Options{Addr: addr})
	defer client.Close()
	prefix := fmt.Sprintf("test:question:%d:", time.Now().UnixNano())
	keys := []string{prefix + "queue", prefix + "count", prefix + "online", prefix + "dedup"}
	defer client.Del(ctx, keys...)

	push := func(limit int, keys []string) int {
		status, err := pushQuestionUsage.Run(ctx, client, keys, limit, "task",
			constant.TaskTypePractice, 7, 123, int(constant.IdempotencyExpiration/time.Second)).Int()
		if err != nil {
			t.Error(err)
		}
		return status
	}
	if push(0, keys) != 0 || client.Exists(ctx, keys[3]).Val() != 0 {
		t.Fatal("full queue consumed an idempotency key")
	}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if status := push(1, keys); status != 1 && status != 2 {
				t.Errorf("unexpected status %d", status)
			}
		})
	}
	wg.Wait()
	if client.LLen(ctx, keys[0]).Val() != 1 || client.Get(ctx, keys[1]).Val() != "1" {
		t.Fatal("concurrent retries must enqueue and increment once")
	}
	if ttl := client.TTL(ctx, keys[3]).Val(); ttl <= 0 || ttl > constant.IdempotencyExpiration {
		t.Fatalf("unexpected dedup TTL %v", ttl)
	}
	if push(4, keys[:3]) != 1 || push(4, keys[:3]) != 1 || client.Get(ctx, keys[1]).Val() != "3" {
		t.Fatal("legacy requests without a key should count independently")
	}
}
