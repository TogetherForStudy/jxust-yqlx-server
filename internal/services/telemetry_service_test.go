package services

import (
	"context"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"
	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

func TestSanitizeTelemetryRoute(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"/api/v0/questions/17971", "/api/v0/questions/:id"},
		{"/api/v0/materials/a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4/download?foo=bar", "/api/v0/materials/:hash/download"},
		{"https://api.example.com/api/v0/stat/project/54/online?x=1", "/api/v0/stat/project/:id/online"},
		{"/images/0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef.png?_ims=xxx", "/images/:hash.png"},
		{"/api/v0/coursetable/", "/api/v0/coursetable/"},
		{"/api/v0/config/sample-name-001", "/api/v0/config/:key"},
		{"/api/v0/config/:key", "/api/v0/config/:key"},
		{"/api/v0/mcp/tokens/33b5a5ea-7232-426d-a218-11968b9a0651?x=1", "/api/v0/mcp/tokens/:id"},
		{"/api/v0/mcp/tokens/:id", "/api/v0/mcp/tokens/:id"},
		{"/api/v0/mcp/tokens/invalid-id", "other"},
		{"/api/v0/mcp/tokens/33b5a5ea-7232-426d-a218-11968b9a0651/extra", "other"},
		{"/api/v0/questions/:id", "/api/v0/questions/:id"},
		{"/api/v0/people/abc-001", "other"},
		{"/api/v0/questions/33b5a5ea-7232-426d-a218-11968b9a0651", "other"},
		{"/images/name.png", "other"},
		{"http://", ""},
		{"http://?invalid", ""},
		{"/not-allowed/123", ""},
		{"/api/v0/search/张三", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := SanitizeTelemetryRoute(tc.in); got != tc.want {
			t.Errorf("SanitizeTelemetryRoute(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestExpandClientEventZeroPIIAndValidation(t *testing.T) {
	deltas := map[telemetryDeltaKey]*telemetryDelta{}

	// 1. 合法事件携带多余敏感字段：合法字段保留，多余隐私字段绝不进入日志或聚合。
	logFields, ok := expandClientEvent(request.TelemetryEventInput{
		Event: constant.TelemetryEventSearchQuality,
		Props: map[string]any{
			"module":        "teacher",
			"action":        "query",
			"result_bucket": "0",
			"keyword":       "张教授",
			"user_id":       12345,
			"client_ip":     "1.2.3.4",
		},
	}, deltas, nil)
	if !ok {
		t.Fatal("expected search_quality event to be accepted")
	}
	for _, forbidden := range []string{"keyword", "user_id", "client_ip"} {
		if _, exists := logFields[forbidden]; exists {
			t.Fatalf("forbidden PII key %q leaked into logFields: %v", forbidden, logFields)
		}
	}
	if deltas[telemetryDeltaKey{Event: constant.TelemetryEventSearchQuality, MetricKey: constant.TelemetryMetricModuleZero, Dimension: "teacher"}].Count != 1 {
		t.Fatal("expected zero result counter to increment")
	}

	// 2. 非法事件或非白名单枚举应被丢弃。
	if _, ok := expandClientEvent(request.TelemetryEventInput{
		Event: "unknown_event",
		Props: map[string]any{"x": 1},
	}, deltas, nil); ok {
		t.Fatal("expected unknown event to be rejected")
	}
	if _, ok := expandClientEvent(request.TelemetryEventInput{
		Event: constant.TelemetryEventThemeState,
		Props: map[string]any{"theme": "blue"},
	}, deltas, nil); ok {
		t.Fatal("expected invalid theme enum to be rejected")
	}

	// 3. 刷题会话摘要：correct 超过 answered 时应被钳制到 answered。
	_, ok = expandClientEvent(request.TelemetryEventInput{
		Event: constant.TelemetryEventReviewSessionSummary,
		Props: map[string]any{
			"project_id":   float64(54),
			"mode":         "practice",
			"scope":        "mock",
			"answered":     float64(20),
			"correct":      float64(999),
			"duration_sec": float64(300),
			"completed":    true,
			"settings": map[string]any{
				"instantJudge":  true,
				"studyMaskMode": false,
				"unknownKey":    true,
			},
		},
	}, deltas, []uint{54})
	if !ok {
		t.Fatal("expected review_session_summary to be accepted")
	}
	ansDelta := deltas[telemetryDeltaKey{Event: constant.TelemetryEventReviewSessionSummary, MetricKey: constant.TelemetryMetricSummary, Dimension: "practice_answers"}]
	if ansDelta == nil || ansDelta.Count != 20 || ansDelta.ValueSum != 20 {
		t.Fatalf("expected clamped answered=20, correct=20, got %+v", ansDelta)
	}
	if _, exists := deltas[telemetryDeltaKey{Event: constant.TelemetryEventReviewSessionSummary, MetricKey: constant.TelemetryMetricSettingTotal, Dimension: "unknownKey"}]; exists {
		t.Fatal("unknown setting key should be ignored")
	}
}

func TestDownloadFailureReasonAllowlist(t *testing.T) {
	for _, reason := range []string{"domain", "", "https://example.test/image?secret=value"} {
		evt := request.TelemetryEventInput{Event: "image_load_error", Props: map[string]any{
			"source": "local_signed", "stage": "download", "reason": reason,
		}}
		deltas := map[telemetryDeltaKey]*telemetryDelta{}
		fields, ok := expandClientEvent(evt, deltas, nil)
		_, stored := deltas[telemetryDeltaKey{Event: evt.Event, MetricKey: constant.TelemetryMetricDownloadReason, Dimension: reason}]
		if stored != (reason == "domain") {
			t.Fatal(deltas)
		}
		if !ok || (reason == "domain" && fields["reason"] != reason) || (reason != "domain" && fields["reason"] != nil) {
			t.Fatalf("unexpected download fields: %v", fields)
		}
	}
}

func TestTelemetryBizCodeAllowlist(t *testing.T) {
	for _, code := range []any{nil, 0, -1, 999999, "unknown", 11003.5, float64(11003), "11003"} {
		deltas := map[telemetryDeltaKey]*telemetryDelta{}
		evt := request.TelemetryEventInput{Event: "request_error_modal", Props: map[string]any{
			"error_type": "biz", "biz_code": code,
		}}
		fields, ok := expandClientEvent(evt, deltas, nil)
		_, logged := fields["biz_code"]
		valid := code == float64(11003) || code == "11003"
		if !ok || logged != valid || deltas[telemetryDeltaKey{Event: evt.Event, MetricKey: "error_type", Dimension: "biz"}] == nil {
			t.Fatalf("code=%v fields=%v deltas=%v", code, fields, deltas)
		}
		if valid {
			if len(deltas) != 3 || deltas[telemetryDeltaKey{Event: evt.Event, MetricKey: "biz_code", Dimension: "11003"}] == nil {
				t.Fatalf("missing known code: %v", deltas)
			}
		} else if len(deltas) != 2 {
			t.Fatalf("unexpected dimension for %v: %v", code, deltas)
		}
	}
}

func TestTelemetryProjectDimensions(t *testing.T) {
	deltas := map[telemetryDeltaKey]*telemetryDelta{}
	for _, id := range []any{42, "42", 42.5, 43, -1, 1_000_001} {
		evt := request.TelemetryEventInput{Event: "review_session_summary", Props: map[string]any{
			"mode": "practice", "scope": "all", "project_id": id,
			"completed": true, "answered": 1, "correct": 1,
		}}
		if _, ok := expandClientEvent(evt, deltas, []uint{42, 1_000_000}); !ok {
			t.Fatalf("rejected overall review for project %v", id)
		}
	}
	projectMetrics := 0
	for key, delta := range deltas {
		if strings.HasPrefix(key.MetricKey, "project") {
			projectMetrics++
			if key.Dimension != "42" || delta.Count != 2 {
				t.Fatalf("unexpected project dimension %+v: %+v", key, delta)
			}
		}
	}
	total := deltas[telemetryDeltaKey{Event: "review_session_summary", MetricKey: "summary", Dimension: "completed"}]
	if projectMetrics != 3 || total == nil || total.Count != 6 {
		t.Fatalf("project metrics=%d, total=%+v", projectMetrics, total)
	}
}

func TestTelemetryProjectSnapshotFailure(t *testing.T) {
	db := newDryRunDB(t)
	loads := 0
	err := db.Callback().Query().Before("gorm:query").Register("test:project_ids", func(tx *gorm.DB) {
		loads++
		if loads == 1 {
			tx.AddError(context.DeadlineExceeded)
			return
		}
		*tx.Statement.Dest.(*[]uint) = []uint{42}
	})
	if err != nil {
		t.Fatal(err)
	}
	var projects, summaries int
	err = db.Callback().Create().Before("gorm:create").Register("test:review_rows", func(tx *gorm.DB) {
		for _, row := range *tx.Statement.Dest.(*[]map[string]any) {
			switch row["metric_key"] {
			case "project":
				projects++
			case "mode":
				summaries++
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	svc := NewTelemetryService(db, nil)
	event := request.TelemetryEventInput{Event: "review_session_summary", Props: map[string]any{
		"mode": "practice", "scope": "all", "project_id": 42,
	}}
	batch := &request.IngestTelemetryRequest{Events: []request.TelemetryEventInput{event, event}}
	for i := range 3 {
		result, err := svc.IngestEvents(t.Context(), batch)
		if err != nil || result.Accepted != 2 || summaries != i+1 || projects != i {
			t.Fatalf("batch %d: result=%+v err=%v summaries=%d projects=%d", i, result, err, summaries, projects)
		}
	}
	if loads != 2 {
		t.Fatalf("expected one failed load and one shared successful load, got %d", loads)
	}
}

func TestTelemetryTopProjectLookup(t *testing.T) {
	db := newDryRunDB(t)
	var lookups int
	err := db.Callback().Row().After("gorm:row").Register("test:lookup_count", func(tx *gorm.DB) {
		lookups++
		if len(tx.Statement.Vars) != constant.TelemetryStatsTopProjectsLimit {
			t.Errorf("unexpected lookup size %d", len(tx.Statement.Vars))
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	var rows []models.TelemetryDailyMetric
	for i := 1; i <= 15; i++ {
		rows = append(rows, models.TelemetryDailyMetric{StatDate: now, Event: "review_session_summary",
			MetricKey: "project", Dimension: strconv.Itoa(i), Count: int64(i)})
	}
	stats := NewTelemetryService(db, nil).buildTelemetryStatsResponse(t.Context(), 1, now, rows)
	top := stats.ReviewQuality.TopProjects
	if lookups != 1 || len(top) != 10 || top[0].ProjectID != 15 || top[9].ProjectName != "项目 #6" {
		t.Fatalf("lookups=%d, top=%+v", lookups, top)
	}
}

func TestMCPMetricsBoundedWrites(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := newDryRunDB(t)
		var writes atomic.Int32
		release := make(chan struct{})
		err := db.Callback().Create().Before("gorm:create").Register("test:block_rollup", func(tx *gorm.DB) {
			writes.Add(1)
			<-release
		})
		if err != nil {
			t.Fatal(err)
		}
		svc := NewTelemetryService(db, nil)
		for range 20 {
			svc.RecordMCPToolCall("listHeroes", 10, true)
		}
		synctest.Wait()
		close(release)
		synctest.Wait()
		if got := writes.Load(); got != constant.TelemetryMCPMaxConcurrent {
			t.Fatalf("writes during burst = %d", got)
		}
		svc.RecordMCPToolCall("listHeroes", 10, false)
		synctest.Wait()
		if writes.Load() != constant.TelemetryMCPMaxConcurrent+1 {
			t.Fatal("write slot was not released")
		}
	})
}

func TestBuildTelemetryStatsResponse(t *testing.T) {
	loc := utils.GetChinaLocation()
	today := time.Date(2026, 12, 27, 0, 0, 0, 0, loc)
	yesterday := today.AddDate(0, 0, -1)

	rows := []models.TelemetryDailyMetric{
		{StatDate: today, Event: constant.TelemetryEventThemeState, MetricKey: constant.TelemetryMetricEvents, Dimension: "", Count: 10},
		{StatDate: today, Event: constant.TelemetryEventThemeState, MetricKey: constant.TelemetryMetricTheme, Dimension: "dark", Count: 6},
		{StatDate: today, Event: constant.TelemetryEventThemeState, MetricKey: constant.TelemetryMetricTheme, Dimension: "light", Count: 4},
		{StatDate: yesterday, Event: constant.TelemetryEventDailyWordAction, MetricKey: constant.TelemetryMetricEvents, Dimension: "", Count: 25},
		{StatDate: yesterday, Event: constant.TelemetryEventDailyWordAction, MetricKey: constant.TelemetryMetricAction, Dimension: "impression", Count: 20},
		{StatDate: yesterday, Event: constant.TelemetryEventDailyWordAction, MetricKey: constant.TelemetryMetricAction, Dimension: "open_detail", Count: 5},
		{StatDate: today, Event: constant.TelemetryEventPomodoroEvent, MetricKey: constant.TelemetryMetricModeAction, Dimension: "focus:start", Count: 10},
		{StatDate: today, Event: constant.TelemetryEventPomodoroEvent, MetricKey: constant.TelemetryMetricModeAction, Dimension: "focus:complete", Count: 7},
		{StatDate: today, Event: constant.TelemetryEventPomodoroEvent, MetricKey: constant.TelemetryMetricModeAction, Dimension: "focus:reset_early", Count: 3},
		{StatDate: today, Event: constant.TelemetryEventReviewSessionSummary, MetricKey: constant.TelemetryMetricMode, Dimension: "practice", Count: 4, ValueSum: 800},
		{StatDate: today, Event: constant.TelemetryEventReviewSessionSummary, MetricKey: constant.TelemetryMetricSummary, Dimension: "completed", Count: 3},
		{StatDate: today, Event: constant.TelemetryEventReviewSessionSummary, MetricKey: constant.TelemetryMetricSummary, Dimension: "practice_answers", Count: 100, ValueSum: 82},
		{StatDate: today, Event: constant.TelemetryEventSearchQuality, MetricKey: constant.TelemetryMetricModuleQuery, Dimension: "material", Count: 40},
		{StatDate: today, Event: constant.TelemetryEventSearchQuality, MetricKey: constant.TelemetryMetricModuleZero, Dimension: "material", Count: 6},
		{StatDate: today, Event: constant.TelemetryEventSearchQuality, MetricKey: constant.TelemetryMetricModuleClick, Dimension: "material", Count: 28},
		{StatDate: today, Event: constant.TelemetryEventMCPToolCall, MetricKey: constant.TelemetryMetricTool, Dimension: "emptyClassrooms", Count: 10, ValueSum: 150},
		{StatDate: today, Event: constant.TelemetryEventMCPToolCall, MetricKey: constant.TelemetryMetricToolError, Dimension: "emptyClassrooms", Count: 1},
	}

	svc := NewTelemetryService(nil, nil)
	resp := svc.buildTelemetryStatsResponse(context.Background(), 7, today, rows)

	if resp.Days != 7 || len(resp.DailyTrend) != 7 {
		t.Fatalf("expected 7 daily points, got days=%d len=%d", resp.Days, len(resp.DailyTrend))
	}
	if resp.TotalEvents != 35 {
		t.Fatalf("expected total_events=35, got %d", resp.TotalEvents)
	}
	if resp.DailyWordFunnel.OpenRate != 25.0 {
		t.Fatalf("expected daily word open_rate=25.0, got %.1f", resp.DailyWordFunnel.OpenRate)
	}
	if resp.PomodoroFunnel.CompletionRate != 70.0 {
		t.Fatalf("expected pomodoro completion_rate=70.0, got %.1f", resp.PomodoroFunnel.CompletionRate)
	}
	if resp.ReviewQuality.AccuracyRate != 82.0 || resp.ReviewQuality.CompletionRate != 75.0 || resp.ReviewQuality.AvgDurationSec != 200 {
		t.Fatalf("unexpected review quality: %+v", resp.ReviewQuality)
	}
	if len(resp.SearchQuality) == 0 || resp.SearchQuality[0].Module != "material" || resp.SearchQuality[0].ZeroResultRate != 15.0 || resp.SearchQuality[0].ClickRate != 70.0 {
		t.Fatalf("unexpected search quality: %+v", resp.SearchQuality)
	}
	if len(resp.MCPTools) != 1 || resp.MCPTools[0].AvgLatencyMs != 15 || resp.MCPTools[0].ErrorRate != 10.0 {
		t.Fatalf("unexpected mcp tools: %+v", resp.MCPTools)
	}
}

func TestTelemetryRetriesOnlyRolledBackDeadlocks(t *testing.T) {
	for _, tc := range []struct {
		name         string
		code         uint16
		failures     int
		wantAttempts int
	}{
		{"deadlock then success", 1213, 1, 2},
		{"persistent deadlock", 1213, 4, 3},
		{"connection lost", 2013, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := newDryRunDB(t)
			attempts := 0
			err := db.Callback().Create().Before("gorm:create").Register("test:deadlock", func(tx *gorm.DB) {
				attempts++
				if attempts <= tc.failures {
					tx.AddError(&mysql.MySQLError{Number: tc.code})
				}
			})
			if err != nil {
				t.Fatal(err)
			}
			svc := NewTelemetryService(db, nil)
			deltas := map[telemetryDeltaKey]*telemetryDelta{
				{Event: "theme_state", MetricKey: "theme", Dimension: "light"}: {Count: 1},
			}
			err = svc.flushDeltas(t.Context(), time.Now(), deltas)
			if attempts != tc.wantAttempts || (err != nil) != (tc.failures >= tc.wantAttempts) {
				t.Fatalf("attempts=%d, err=%v", attempts, err)
			}
		})
	}
}

func TestFlushDeltasGeneratesDeterministicUpsertSQL(t *testing.T) {
	db := newDryRunDB(t)
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, utils.GetChinaLocation())
	deltas := map[telemetryDeltaKey]*telemetryDelta{
		{Event: constant.TelemetryEventThemeState, MetricKey: constant.TelemetryMetricTheme, Dimension: "light"}: {Count: 1},
		{Event: constant.TelemetryEventThemeState, MetricKey: constant.TelemetryMetricTheme, Dimension: "dark"}:  {Count: 2},
	}

	sql := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
		return upsertTelemetryDeltas(tx, now, deltas)
	})
	if !strings.Contains(sql, "ON DUPLICATE KEY UPDATE") || !strings.Contains(sql, "count + VALUES(count)") {
		t.Fatalf("expected MySQL ON DUPLICATE KEY UPDATE upsert SQL, got: %s", sql)
	}
	if !strings.Contains(sql, "'2026-12-27'") {
		t.Fatalf("stat_date must be a calendar date independent of the MySQL connection time zone: %s", sql)
	}
	darkPos := strings.Index(sql, "'dark'")
	lightPos := strings.Index(sql, "'light'")
	if darkPos < 0 || lightPos < 0 || darkPos > lightPos {
		t.Fatalf("expected deterministic sorted order ('dark' before 'light') to prevent deadlocks: %s", sql)
	}
}

func TestTelemetryRejectedSearchHasNoSideEffects(t *testing.T) {
	deltas := map[telemetryDeltaKey]*telemetryDelta{}
	expandClientEvent(request.TelemetryEventInput{Event: "theme_state", Props: map[string]any{"theme": "light"}}, deltas, nil)
	for _, bucket := range []string{"", "invalid"} {
		_, ok := expandClientEvent(request.TelemetryEventInput{Event: "search_quality", Props: map[string]any{
			"action": "query", "module": "material", "result_bucket": bucket,
		}}, deltas, nil)
		if ok || len(deltas) != 2 {
			t.Fatalf("rejected search changed the batch: %v", deltas)
		}
	}
}

func TestModalBindLimitOutsideTopCodes(t *testing.T) {
	now := time.Now()
	rows := []models.TelemetryDailyMetric{
		{Event: "request_error_modal", MetricKey: "error_type", Dimension: "biz", Count: 100},
		{Event: "request_error_modal", MetricKey: "biz_code", Dimension: "22005", Count: 1},
	}
	for i := range constant.TelemetryStatsTopRoutesLimit {
		rows = append(rows, models.TelemetryDailyMetric{
			Event: "request_error_modal", MetricKey: "biz_code", Dimension: strconv.Itoa(11000 + i), Count: 2,
		})
	}
	stats := NewTelemetryService(nil, nil).buildTelemetryStatsResponse(t.Context(), 1, now, rows)
	if stats.ClientErrorModals.BindLimitCount != 1 || stats.ClientErrorModals.Total != 100 {
		t.Fatalf("unexpected modal totals: %+v", stats.ClientErrorModals)
	}
}

func TestTelemetryResumeAndLegacyDimensions(t *testing.T) {
	deltas := map[telemetryDeltaKey]*telemetryDelta{}
	for _, resumed := range []bool{false, true} {
		props := map[string]any{
			"mode": "practice", "scope": "mock", "project_id": 42,
			"answered": 5, "correct": 5, "duration_sec": 50,
			"settings": map[string]any{"instantJudge": true},
		}
		if resumed {
			props["continued"], props["completed"], props["correct"] = true, true, 0
		}
		fields, ok := expandClientEvent(request.TelemetryEventInput{Event: "review_session_summary", Props: props}, deltas, []uint{42})
		if !ok || len(fields) != 2 || fields["action"] != "client_telemetry" || fields["event"] != "review_session_summary" {
			t.Fatalf("unexpected review log: %v", fields)
		}
	}
	for _, action := range []string{"memory_hit", "disk_hit", "version_hit", "offline_fallback", "cache_hit", "network_sync"} {
		if _, ok := expandClientEvent(request.TelemetryEventInput{Event: "schedule_action", Props: map[string]any{"action": action}}, deltas, nil); !ok {
			t.Fatalf("rejected cache source %s", action)
		}
	}
	now := time.Now()
	rows := []models.TelemetryDailyMetric{{StatDate: now, Event: "request_error_modal", MetricKey: "route", Dimension: "/api/v0/config/old-value", Count: 1}}
	for key, value := range deltas {
		rows = append(rows, models.TelemetryDailyMetric{StatDate: now, Event: key.Event, MetricKey: key.MetricKey, Dimension: key.Dimension, Count: value.Count, ValueSum: value.ValueSum})
	}
	stats := NewTelemetryService(nil, nil).buildTelemetryStatsResponse(t.Context(), 1, now, rows)
	r := stats.ReviewQuality
	if r.Sessions != 1 || r.Completed != 1 || r.TotalAnswered != 10 || r.TotalCorrect != 5 || r.AvgDurationSec != 100 || r.AccuracyRate != 50 || r.CompletionRate != 100 {
		t.Fatalf("incorrect continuation totals: %+v", r)
	}
	if r.TopProjects[0].Sessions != 1 || r.TopProjects[0].AccuracyRate != 50 || r.Settings[0].Total != 1 || r.ScopeBreakdown[0].Count != 1 {
		t.Fatalf("duplicate dimensions: %+v", r)
	}
	if len(stats.ScheduleActions) != 6 || stats.ClientErrorModals.TopRoutes[0].Key != "/api/v0/config/:key" {
		t.Fatalf("unexpected dimensions: %+v", stats)
	}
}
