package worker

import (
	"context"
	"errors"
	"slices"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// QueueProvider defines the interface for queue backends.
// Implementations can use Redis, RabbitMQ, or other message queues.
type QueueProvider interface {
	// Push adds a task to the queue (left push for FIFO with RPop)
	Push(ctx context.Context, queueKey string, taskData string) error

	// Pop removes and returns a task from the queue (right pop for FIFO)
	Pop(ctx context.Context, queueKey string) (string, error)

	// Length returns the current queue length
	Length(ctx context.Context, queueKey string) (int64, error)
}

// RedisQueueProvider implements QueueProvider using Redis lists.
type RedisQueueProvider struct {
	cache cache.Cache
}

// NewRedisQueueProvider creates a new Redis-backed queue provider.
func NewRedisQueueProvider(c cache.Cache) *RedisQueueProvider {
	return &RedisQueueProvider{
		cache: c,
	}
}

// Push adds a task to the queue using LPUSH (left push).
func (r *RedisQueueProvider) Push(ctx context.Context, queueKey string, taskData string) error {
	_, err := r.cache.LPush(ctx, queueKey, taskData)
	return err
}

// Pop removes and returns a task from the queue using RPOP (right pop).
// Returns empty string if queue is empty.
func (r *RedisQueueProvider) Pop(ctx context.Context, queueKey string) (string, error) {
	return r.cache.RPop(ctx, queueKey)
}

// Length returns the current queue length using LLEN.
func (r *RedisQueueProvider) Length(ctx context.Context, queueKey string) (int64, error) {
	return r.cache.LLen(ctx, queueKey)
}

// 同一队列只有一个待确认批次。先保存再裁剪，进程退出后下一轮仍能取回原批次。
// LRANGE 从左向右读取，反转后按 LPUSH + RPOP 的先入先出顺序处理。
var claimBatch = redis.NewScript(`
if redis.call('EXISTS', KEYS[2]) == 0 then
    local items = redis.call('LRANGE', KEYS[1], -tonumber(ARGV[1]), -1)
    if #items == 0 then return {} end
    redis.call('RPUSH', KEYS[2], ARGV[2], unpack(items))
    redis.call('LTRIM', KEYS[1], 0, -#items - 1)
end
return redis.call('LRANGE', KEYS[2], 0, -1)
`)

var ackBatch = redis.NewScript(`
if redis.call('LINDEX', KEYS[1], 0) == ARGV[1] then
    return redis.call('DEL', KEYS[1])
end
return 0
`)

func (r *RedisQueueProvider) Claim(ctx context.Context, key string, limit int) (*Batch, error) {
	pending := key + ":pending"
	items, err := r.cache.RunScript(ctx, claimBatch, []string{key, pending}, limit, uuid.NewString()).StringSlice()
	if err != nil || len(items) == 0 {
		return nil, err
	}
	id, data := items[0], items[1:]
	slices.Reverse(data)
	return &Batch{
		ID:   id,
		Data: data,
		Current: func(ctx context.Context) (bool, error) {
			current, err := r.cache.LIndex(ctx, pending, 0)
			if errors.Is(err, redis.Nil) {
				return false, nil
			}
			return current == id, err
		},
	}, nil
}

func (r *RedisQueueProvider) Ack(ctx context.Context, key, id string) error {
	return r.cache.RunScript(ctx, ackBatch, []string{key + ":pending"}, id).Err()
}
