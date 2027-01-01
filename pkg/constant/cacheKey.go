package constant

import "time"

const CourseTableBindLimit = 2

const (
	CacheKeyConversationInfo            = "conversation:info:%d:%d"        // userID:conversationID basic metadata cache
	CacheKeyAgentCheckpoint             = "agent:checkpoint:%s"            // checkpointID
	CacheKeyUserFeatures                = "user_features:%d"               // 用户功能列表缓存
	CacheKeyFeatureEnabled              = "feature_enabled:%s"             // 功能全局开关缓存
	CacheKeyCourseTableBindLimitRecords = "coursetable:bind_limit:records" // 课表绑定上限触发记录
)

// Cache TTL
const (
	UserFeaturesCacheTTL          = 5 * time.Minute    // 用户功能列表缓存5分钟
	FeatureEnabledCacheTTL        = 10 * time.Minute   // 功能开关缓存10分钟
	CourseTableBindLimitRecordTTL = 7 * 24 * time.Hour // 课表绑定上限触发记录保留7天
	MaterialListTTL               = time.Minute
	MaterialHotWordsTTL           = 10 * time.Minute
	MaterialTotalTopTTL           = 5 * time.Minute
	MaterialWeekTopTTL            = 3 * time.Minute
	MaterialRefreshGrace          = time.Minute
	MaterialWarmInterval          = 30 * time.Second
	MaterialRefreshAhead          = 45 * time.Second
	MaterialSearchCacheSize       = 64
	MaterialCacheRowLimit         = 50
	DictionaryIDsTTL              = 5 * time.Minute
	DictionaryMaxCachedIDs        = 100_000
	SnapshotLoadTimeout           = 5 * time.Second
	DailyLoginCacheTTL            = 48 * time.Hour
)
