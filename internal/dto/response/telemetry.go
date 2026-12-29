package response

// IngestTelemetryResponse 批量遥测上报响应
type IngestTelemetryResponse struct {
	Accepted int `json:"accepted"`
	Dropped  int `json:"dropped"`
}

// TelemetryDailyPoint 每日事件量趋势点
type TelemetryDailyPoint struct {
	Date  string `json:"date"`
	Count int64  `json:"count"`
}

// TelemetryNamedCount 通用名称计数项
type TelemetryNamedCount struct {
	Key   string `json:"key"`
	Count int64  `json:"count"`
}

// TelemetryHomeCardPrefs 首页卡片管理偏好
type TelemetryHomeCardPrefs struct {
	SaveCount   int64                 `json:"save_count"`
	ResetCount  int64                 `json:"reset_count"`
	TopCards    []TelemetryNamedCount `json:"top_cards"`
	HiddenCards []TelemetryNamedCount `json:"hidden_cards"`
}

// TelemetryDailyWordFunnel 每日一词真实互动漏斗
type TelemetryDailyWordFunnel struct {
	Impression       int64   `json:"impression"`
	OpenDetail       int64   `json:"open_detail"`
	NextWord         int64   `json:"next_word"`
	ReviewPromptOpen int64   `json:"review_prompt_open"`
	OpenRate         float64 `json:"open_rate"`
}

// TelemetryPomodoroFunnel 番茄钟启动与完成漏斗
type TelemetryPomodoroFunnel struct {
	FocusStart     int64   `json:"focus_start"`
	FocusComplete  int64   `json:"focus_complete"`
	FocusReset     int64   `json:"focus_reset"`
	BreakStart     int64   `json:"break_start"`
	CompletionRate float64 `json:"completion_rate"`
}

// TelemetryReviewSettingStat 刷题偏好开关统计
type TelemetryReviewSettingStat struct {
	Key     string  `json:"key"`
	OnCount int64   `json:"on_count"`
	Total   int64   `json:"total"`
	OnRate  float64 `json:"on_rate"`
}

// TelemetryReviewProjectStat 刷题项目质量排行
type TelemetryReviewProjectStat struct {
	ProjectID      uint    `json:"project_id"`
	ProjectName    string  `json:"project_name"`
	Sessions       int64   `json:"sessions"`
	Completed      int64   `json:"completed"`
	Answered       int64   `json:"answered"`
	Correct        int64   `json:"correct"`
	AccuracyRate   float64 `json:"accuracy_rate"`
	CompletionRate float64 `json:"completion_rate"`
}

// TelemetryReviewQuality 期末刷题质量汇总
type TelemetryReviewQuality struct {
	Sessions         int64                        `json:"sessions"`
	PracticeSessions int64                        `json:"practice_sessions"`
	StudySessions    int64                        `json:"study_sessions"`
	Completed        int64                        `json:"completed"`
	CompletionRate   float64                      `json:"completion_rate"`
	TotalAnswered    int64                        `json:"total_answered"`
	TotalCorrect     int64                        `json:"total_correct"`
	AccuracyRate     float64                      `json:"accuracy_rate"`
	AvgDurationSec   int64                        `json:"avg_duration_sec"`
	ScopeBreakdown   []TelemetryNamedCount        `json:"scope_breakdown"`
	Settings         []TelemetryReviewSettingStat `json:"settings"`
	TopProjects      []TelemetryReviewProjectStat `json:"top_projects"`
}

// TelemetrySearchModuleQuality 单个搜索模块质量指标
type TelemetrySearchModuleQuality struct {
	Module         string  `json:"module"`
	Queries        int64   `json:"queries"`
	ZeroResults    int64   `json:"zero_results"`
	Clicks         int64   `json:"clicks"`
	Fallbacks      int64   `json:"fallbacks"`
	ZeroResultRate float64 `json:"zero_result_rate"`
	ClickRate      float64 `json:"click_rate"`
}

// TelemetryImageErrors 图片加载失败分布（切流监控）
type TelemetryImageErrors struct {
	Total    int64                 `json:"total"`
	BySource []TelemetryNamedCount `json:"by_source"`
	ByStage  []TelemetryNamedCount `json:"by_stage"`
	ByPage   []TelemetryNamedCount `json:"by_page"`
}

// TelemetryClientErrorModals 用户实际看到的请求错误弹窗分布
type TelemetryClientErrorModals struct {
	BindLimitCount int64                 `json:"bind_limit_count"`
	Total          int64                 `json:"total"`
	ByErrorType    []TelemetryNamedCount `json:"by_error_type"`
	TopRoutes      []TelemetryNamedCount `json:"top_routes"`
	TopBizCodes    []TelemetryNamedCount `json:"top_biz_codes"`
}

// TelemetryMCPToolStat MCP 工具调用遥测
type TelemetryMCPToolStat struct {
	Tool         string  `json:"tool"`
	Calls        int64   `json:"calls"`
	Errors       int64   `json:"errors"`
	ErrorRate    float64 `json:"error_rate"`
	AvgLatencyMs int64   `json:"avg_latency_ms"`
}

// TelemetryStatsResponse 管理后台遥测聚合面板响应
type TelemetryStatsResponse struct {
	Days              int                            `json:"days"`
	TotalEvents       int64                          `json:"total_events"`
	DailyTrend        []TelemetryDailyPoint          `json:"daily_trend"`
	ThemeDistribution []TelemetryNamedCount          `json:"theme_distribution"`
	HomeCardPrefs     TelemetryHomeCardPrefs         `json:"home_card_prefs"`
	DailyWordFunnel   TelemetryDailyWordFunnel       `json:"daily_word_funnel"`
	PomodoroFunnel    TelemetryPomodoroFunnel        `json:"pomodoro_funnel"`
	DiscoverLinks     []TelemetryNamedCount          `json:"discover_links"`
	GPAToolActions    []TelemetryNamedCount          `json:"gpa_tool_actions"`
	ScheduleActions   []TelemetryNamedCount          `json:"schedule_actions"`
	ReviewQuality     TelemetryReviewQuality         `json:"review_quality"`
	SearchQuality     []TelemetrySearchModuleQuality `json:"search_quality"`
	ImageErrors       TelemetryImageErrors           `json:"image_errors"`
	ClientErrorModals TelemetryClientErrorModals     `json:"client_error_modals"`
	MCPTools          []TelemetryMCPToolStat         `json:"mcp_tools"`
}
