package constant

import "time"

const RuntimeStatsInterval = time.Minute

// Task Types
const (
	TaskTypeStudy    = "study"
	TaskTypePractice = "practice"
	TaskTypeUsage    = "usage"

	// 限制单次 Redis 脚本和 SQL 的大小，独立于每轮消费上限。
	MaxTaskBatchSize = 256
)
