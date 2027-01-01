package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"

	"github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	allowedThemes = map[string]struct{}{
		"light": {},
		"dark":  {},
	}
	allowedHomeCards = map[string]struct{}{
		"TodayCourse":      {},
		"NotificationCard": {},
		"MealCard":         {},
		"StudyTaskCard":    {},
		"PomodoroCard":     {},
		"CountdownCard":    {},
	}
	allowedHomeLayoutActions = map[string]struct{}{
		"save":     {},
		"reset":    {},
		"snapshot": {},
	}
	allowedDailyWordActions = map[string]struct{}{
		"impression":         {},
		"open_detail":        {},
		"next_word":          {},
		"review_prompt_open": {},
	}
	allowedPomodoroActions = map[string]struct{}{
		"start":       {},
		"complete":    {},
		"reset_early": {},
	}
	allowedPomodoroModes = map[string]struct{}{
		"focus":      {},
		"shortBreak": {},
		"longBreak":  {},
	}
	allowedDiscoverLinks = map[string]struct{}{
		"discover.graduationPaper": {},
		"discover.baoyan":          {},
		"discover.aboutUs":         {},
		"discover.jwxt":            {},
	}
	allowedGPAActions = map[string]struct{}{
		"reverse_calc":  {},
		"graduate_calc": {},
		"add_course":    {},
		"backup_open":   {},
		"rules_open":    {},
	}
	allowedScheduleActions = map[string]struct{}{
		"cache_hit":               {}, // 兼容旧版客户端
		"memory_hit":              {},
		"disk_hit":                {},
		"version_hit":             {},
		"offline_fallback":        {},
		"network_sync":            {},
		"week_switch":             {},
		"semester_switch":         {},
		"weekend_toggle":          {},
		"not_current_week_toggle": {},
	}
	allowedReviewModes = map[string]struct{}{
		"practice": {},
		"study":    {},
	}
	allowedReviewScopes = map[string]struct{}{
		"all":          {},
		"group":        {},
		"mock":         {},
		"wrongbook":    {},
		"sessionWrong": {},
	}
	allowedReviewSettingKeys = []string{
		"instantJudge",
		"autoNextOnCorrect",
		"tapCorrectToNext",
		"autoRemoveWrong",
		"studyMaskMode",
		"subSingleMode",
	}
	allowedSearchModules = []string{
		"material",
		"failrate",
		"teacher",
		"audit",
		"class",
	}
	allowedSearchModuleSet = map[string]struct{}{
		"material": {},
		"failrate": {},
		"teacher":  {},
		"audit":    {},
		"class":    {},
	}
	allowedSearchActions = map[string]struct{}{
		"query": {},
		"click": {},
	}
	allowedResultBuckets = map[string]struct{}{
		"0":    {},
		"1-5":  {},
		"6-20": {},
		"20+":  {},
	}
	allowedImageSources = map[string]struct{}{
		"upyun":        {},
		"local_signed": {},
		"unknown":      {},
	}
	allowedImageStages = map[string]struct{}{
		"sign":     {},
		"download": {},
		"render":   {},
	}
	allowedDownloadReasons = map[string]struct{}{
		"domain": {}, "timeout": {}, "cancelled": {}, "missing_file": {}, "http_status": {}, "other": {},
	}
	allowedImagePages = map[string]struct{}{
		"calendar":      {},
		"map":           {},
		"achieveprint":  {},
		"graduation":    {},
		"notifications": {},
		"final-review":  {},
		"organization":  {},
		"other":         {},
	}
	allowedRequestErrorTypes = map[string]struct{}{
		"network":  {},
		"timeout":  {},
		"http_4xx": {},
		"http_5xx": {},
		"biz":      {},
	}

	reMCPTokenRoute  = regexp.MustCompile(`^/api/v0/mcp/tokens/[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
	reHex32Segment   = regexp.MustCompile(`/[a-fA-F0-9]{32,64}(\.[a-zA-Z0-9]{2,5})?(/|$)`)
	reNumericSegment = regexp.MustCompile(`/\d+(/|$)`)
	reSafeRouteChars = regexp.MustCompile(`^/[a-zA-Z0-9_:/.-]+$`)
)

type TelemetryService struct {
	db         *gorm.DB
	cache      cache.Cache
	nowFn      func() time.Time
	projectIDs readSnapshot[uint]
	mcpSlots   chan struct{}
}

type telemetryDeltaKey struct {
	DaysAgo   int
	Event     string
	MetricKey string
	Dimension string
}

type telemetryDelta struct {
	Count    int64
	ValueSum int64
}

func NewTelemetryService(db *gorm.DB, ca cache.Cache) *TelemetryService {
	return &TelemetryService{
		db:       db,
		cache:    ca,
		nowFn:    time.Now,
		mcpSlots: make(chan struct{}, constant.TelemetryMCPMaxConcurrent),
	}
}

func (s *TelemetryService) nowChina() time.Time {
	now := time.Now()
	if s.nowFn != nil {
		now = s.nowFn()
	}
	return now.In(utils.GetChinaLocation())
}

// 在同一脚本中设置窗口，顺便修复旧版本可能遗留的无 TTL 计数器。
var telemetryRateWindow = redis.NewScript(`
local count = redis.call('INCR', KEYS[1])
if count == 1 or redis.call('PTTL', KEYS[1]) < 0 then
    redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return count
`)

// CheckRateLimit 只在 Redis 保留短效哈希键。限流不可用时丢弃本批遥测，避免压力转移到 MySQL。
func (s *TelemetryService) CheckRateLimit(ctx context.Context, clientIP string) bool {
	if s.cache == nil || clientIP == "" {
		return false
	}
	day := s.nowChina().Format(time.DateOnly)
	sum := sha256.Sum256([]byte(day + ":" + clientIP))
	key := fmt.Sprintf(constant.TelemetryCacheKeyRateLimit, hex.EncodeToString(sum[:8]))
	count, err := s.cache.RunScript(ctx, telemetryRateWindow, []string{key}, constant.TelemetryRateLimitWindow.Milliseconds()).Int64()
	return err == nil && count > 0 && count <= constant.TelemetryRateLimitPerMin
}

// 每批最多读取一次有序快照。题库不可用时仍统计整体答题量和时长。
func (s *TelemetryService) reviewProjectIDs(ctx context.Context, events []request.TelemetryEventInput) []uint {
	if s.db == nil {
		return nil
	}
	for _, evt := range events {
		if evt.Event != constant.TelemetryEventReviewSessionSummary || getIDProp(evt.Props, "project_id") == 0 {
			continue
		}
		ids, err := s.projectIDs.get(ctx, constant.TelemetryProjectIDsTTL, func(ctx context.Context) ([]uint, error) {
			var ids []uint
			err := s.db.WithContext(ctx).Model(&models.QuestionProject{}).
				Where("is_active = ?", true).Order("id").Pluck("id", &ids).Error
			return ids, err
		})
		if err != nil {
			return nil
		}
		return ids
	}
	return nil
}

// IngestEvents 校验、脱敏并聚合客户端批量上报的匿名遥测事件。
func (s *TelemetryService) IngestEvents(ctx context.Context, req *request.IngestTelemetryRequest) (*response.IngestTelemetryResponse, error) {
	if req == nil || len(req.Events) == 0 {
		return &response.IngestTelemetryResponse{}, nil
	}

	deltas := make(map[telemetryDeltaKey]*telemetryDelta, len(req.Events)*2)
	accepted := 0
	dropped := 0

	projectIDs := s.reviewProjectIDs(ctx, req.Events)
	for _, evt := range req.Events {
		logFields, ok := expandClientEvent(evt, deltas, projectIDs)
		if !ok {
			dropped++
			continue
		}
		accepted++
		// 逐条事件仅用于本地调试，使用独立上下文。
		logger.DebugCtx(context.Background(), logFields)
	}

	if accepted > 0 && s.db != nil {
		// 已接收的事件可能来自小程序切后台时的最后一次上报，给落库独立的时间上限。
		writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), constant.TelemetryWriteTimeout)
		defer cancel()
		if err := s.flushDeltas(writeCtx, s.nowChina(), deltas); err != nil {
			logger.WarnCtx(context.Background(), map[string]any{
				"action":  "telemetry_rollup_failed",
				"message": "failed to persist telemetry daily metrics",
				"error":   err.Error(),
			})
		}
	}

	return &response.IngestTelemetryResponse{
		Accepted: accepted,
		Dropped:  dropped,
	}, nil
}

// RecordMCPToolCall 异步记录 MCP 工具级无隐私遥测（仅工具名、耗时与成败，不含调用参数）。
func (s *TelemetryService) RecordMCPToolCall(toolName string, latencyMs int64, success bool) {
	if s == nil || s.db == nil {
		return
	}
	toolName = strings.TrimSpace(toolName)
	if toolName == "" || len(toolName) > 64 {
		return
	}
	// 在分配批次和启动 goroutine 之前获取名额，繁忙时直接跳过。
	select {
	case s.mcpSlots <- struct{}{}:
	default:
		return
	}
	if latencyMs < 0 {
		latencyMs = 0
	}

	deltas := map[telemetryDeltaKey]*telemetryDelta{
		{
			Event:     constant.TelemetryEventMCPToolCall,
			MetricKey: constant.TelemetryMetricTool,
			Dimension: toolName,
		}: {Count: 1, ValueSum: latencyMs},
	}
	if !success {
		deltas[telemetryDeltaKey{
			Event:     constant.TelemetryEventMCPToolCall,
			MetricKey: constant.TelemetryMetricToolError,
			Dimension: toolName,
		}] = &telemetryDelta{Count: 1}
	}

	now := s.nowChina()
	go func() {
		defer func() { <-s.mcpSlots }()
		ctx, cancel := context.WithTimeout(context.Background(), constant.TelemetryWriteTimeout)
		defer cancel()
		if err := s.flushDeltas(ctx, now, deltas); err != nil {
			logger.WarnCtx(context.Background(), map[string]any{
				"action":  "telemetry_mcp_rollup_failed",
				"message": "failed to persist mcp telemetry metric",
				"error":   err.Error(),
			})
		}
	}()
}

func addDelta(deltas map[telemetryDeltaKey]*telemetryDelta, event, metricKey, dimension string, count, valueSum int64) {
	key := telemetryDeltaKey{
		Event:     event,
		MetricKey: metricKey,
		Dimension: dimension,
	}
	mergeDelta(deltas, key, count, valueSum)
}

func mergeDelta(deltas map[telemetryDeltaKey]*telemetryDelta, key telemetryDeltaKey, count, valueSum int64) {
	if existing, ok := deltas[key]; ok {
		existing.Count += count
		existing.ValueSum += valueSum
		return
	}
	deltas[key] = &telemetryDelta{
		Count:    count,
		ValueSum: valueSum,
	}
}

func expandClientEvent(evt request.TelemetryEventInput, deltas map[telemetryDeltaKey]*telemetryDelta, projectIDs []uint) (map[string]any, bool) {
	props := evt.Props
	if props == nil {
		props = map[string]any{}
	}

	switch evt.Event {
	case constant.TelemetryEventThemeState:
		theme := getEnumProp(props, "theme", allowedThemes)
		if theme == "" {
			return nil, false
		}
		addDelta(deltas, evt.Event, constant.TelemetryMetricEvents, "", 1, 0)
		addDelta(deltas, evt.Event, constant.TelemetryMetricTheme, theme, 1, 0)
		return map[string]any{
			"action": "client_telemetry",
			"event":  evt.Event,
			"theme":  theme,
		}, true

	case constant.TelemetryEventHomeCardsLayout:
		action := getEnumProp(props, "action", allowedHomeLayoutActions)
		if action == "" {
			return nil, false
		}
		topCard := getEnumProp(props, "top_card", allowedHomeCards)
		hidden := getEnumSliceProp(props, "hidden_cards", allowedHomeCards, 6)
		addDelta(deltas, evt.Event, constant.TelemetryMetricEvents, "", 1, 0)
		addDelta(deltas, evt.Event, constant.TelemetryMetricAction, action, 1, 0)
		if topCard != "" {
			addDelta(deltas, evt.Event, constant.TelemetryMetricTopCard, topCard, 1, 0)
		}
		for _, card := range hidden {
			addDelta(deltas, evt.Event, constant.TelemetryMetricHiddenCard, card, 1, 0)
		}
		return map[string]any{
			"action":       "client_telemetry",
			"event":        evt.Event,
			"sub_action":   action,
			"top_card":     topCard,
			"hidden_cards": strings.Join(hidden, ","),
		}, true

	case constant.TelemetryEventDailyWordAction:
		action := getEnumProp(props, "action", allowedDailyWordActions)
		if action == "" {
			return nil, false
		}
		addDelta(deltas, evt.Event, constant.TelemetryMetricEvents, "", 1, 0)
		addDelta(deltas, evt.Event, constant.TelemetryMetricAction, action, 1, 0)
		return map[string]any{
			"action":     "client_telemetry",
			"event":      evt.Event,
			"sub_action": action,
		}, true

	case constant.TelemetryEventPomodoroEvent:
		action := getEnumProp(props, "action", allowedPomodoroActions)
		mode := getEnumProp(props, "mode", allowedPomodoroModes)
		if action == "" || mode == "" {
			return nil, false
		}
		addDelta(deltas, evt.Event, constant.TelemetryMetricEvents, "", 1, 0)
		addDelta(deltas, evt.Event, constant.TelemetryMetricModeAction, mode+":"+action, 1, 0)
		return map[string]any{
			"action":     "client_telemetry",
			"event":      evt.Event,
			"mode":       mode,
			"sub_action": action,
		}, true

	case constant.TelemetryEventDiscoverLinkClick:
		linkKey := getEnumProp(props, "link_key", allowedDiscoverLinks)
		if linkKey == "" {
			return nil, false
		}
		addDelta(deltas, evt.Event, constant.TelemetryMetricEvents, "", 1, 0)
		addDelta(deltas, evt.Event, constant.TelemetryMetricLink, linkKey, 1, 0)
		return map[string]any{
			"action":   "client_telemetry",
			"event":    evt.Event,
			"link_key": linkKey,
		}, true

	case constant.TelemetryEventGPAToolAction:
		action := getEnumProp(props, "action", allowedGPAActions)
		if action == "" {
			return nil, false
		}
		addDelta(deltas, evt.Event, constant.TelemetryMetricEvents, "", 1, 0)
		addDelta(deltas, evt.Event, constant.TelemetryMetricAction, action, 1, 0)
		return map[string]any{
			"action":     "client_telemetry",
			"event":      evt.Event,
			"sub_action": action,
		}, true

	case constant.TelemetryEventScheduleAction:
		action := getEnumProp(props, "action", allowedScheduleActions)
		if action == "" {
			return nil, false
		}
		addDelta(deltas, evt.Event, constant.TelemetryMetricEvents, "", 1, 0)
		addDelta(deltas, evt.Event, constant.TelemetryMetricAction, action, 1, 0)
		logFields := map[string]any{
			"action":     "client_telemetry",
			"event":      evt.Event,
			"sub_action": action,
		}
		if val, ok := props["value"].(string); ok && (val == "on" || val == "off") {
			logFields["value"] = val
		}
		return logFields, true

	case constant.TelemetryEventReviewSessionSummary:
		mode := getEnumProp(props, "mode", allowedReviewModes)
		scope := getEnumProp(props, "scope", allowedReviewScopes)
		if mode == "" || scope == "" {
			return nil, false
		}
		projectID := getIDProp(props, "project_id")
		answered := clampInt64(getInt64Prop(props, "answered"), 0, 2000)
		correct := clampInt64(getInt64Prop(props, "correct"), 0, answered)
		if mode != "practice" {
			correct = 0
		}
		durationSec := clampInt64(getInt64Prop(props, "duration_sec"), 0, 14400)
		completed := getBoolProp(props, "completed")

		addDelta(deltas, evt.Event, constant.TelemetryMetricEvents, "", 1, 0)
		// 续答只增加本段答题量和时长。旧客户端省略 continued，按新会话处理。
		var sessions int64 = 1
		daysAgo := 0
		if getBoolProp(props, "continued") {
			sessions = 0
			daysAgo = int(clampInt64(getInt64Prop(props, "days_ago"), 0, constant.TelemetryMaxStatsDays-1))
		}
		// 事件量按接收日计算，续答的质量指标归入首段所在日，避免跨日完卷率失真。
		addReview := func(metric, dimension string, count, sum int64) {
			key := telemetryDeltaKey{DaysAgo: daysAgo, Event: evt.Event, MetricKey: metric, Dimension: dimension}
			mergeDelta(deltas, key, count, sum)
		}
		addReview(constant.TelemetryMetricMode, mode, sessions, durationSec)
		if sessions > 0 {
			addReview(constant.TelemetryMetricScope, scope, 1, 0)
		}
		if completed {
			addReview(constant.TelemetryMetricSummary, "completed", 1, 0)
		}
		if mode == "practice" && answered > 0 {
			addReview(constant.TelemetryMetricSummary, "practice_answers", answered, correct)
		}
		if _, valid := slices.BinarySearch(projectIDs, projectID); valid && projectID > 0 {
			pidDim := strconv.FormatUint(uint64(projectID), 10)
			addReview(constant.TelemetryMetricProject, pidDim, sessions, durationSec)
			if completed {
				addReview(constant.TelemetryMetricProjectCompleted, pidDim, 1, 0)
			}
			if mode == "practice" && answered > 0 {
				addReview(constant.TelemetryMetricProjectCorrect, pidDim, answered, correct)
			}
		}

		if settings, ok := props["settings"].(map[string]any); ok && sessions > 0 {
			for _, key := range allowedReviewSettingKeys {
				enabled, valid := settings[key].(bool)
				if !valid {
					continue
				}
				addReview(constant.TelemetryMetricSettingTotal, key, 1, 0)
				if enabled {
					addReview(constant.TelemetryMetricSettingOn, key, 1, 0)
				}
			}
		}

		// 刷题明细仅参与日聚合，调试日志只记录事件种类。
		return map[string]any{"action": "client_telemetry", "event": evt.Event}, true

	case constant.TelemetryEventSearchQuality:
		module := getEnumProp(props, "module", allowedSearchModuleSet)
		action := getEnumProp(props, "action", allowedSearchActions)
		if module == "" || action == "" {
			return nil, false
		}
		logFields := map[string]any{
			"action":     "client_telemetry",
			"event":      evt.Event,
			"module":     module,
			"sub_action": action,
		}
		if action == "query" {
			bucket := getEnumProp(props, "result_bucket", allowedResultBuckets)
			if bucket == "" {
				return nil, false
			}
			fallbackUsed := getBoolProp(props, "fallback_used")
			addDelta(deltas, evt.Event, constant.TelemetryMetricModuleQuery, module, 1, 0)
			addDelta(deltas, evt.Event, constant.TelemetryMetricResultBucket, module+":"+bucket, 1, 0)
			if bucket == "0" {
				addDelta(deltas, evt.Event, constant.TelemetryMetricModuleZero, module, 1, 0)
			}
			if fallbackUsed {
				addDelta(deltas, evt.Event, constant.TelemetryMetricModuleFallback, module, 1, 0)
			}
			logFields["result_bucket"] = bucket
			logFields["fallback_used"] = fallbackUsed
		} else {
			addDelta(deltas, evt.Event, constant.TelemetryMetricModuleClick, module, 1, 0)
		}
		addDelta(deltas, evt.Event, constant.TelemetryMetricEvents, "", 1, 0)
		return logFields, true

	case constant.TelemetryEventImageLoadError:
		source := getEnumProp(props, "source", allowedImageSources)
		stage := getEnumProp(props, "stage", allowedImageStages)
		if source == "" || stage == "" {
			return nil, false
		}
		page := getEnumProp(props, "page", allowedImagePages)
		if page == "" {
			page = "other"
		}
		addDelta(deltas, evt.Event, constant.TelemetryMetricEvents, "", 1, 0)
		addDelta(deltas, evt.Event, constant.TelemetryMetricSource, source, 1, 0)
		addDelta(deltas, evt.Event, constant.TelemetryMetricStage, stage, 1, 0)
		addDelta(deltas, evt.Event, constant.TelemetryMetricPage, page, 1, 0)
		fields := map[string]any{
			"action": "client_telemetry",
			"event":  evt.Event,
			"source": source,
			"stage":  stage,
			"page":   page,
		}
		if stage == "download" {
			if reason := getEnumProp(props, "reason", allowedDownloadReasons); reason != "" {
				fields["reason"] = reason
				addDelta(deltas, evt.Event, constant.TelemetryMetricDownloadReason, reason, 1, 0)
			}
		}
		return fields, true

	case constant.TelemetryEventRequestErrorModal:
		errType := getEnumProp(props, "error_type", allowedRequestErrorTypes)
		if errType == "" {
			return nil, false
		}
		routeTemplate := SanitizeTelemetryRoute(getStringProp(props, "route_template"))
		bizCode := constant.ResCode(getIDProp(props, "biz_code"))

		addDelta(deltas, evt.Event, constant.TelemetryMetricEvents, "", 1, 0)
		addDelta(deltas, evt.Event, constant.TelemetryMetricErrorType, errType, 1, 0)
		if routeTemplate != "" {
			addDelta(deltas, evt.Event, constant.TelemetryMetricRoute, routeTemplate, 1, 0)
		}
		fields := map[string]any{
			"action":         "client_telemetry",
			"event":          evt.Event,
			"error_type":     errType,
			"route_template": routeTemplate,
		}
		if _, known := constant.LookupErrorMeta(bizCode); known && bizCode > 0 {
			addDelta(deltas, evt.Event, constant.TelemetryMetricBizCode, strconv.Itoa(int(bizCode)), 1, 0)
			fields["biz_code"] = bizCode
		}
		return fields, true

	default:
		return nil, false
	}
}

// SanitizeTelemetryRoute 将客户端上报的接口路径归一化为不含动态 ID/MD5/查询参数的路由模板。
func SanitizeTelemetryRoute(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "other" {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "" && u.Scheme != "https" && u.Scheme != "http") || (u.Scheme != "" && u.Host == "") {
		return ""
	}
	path := u.Path
	if !strings.HasPrefix(path, "/api/") && !strings.HasPrefix(path, "/images/") {
		return ""
	}
	if key, ok := strings.CutPrefix(path, "/api/v0/config/"); ok && key != "" && !strings.Contains(key, "/") {
		return "/api/v0/config/:key"
	}
	if reMCPTokenRoute.MatchString(path) {
		return "/api/v0/mcp/tokens/:id"
	}
	if !reSafeRouteChars.MatchString(path) {
		return ""
	}
	path = reHex32Segment.ReplaceAllString(path, "/:hash$1$2")
	path = reNumericSegment.ReplaceAllString(path, "/:id$1")
	if _, ok := constant.TelemetryRouteTemplates[path]; ok {
		return path
	}
	return "other"
}

func (s *TelemetryService) flushDeltas(ctx context.Context, now time.Time, deltas map[telemetryDeltaKey]*telemetryDelta) error {
	if len(deltas) == 0 || s.db == nil {
		return nil
	}
	// 计数累加不可重复提交。仅重试 MySQL 明确回滚了整个事务的死锁。
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := upsertTelemetryDeltas(s.db.WithContext(ctx), now, deltas).Error
		dbErr, ok := errors.AsType[*mysql.MySQLError](err)
		if !ok || dbErr.Number != 1213 || attempt >= constant.TelemetryDeadlockRetries {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(constant.TelemetryRetryDelay << attempt):
		}
	}
}

func upsertTelemetryDeltas(tx *gorm.DB, now time.Time, deltas map[telemetryDeltaKey]*telemetryDelta) *gorm.DB {
	// DATE 使用北京日历日期字符串，避免 MySQL 驱动把北京时间零点转到连接时区的前一天。
	statDate := now.In(utils.GetChinaLocation())

	keys := make([]telemetryDeltaKey, 0, len(deltas))
	for k := range deltas {
		keys = append(keys, k)
	}
	// 确定性排序，避免并发 ON DUPLICATE KEY UPDATE 加锁顺序不一致引发死锁。
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].DaysAgo != keys[j].DaysAgo {
			return keys[i].DaysAgo > keys[j].DaysAgo
		}
		if keys[i].Event != keys[j].Event {
			return keys[i].Event < keys[j].Event
		}
		if keys[i].MetricKey != keys[j].MetricKey {
			return keys[i].MetricKey < keys[j].MetricKey
		}
		return keys[i].Dimension < keys[j].Dimension
	})

	rows := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		d := deltas[k]
		if d.Count == 0 && d.ValueSum == 0 {
			continue
		}
		rows = append(rows, map[string]any{
			"stat_date":  statDate.AddDate(0, 0, -k.DaysAgo).Format(time.DateOnly),
			"event":      k.Event,
			"metric_key": k.MetricKey,
			"dimension":  k.Dimension,
			"count":      d.Count,
			"value_sum":  d.ValueSum,
			"updated_at": now,
		})
	}
	if len(rows) == 0 {
		return tx
	}

	return tx.Model(&models.TelemetryDailyMetric{}).Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "stat_date"},
			{Name: "event"},
			{Name: "metric_key"},
			{Name: "dimension"},
		},
		DoUpdates: clause.Assignments(map[string]any{
			"count":      gorm.Expr("count + VALUES(count)"),
			"value_sum":  gorm.Expr("value_sum + VALUES(value_sum)"),
			"updated_at": gorm.Expr("VALUES(updated_at)"),
		}),
	}).Create(&rows)
}

// GetTelemetryStats 查询近 N 天（北京时间）的零隐私遥测聚合指标，用于管理后台仪表盘。
func (s *TelemetryService) GetTelemetryStats(ctx context.Context, days int) (*response.TelemetryStatsResponse, error) {
	if s.db == nil {
		return nil, apperr.New(constant.StatServiceUnavailable)
	}
	if days <= 0 {
		days = constant.TelemetryDefaultStatsDays
	}
	if days > constant.TelemetryMaxStatsDays {
		days = constant.TelemetryMaxStatsDays
	}

	now := s.nowChina()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	startDate := today.AddDate(0, 0, -(days - 1))

	var rows []models.TelemetryDailyMetric
	if err := s.db.WithContext(ctx).
		Where("stat_date >= ? AND stat_date <= ?", startDate.Format(time.DateOnly), today.Format(time.DateOnly)).
		Find(&rows).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询遥测统计失败: %w", err))
	}

	return s.buildTelemetryStatsResponse(ctx, days, today, rows), nil
}

func (s *TelemetryService) buildTelemetryStatsResponse(
	ctx context.Context,
	days int,
	today time.Time,
	rows []models.TelemetryDailyMetric,
) *response.TelemetryStatsResponse {
	dailyCounts := make(map[string]int64, days)
	themeMap := map[string]int64{}
	homeTopMap := map[string]int64{}
	homeHiddenMap := map[string]int64{}
	var homeSaveCount, homeResetCount int64

	dailyWordMap := map[string]int64{}
	pomodoroMap := map[string]int64{}
	discoverLinksMap := map[string]int64{}
	gpaMap := map[string]int64{}
	scheduleMap := map[string]int64{}

	var reviewPracticeSessions, reviewStudySessions, reviewCompleted int64
	var reviewTotalDuration, reviewTotalAnswered, reviewTotalCorrect int64
	reviewScopeMap := map[string]int64{}
	reviewSettingOn := map[string]int64{}
	reviewSettingTotal := map[string]int64{}
	type projectAgg struct {
		sessions  int64
		completed int64
		answered  int64
		correct   int64
	}
	projectMap := map[uint]*projectAgg{}

	type searchAgg struct {
		queries   int64
		zeros     int64
		clicks    int64
		fallbacks int64
	}
	searchMap := map[string]*searchAgg{}
	for _, mod := range allowedSearchModules {
		searchMap[mod] = &searchAgg{}
	}

	var imageErrTotal int64
	imageSourceMap := map[string]int64{}
	imageStageMap := map[string]int64{}
	imagePageMap := map[string]int64{}

	var modalErrTotal int64
	modalTypeMap := map[string]int64{}
	modalRouteMap := map[string]int64{}
	modalBizMap := map[string]int64{}

	type mcpAgg struct {
		calls     int64
		errors    int64
		latencyMs int64
	}
	mcpMap := map[string]*mcpAgg{}

	var totalEvents int64

	for _, row := range rows {
		dateStr := row.StatDate.Format(time.DateOnly)
		if row.MetricKey == constant.TelemetryMetricEvents {
			dailyCounts[dateStr] += row.Count
			totalEvents += row.Count
			continue
		}

		switch row.Event {
		case constant.TelemetryEventThemeState:
			if row.MetricKey == constant.TelemetryMetricTheme {
				themeMap[row.Dimension] += row.Count
			}

		case constant.TelemetryEventHomeCardsLayout:
			switch row.MetricKey {
			case constant.TelemetryMetricAction:
				if row.Dimension == "save" {
					homeSaveCount += row.Count
				} else if row.Dimension == "reset" {
					homeResetCount += row.Count
				}
			case constant.TelemetryMetricTopCard:
				homeTopMap[row.Dimension] += row.Count
			case constant.TelemetryMetricHiddenCard:
				homeHiddenMap[row.Dimension] += row.Count
			}

		case constant.TelemetryEventDailyWordAction:
			if row.MetricKey == constant.TelemetryMetricAction {
				dailyWordMap[row.Dimension] += row.Count
			}

		case constant.TelemetryEventPomodoroEvent:
			if row.MetricKey == constant.TelemetryMetricModeAction {
				pomodoroMap[row.Dimension] += row.Count
			}

		case constant.TelemetryEventDiscoverLinkClick:
			if row.MetricKey == constant.TelemetryMetricLink {
				discoverLinksMap[row.Dimension] += row.Count
			}

		case constant.TelemetryEventGPAToolAction:
			if row.MetricKey == constant.TelemetryMetricAction {
				gpaMap[row.Dimension] += row.Count
			}

		case constant.TelemetryEventScheduleAction:
			if row.MetricKey == constant.TelemetryMetricAction {
				scheduleMap[row.Dimension] += row.Count
			}

		case constant.TelemetryEventReviewSessionSummary:
			switch row.MetricKey {
			case constant.TelemetryMetricMode:
				if row.Dimension == "practice" {
					reviewPracticeSessions += row.Count
				} else if row.Dimension == "study" {
					reviewStudySessions += row.Count
				}
				reviewTotalDuration += row.ValueSum
			case constant.TelemetryMetricScope:
				reviewScopeMap[row.Dimension] += row.Count
			case constant.TelemetryMetricSummary:
				if row.Dimension == "completed" {
					reviewCompleted += row.Count
				} else if row.Dimension == "practice_answers" {
					reviewTotalAnswered += row.Count
					reviewTotalCorrect += row.ValueSum
				}
			case constant.TelemetryMetricSettingOn:
				reviewSettingOn[row.Dimension] += row.Count
			case constant.TelemetryMetricSettingTotal:
				reviewSettingTotal[row.Dimension] += row.Count
			case constant.TelemetryMetricProject, constant.TelemetryMetricProjectCompleted, constant.TelemetryMetricProjectCorrect:
				pid, err := strconv.ParseUint(row.Dimension, 10, 64)
				if err != nil || pid == 0 {
					continue
				}
				agg, ok := projectMap[uint(pid)]
				if !ok {
					agg = &projectAgg{}
					projectMap[uint(pid)] = agg
				}
				switch row.MetricKey {
				case constant.TelemetryMetricProject:
					agg.sessions += row.Count
				case constant.TelemetryMetricProjectCompleted:
					agg.completed += row.Count
				case constant.TelemetryMetricProjectCorrect:
					agg.answered += row.Count
					agg.correct += row.ValueSum
				}
			}

		case constant.TelemetryEventSearchQuality:
			agg, ok := searchMap[row.Dimension]
			if !ok {
				continue
			}
			switch row.MetricKey {
			case constant.TelemetryMetricModuleQuery:
				agg.queries += row.Count
			case constant.TelemetryMetricModuleZero:
				agg.zeros += row.Count
			case constant.TelemetryMetricModuleClick:
				agg.clicks += row.Count
			case constant.TelemetryMetricModuleFallback:
				agg.fallbacks += row.Count
			}

		case constant.TelemetryEventImageLoadError:
			switch row.MetricKey {
			case constant.TelemetryMetricSource:
				imageErrTotal += row.Count
				imageSourceMap[row.Dimension] += row.Count
			case constant.TelemetryMetricStage:
				imageStageMap[row.Dimension] += row.Count
			case constant.TelemetryMetricPage:
				imagePageMap[row.Dimension] += row.Count
			}

		case constant.TelemetryEventRequestErrorModal:
			switch row.MetricKey {
			case constant.TelemetryMetricErrorType:
				modalErrTotal += row.Count
				modalTypeMap[row.Dimension] += row.Count
			case constant.TelemetryMetricRoute:
				// 旧版的维度可能包含未经模板化的动态路径。
				if route := SanitizeTelemetryRoute(row.Dimension); route != "" {
					modalRouteMap[route] += row.Count
				}
			case constant.TelemetryMetricBizCode:
				modalBizMap[row.Dimension] += row.Count
			}

		case constant.TelemetryEventMCPToolCall:
			agg, ok := mcpMap[row.Dimension]
			if !ok {
				agg = &mcpAgg{}
				mcpMap[row.Dimension] = agg
			}
			switch row.MetricKey {
			case constant.TelemetryMetricTool:
				agg.calls += row.Count
				agg.latencyMs += row.ValueSum
			case constant.TelemetryMetricToolError:
				agg.errors += row.Count
			}
		}
	}

	dailyTrend := make([]response.TelemetryDailyPoint, 0, days)
	for i := 0; i < days; i++ {
		d := today.AddDate(0, 0, -i).Format(time.DateOnly)
		dailyTrend = append(dailyTrend, response.TelemetryDailyPoint{
			Date:  d,
			Count: dailyCounts[d],
		})
	}

	reviewSessions := reviewPracticeSessions + reviewStudySessions
	var reviewAvgDuration int64
	if reviewSessions > 0 {
		reviewAvgDuration = reviewTotalDuration / reviewSessions
	}

	reviewSettings := make([]response.TelemetryReviewSettingStat, 0, len(allowedReviewSettingKeys))
	for _, key := range allowedReviewSettingKeys {
		total := reviewSettingTotal[key]
		onCount := reviewSettingOn[key]
		reviewSettings = append(reviewSettings, response.TelemetryReviewSettingStat{
			Key:     key,
			OnCount: onCount,
			Total:   total,
			OnRate:  calcRate(onCount, total),
		})
	}

	topProjects := make([]response.TelemetryReviewProjectStat, 0, len(projectMap))
	for pid, agg := range projectMap {
		topProjects = append(topProjects, response.TelemetryReviewProjectStat{
			ProjectID:      pid,
			Sessions:       agg.sessions,
			Completed:      agg.completed,
			Answered:       agg.answered,
			Correct:        agg.correct,
			AccuracyRate:   calcRate(agg.correct, agg.answered),
			CompletionRate: calcRate(agg.completed, agg.sessions),
		})
	}
	sort.Slice(topProjects, func(i, j int) bool {
		if topProjects[i].Sessions != topProjects[j].Sessions {
			return topProjects[i].Sessions > topProjects[j].Sessions
		}
		return topProjects[i].ProjectID < topProjects[j].ProjectID
	})
	if len(topProjects) > constant.TelemetryStatsTopProjectsLimit {
		topProjects = topProjects[:constant.TelemetryStatsTopProjectsLimit]
	}
	projectIDs := make([]uint, len(topProjects))
	for i, project := range topProjects {
		projectIDs[i] = project.ProjectID
	}
	projectNames := s.lookupProjectNames(ctx, projectIDs)
	for i, id := range projectIDs {
		name := projectNames[id]
		if name == "" {
			name = fmt.Sprintf("项目 #%d", id)
		}
		topProjects[i].ProjectName = name
	}

	searchQuality := make([]response.TelemetrySearchModuleQuality, 0, len(allowedSearchModules))
	for _, mod := range allowedSearchModules {
		agg := searchMap[mod]
		searchQuality = append(searchQuality, response.TelemetrySearchModuleQuality{
			Module:         mod,
			Queries:        agg.queries,
			ZeroResults:    agg.zeros,
			Clicks:         agg.clicks,
			Fallbacks:      agg.fallbacks,
			ZeroResultRate: calcRate(agg.zeros, agg.queries),
			ClickRate:      calcRate(agg.clicks, agg.queries),
		})
	}
	sort.Slice(searchQuality, func(i, j int) bool {
		if searchQuality[i].Queries != searchQuality[j].Queries {
			return searchQuality[i].Queries > searchQuality[j].Queries
		}
		return searchQuality[i].Module < searchQuality[j].Module
	})

	mcpTools := make([]response.TelemetryMCPToolStat, 0, len(mcpMap))
	for tool, agg := range mcpMap {
		var avgLatency int64
		if agg.calls > 0 {
			avgLatency = agg.latencyMs / agg.calls
		}
		mcpTools = append(mcpTools, response.TelemetryMCPToolStat{
			Tool:         tool,
			Calls:        agg.calls,
			Errors:       agg.errors,
			ErrorRate:    calcRate(agg.errors, agg.calls),
			AvgLatencyMs: avgLatency,
		})
	}
	sort.Slice(mcpTools, func(i, j int) bool {
		if mcpTools[i].Calls != mcpTools[j].Calls {
			return mcpTools[i].Calls > mcpTools[j].Calls
		}
		return mcpTools[i].Tool < mcpTools[j].Tool
	})

	focusStart := pomodoroMap["focus:start"]
	focusComplete := pomodoroMap["focus:complete"]
	focusReset := pomodoroMap["focus:reset_early"]
	breakStart := pomodoroMap["shortBreak:start"] + pomodoroMap["longBreak:start"]

	dwImpression := dailyWordMap["impression"]
	dwOpenDetail := dailyWordMap["open_detail"]
	dwNextWord := dailyWordMap["next_word"]
	dwReviewPromptOpen := dailyWordMap["review_prompt_open"]

	return &response.TelemetryStatsResponse{
		Days:              days,
		TotalEvents:       totalEvents,
		DailyTrend:        dailyTrend,
		ThemeDistribution: mapToNamedCounts(themeMap, 0),
		HomeCardPrefs: response.TelemetryHomeCardPrefs{
			SaveCount:   homeSaveCount,
			ResetCount:  homeResetCount,
			TopCards:    mapToNamedCounts(homeTopMap, 0),
			HiddenCards: mapToNamedCounts(homeHiddenMap, 0),
		},
		DailyWordFunnel: response.TelemetryDailyWordFunnel{
			Impression:       dwImpression,
			OpenDetail:       dwOpenDetail,
			NextWord:         dwNextWord,
			ReviewPromptOpen: dwReviewPromptOpen,
			OpenRate:         calcRate(dwOpenDetail+dwReviewPromptOpen, dwImpression),
		},
		PomodoroFunnel: response.TelemetryPomodoroFunnel{
			FocusStart:     focusStart,
			FocusComplete:  focusComplete,
			FocusReset:     focusReset,
			BreakStart:     breakStart,
			CompletionRate: calcRate(focusComplete, focusStart),
		},
		DiscoverLinks:   mapToNamedCounts(discoverLinksMap, 0),
		GPAToolActions:  mapToNamedCounts(gpaMap, 0),
		ScheduleActions: mapToNamedCounts(scheduleMap, 0),
		ReviewQuality: response.TelemetryReviewQuality{
			Sessions:         reviewSessions,
			PracticeSessions: reviewPracticeSessions,
			StudySessions:    reviewStudySessions,
			Completed:        reviewCompleted,
			CompletionRate:   calcRate(reviewCompleted, reviewSessions),
			TotalAnswered:    reviewTotalAnswered,
			TotalCorrect:     reviewTotalCorrect,
			AccuracyRate:     calcRate(reviewTotalCorrect, reviewTotalAnswered),
			AvgDurationSec:   reviewAvgDuration,
			ScopeBreakdown:   mapToNamedCounts(reviewScopeMap, 0),
			Settings:         reviewSettings,
			TopProjects:      topProjects,
		},
		SearchQuality: searchQuality,
		ImageErrors: response.TelemetryImageErrors{
			Total:    imageErrTotal,
			BySource: mapToNamedCounts(imageSourceMap, 0),
			ByStage:  mapToNamedCounts(imageStageMap, 0),
			ByPage:   mapToNamedCounts(imagePageMap, 0),
		},
		ClientErrorModals: response.TelemetryClientErrorModals{
			// 直接读取全量业务码聚合，避免低频上限提示被 Top N 截断。
			BindLimitCount: min(modalTypeMap["biz"], modalBizMap[strconv.Itoa(int(constant.CourseTableBindLimitReached))]),
			Total:          modalErrTotal,
			ByErrorType:    mapToNamedCounts(modalTypeMap, 0),
			TopRoutes:      mapToNamedCounts(modalRouteMap, constant.TelemetryStatsTopRoutesLimit),
			TopBizCodes:    mapToNamedCounts(modalBizMap, constant.TelemetryStatsTopRoutesLimit),
		},
		MCPTools: mcpTools,
	}
}

func (s *TelemetryService) lookupProjectNames(ctx context.Context, ids []uint) map[uint]string {
	result := make(map[uint]string, len(ids))
	if s.db == nil || len(ids) == 0 {
		return result
	}
	var projects []struct {
		ID   uint
		Name string
	}
	if err := s.db.WithContext(ctx).
		Table("question_projects").
		Select("id, name").
		Where("id IN ?", ids).
		Scan(&projects).Error; err != nil {
		return result
	}
	for _, p := range projects {
		result[p.ID] = p.Name
	}
	return result
}

func mapToNamedCounts(m map[string]int64, limit int) []response.TelemetryNamedCount {
	items := make([]response.TelemetryNamedCount, 0, len(m))
	for k, v := range m {
		if v <= 0 {
			continue
		}
		items = append(items, response.TelemetryNamedCount{Key: k, Count: v})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Count != items[j].Count {
			return items[i].Count > items[j].Count
		}
		return items[i].Key < items[j].Key
	})
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items
}

func calcRate(numerator, denominator int64) float64 {
	if denominator <= 0 || numerator <= 0 {
		return 0
	}
	rate := float64(numerator) / float64(denominator) * 100
	if rate > 100 {
		rate = 100
	}
	return math.Round(rate*10) / 10
}

func getStringProp(props map[string]any, key string) string {
	val, ok := props[key]
	if !ok || val == nil {
		return ""
	}
	s, ok := val.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func getEnumProp(props map[string]any, key string, allowed map[string]struct{}) string {
	val := getStringProp(props, key)
	if val == "" {
		return ""
	}
	if _, ok := allowed[val]; !ok {
		return ""
	}
	return val
}

func getEnumSliceProp(props map[string]any, key string, allowed map[string]struct{}, maxLen int) []string {
	raw, ok := props[key]
	if !ok || raw == nil {
		return nil
	}
	seen := make(map[string]struct{}, maxLen)
	var out []string
	switch list := raw.(type) {
	case []any:
		for _, item := range list {
			s, ok := item.(string)
			if !ok {
				continue
			}
			s = strings.TrimSpace(s)
			if _, valid := allowed[s]; !valid {
				continue
			}
			if _, dup := seen[s]; dup {
				continue
			}
			seen[s] = struct{}{}
			out = append(out, s)
			if len(out) >= maxLen {
				break
			}
		}
	case []string:
		for _, s := range list {
			s = strings.TrimSpace(s)
			if _, valid := allowed[s]; !valid {
				continue
			}
			if _, dup := seen[s]; dup {
				continue
			}
			seen[s] = struct{}{}
			out = append(out, s)
			if len(out) >= maxLen {
				break
			}
		}
	}
	return out
}

// 标识和错误码必须是正整数，避免截断或钳制后归到另一个有效维度。
func getIDProp(props map[string]any, key string) uint {
	if n, ok := props[key].(float64); ok && n != math.Trunc(n) {
		return 0
	}
	n := getInt64Prop(props, key)
	if n <= 0 || n > math.MaxUint32 {
		return 0
	}
	return uint(n)
}

func getInt64Prop(props map[string]any, key string) int64 {
	val, ok := props[key]
	if !ok || val == nil {
		return 0
	}
	switch v := val.(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0
		}
		return int64(v)
	case int:
		return int64(v)
	case int64:
		return v
	case uint:
		return int64(v)
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil {
			return 0
		}
		return parsed
	default:
		return 0
	}
}

func getBoolProp(props map[string]any, key string) bool {
	val, ok := props[key]
	if !ok || val == nil {
		return false
	}
	b, ok := val.(bool)
	return ok && b
}

func clampInt64(v, minVal, maxVal int64) int64 {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}
