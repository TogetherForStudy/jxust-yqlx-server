// Package cache provides a simple in-memory cache implementation.
package cache

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// ZMember 有序集合成员及其分值
type ZMember struct {
	Member string
	Score  float64
}

type Cache interface {
	Pipeline() redis.Pipeliner
	RunScript(ctx context.Context, script *redis.Script, keys []string, args ...any) *redis.Cmd

	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key string, value string, expiration *time.Duration) error
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)

	// 计数器
	Incr(ctx context.Context, key string) (int64, error)
	Decr(ctx context.Context, key string) (int64, error)

	// 分布式锁
	// Lock 尝试获取分布式锁，返回是否成功获取
	Lock(ctx context.Context, key string, expiration time.Duration) (bool, error)
	// Unlock 释放分布式锁
	Unlock(ctx context.Context, key string) error
	// SetNX 仅当key不存在时设置值
	SetNX(ctx context.Context, key string, value string, expiration time.Duration) (bool, error)

	// Set 操作
	// SAdd 向集合中添加成员
	SAdd(ctx context.Context, key string, members ...interface{}) (int64, error)
	// SCard 获取集合的成员数量
	SCard(ctx context.Context, key string) (int64, error)
	// SIsMember 检查成员是否在集合中
	SIsMember(ctx context.Context, key string, member interface{}) (bool, error)
	// SMembers 获取集合中的全部成员
	SMembers(ctx context.Context, key string) ([]string, error)
	// SRem 从集合中移除成员
	SRem(ctx context.Context, key string, members ...interface{}) (int64, error)
	// GetInt 获取整数值（用于计数器）
	GetInt(ctx context.Context, key string) (int64, error)
	// Expire 设置key的过期时间
	Expire(ctx context.Context, key string, expiration time.Duration) error

	// Sorted Set 操作
	// ZAdd 向有序集合中添加成员，score 为时间戳
	ZAdd(ctx context.Context, key string, score float64, member interface{}) error
	// ZCount 统计有序集合中 score 在指定范围内的成员数量
	ZCount(ctx context.Context, key string, min, max float64) (int64, error)
	// ZRangeByScore 获取有序集合中 score 在指定范围内的成员
	ZRangeByScore(ctx context.Context, key string, min, max float64) ([]string, error)
	// ZRangeByScoreWithScores 获取有序集合中 score 在指定范围内的成员及其分值
	ZRangeByScoreWithScores(ctx context.Context, key string, min, max float64) ([]ZMember, error)
	// ZRem 从有序集合中移除成员
	ZRem(ctx context.Context, key string, members ...interface{}) (int64, error)
	// ZRemRangeByScore 移除有序集合中 score 在指定范围内的成员
	ZRemRangeByScore(ctx context.Context, key string, min, max float64) (int64, error)

	// List 操作
	// LPush 向列表左侧添加成员
	LPush(ctx context.Context, key string, values ...interface{}) (int64, error)
	// RPop 从列表右侧弹出一个成员
	RPop(ctx context.Context, key string) (string, error)
	LIndex(ctx context.Context, key string, index int64) (string, error)
	// LLen 获取列表长度
	LLen(ctx context.Context, key string) (int64, error)

	Close() error
}

// GlobalCache is a global instance of Cache that can be used throughout the application.
var GlobalCache Cache

// DefaultExpiration is the default expiration time for cache items.
var DefaultExpiration = 30 * time.Minute
