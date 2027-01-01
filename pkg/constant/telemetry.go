package constant

import "time"

const (
	TelemetryMaxBatchSize          = 25
	TelemetryMaxBodyBytes          = 16 * 1024
	TelemetryRateLimitPerMin       = 600
	TelemetryRateLimitWindow       = time.Minute
	TelemetryProjectIDsTTL         = time.Minute
	TelemetryMCPMaxConcurrent      = 2
	TelemetryWriteTimeout          = 2 * time.Second
	TelemetryDeadlockRetries       = 2
	TelemetryRetryDelay            = 10 * time.Millisecond
	TelemetryDefaultStatsDays      = 7
	TelemetryMaxStatsDays          = 30
	TelemetryStatsTopProjectsLimit = 10
	TelemetryStatsTopRoutesLimit   = 10

	TelemetryCacheKeyRateLimit = "telemetry:rl:%s"
)

// Telemetry event allowlist names (Zero-PII)
const (
	TelemetryEventThemeState           = "theme_state"
	TelemetryEventHomeCardsLayout      = "home_cards_layout"
	TelemetryEventDailyWordAction      = "daily_word_action"
	TelemetryEventPomodoroEvent        = "pomodoro_event"
	TelemetryEventDiscoverLinkClick    = "discover_link_click"
	TelemetryEventGPAToolAction        = "gpa_tool_action"
	TelemetryEventScheduleAction       = "schedule_action"
	TelemetryEventReviewSessionSummary = "review_session_summary"
	TelemetryEventSearchQuality        = "search_quality"
	TelemetryEventImageLoadError       = "image_load_error"
	TelemetryEventRequestErrorModal    = "request_error_modal"
	TelemetryEventMCPToolCall          = "mcp_tool_call"
)

// Telemetry daily rollup metric keys
const (
	TelemetryMetricEvents           = "events"
	TelemetryMetricTheme            = "theme"
	TelemetryMetricTopCard          = "top_card"
	TelemetryMetricHiddenCard       = "hidden_card"
	TelemetryMetricAction           = "action"
	TelemetryMetricModeAction       = "mode_action"
	TelemetryMetricLink             = "link"
	TelemetryMetricMode             = "mode"
	TelemetryMetricScope            = "scope"
	TelemetryMetricSettingOn        = "setting_on"
	TelemetryMetricSettingTotal     = "setting_total"
	TelemetryMetricSummary          = "summary"
	TelemetryMetricProject          = "project"
	TelemetryMetricProjectCorrect   = "project_correct"
	TelemetryMetricProjectCompleted = "project_completed"
	TelemetryMetricModuleQuery      = "module_query"
	TelemetryMetricModuleZero       = "module_zero"
	TelemetryMetricModuleClick      = "module_click"
	TelemetryMetricModuleFallback   = "module_fallback"
	TelemetryMetricResultBucket     = "result_bucket"
	TelemetryMetricSource           = "source"
	TelemetryMetricStage            = "stage"
	TelemetryMetricDownloadReason   = "download_reason"
	TelemetryMetricPage             = "page"
	TelemetryMetricErrorType        = "error_type"
	TelemetryMetricRoute            = "route"
	TelemetryMetricBizCode          = "biz_code"
	TelemetryMetricTool             = "tool"
	TelemetryMetricToolError        = "tool_error"
)

// Gin context keys for zero-PII request observability
const (
	LogFieldResultCount   = "log_result_count"
	LogFieldCacheHit      = "log_cache_hit"
	LogFieldStripIdentity = "log_strip_identity"
	LogFieldStripQuery    = "log_strip_query"
	TelemetryIngestPath   = "/api/v0/telemetry/events"
	TelemetryConfigPath   = "/api/v0/config/telemetry"
)
