package services

import (
	"context"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"

	json "github.com/bytedance/sonic"
	"github.com/redis/go-redis/v9"
)

// 读版本与读数据放在同一次 Redis 往返中。管理端更新后，即使旧查询晚于
// 更新完成，也只能回填旧版本的键。TTL 同时覆盖直接导入 MySQL 的题库。
var readQuestionCache = redis.NewScript(`
local version = redis.call('GET', KEYS[1]) or '0'
local key = KEYS[2] .. ':' .. version
return {key, redis.call('GET', key) or ''}
`)

// 仅缓存与用户无关的静态数据。并发回源会共享结果，调用方修改前必须复制。
func questionData[T any](ctx context.Context, s *QuestionService, key string, load func() (T, error)) (T, error) {
	ca := cache.GlobalCache
	cacheable := false
	if ca != nil {
		fields, err := ca.RunScript(ctx, readQuestionCache, []string{constant.QuestionCacheVersion, key}).StringSlice()
		if err == nil && len(fields) == 2 {
			key, cacheable = fields[0], true
			var value T
			if fields[1] != "" && json.UnmarshalString(fields[1], &value) == nil {
				return value, nil
			}
		}
	}

	result, err, _ := s.loads.Do(key, func() (any, error) {
		value, err := load()
		if err != nil {
			return nil, err
		}
		if cacheable {
			if data, err := json.MarshalString(value); err == nil {
				ttl := constant.QuestionCacheTTL
				_ = ca.Set(ctx, key, data, &ttl)
			}
		}
		return value, nil
	})
	if err != nil {
		var zero T
		return zero, err
	}
	return result.(T), nil
}

func (s *QuestionService) invalidateQuestions(ctx context.Context) {
	if cache.GlobalCache == nil {
		return
	}
	// DB 写入已提交，客户端断开也要完成失效操作。
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if _, err := cache.GlobalCache.Incr(ctx, constant.QuestionCacheVersion); err != nil {
		logger.WarnCtx(ctx, map[string]any{"action": "question_cache_invalidation_failed", "error": err.Error()})
	}
}
