package constant

import "time"

const (
	QuestionUsageQueue    = "sync:question:usage"
	QuestionUsageDedupKey = "sync:question:dedup:%d:%s:%d:%s"
	// 数据库故障期间限制 Redis 队列占用，满时让客户端获知提交失败。
	QuestionQueueLimit       = 100_000
	QuestionSyncInterval     = 25 * time.Millisecond
	QuestionSyncIdleInterval = 250 * time.Millisecond
	QuestionSyncWorker       = "question-sync"
	QuestionSyncTimeout      = 10 * time.Second
	QuestionCacheTTL         = 2 * time.Minute
	QuestionCacheVersion     = "questions:version"
	QuestionProjectsKey      = "questions:projects"
	QuestionListKey          = "questions:list:%d"
	QuestionDetailKey        = "questions:detail:v2:%d"
	QuestionContentVersion   = 1
	QuestionProjectIDKey     = "questions:project_id:%d"
)
