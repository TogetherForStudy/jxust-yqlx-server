package services

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type telemetryTestCache struct {
	cache.Cache
	client *redis.Client
	key    string
}

func (c *telemetryTestCache) RunScript(ctx context.Context, script *redis.Script, keys []string, args ...any) *redis.Cmd {
	c.key = keys[0]
	return script.Run(ctx, c.client, keys, args...)
}

func TestTelemetryRateWindow(t *testing.T) {
	addr := os.Getenv("GOJXUST_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set GOJXUST_TEST_REDIS_ADDR for Redis integration")
	}
	ctx := t.Context()
	client := redis.NewClient(&redis.Options{Addr: addr})
	defer client.Close()
	ca := &telemetryTestCache{client: client}
	s := NewTelemetryService(nil, ca)
	ip := fmt.Sprintf("test-%d", time.Now().UnixNano())
	if !s.CheckRateLimit(ctx, ip) {
		t.Fatal("first request rejected")
	}
	defer client.Del(ctx, ca.key)
	if ttl := client.PTTL(ctx, ca.key).Val(); ttl <= 0 || ttl > time.Minute {
		t.Fatalf("initial TTL %v", ttl)
	}
	if err := client.Set(ctx, ca.key, constant.TelemetryRateLimitPerMin-1, 0).Err(); err != nil {
		t.Fatal(err)
	}
	if !s.CheckRateLimit(ctx, ip) || s.CheckRateLimit(ctx, ip) {
		t.Fatal("unexpected fixed window boundary")
	}
	if client.PTTL(ctx, ca.key).Val() <= 0 {
		t.Fatal("missing TTL was not repaired")
	}
	client.Expire(ctx, ca.key, 10*time.Second)
	s.CheckRateLimit(ctx, ip)
	if client.PTTL(ctx, ca.key).Val() > 10*time.Second {
		t.Fatal("window extended")
	}
}

func TestTelemetryDailyUpsert(t *testing.T) {
	dsn := os.Getenv("GOJXUST_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set GOJXUST_TEST_MYSQL_DSN for MySQL integration")
	}
	db, err := gorm.Open(mysql.Open(dsn))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	table := fmt.Sprintf("telemetry_test_%d", time.Now().UnixNano())
	if err := db.Table(table).AutoMigrate(&models.TelemetryDailyMetric{}); err != nil {
		t.Fatal(err)
	}
	defer db.Migrator().DropTable(table)
	s := NewTelemetryService(db.Table(table).Session(&gorm.Session{}), nil)
	now := time.Date(2026, 12, 27, 0, 1, 0, 0, s.nowChina().Location())
	s.nowFn = func() time.Time { return now }
	batch := &request.IngestTelemetryRequest{Events: []request.TelemetryEventInput{
		{Event: "theme_state", Props: map[string]any{"theme": "dark"}},
		{Event: "search_quality", Props: map[string]any{"module": "material", "action": "query"}},
		{Event: "request_error_modal", Props: map[string]any{"error_type": "biz", "route_template": "/api/v0/config/sample-name-001"}},
	}}
	for range 2 {
		result, err := s.IngestEvents(t.Context(), batch)
		if err != nil || result.Accepted != 2 || result.Dropped != 1 {
			t.Fatalf("result=%v, err=%v", result, err)
		}
	}
	stats, err := s.GetTelemetryStats(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if stats.TotalEvents != 4 || stats.DailyTrend[0].Count != 4 || stats.ThemeDistribution[0].Count != 2 || stats.ClientErrorModals.TopRoutes[0].Key != "/api/v0/config/:key" {
		t.Fatalf("unexpected rollup: %+v", stats)
	}

	// 跨日完成的续答只给前一天的会话增加作答和时长，当天事件量仍记入当天。
	props := map[string]any{"mode": "practice", "scope": "all", "answered": 5, "correct": 5, "duration_sec": 50}
	review := &request.IngestTelemetryRequest{Events: []request.TelemetryEventInput{{Event: "review_session_summary", Props: props}}}
	if _, err := s.IngestEvents(t.Context(), review); err != nil {
		t.Fatal(err)
	}
	now = now.AddDate(0, 0, 1)
	props["continued"], props["days_ago"], props["completed"], props["correct"] = true, 1, true, 0
	if _, err := s.IngestEvents(t.Context(), review); err != nil {
		t.Fatal(err)
	}
	today, err := s.GetTelemetryStats(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if today.TotalEvents != 1 || today.ReviewQuality.Sessions != 0 || today.ReviewQuality.Completed != 0 || today.ReviewQuality.TotalAnswered != 0 {
		t.Fatalf("continuation leaked into today's cohort: %+v", today)
	}
	week, err := s.GetTelemetryStats(t.Context(), 7)
	if err != nil {
		t.Fatal(err)
	}
	quality := week.ReviewQuality
	if quality.Sessions != 1 || quality.Completed != 1 || quality.TotalAnswered != 10 || quality.AccuracyRate != 50 || quality.AvgDurationSec != 100 {
		t.Fatalf("incorrect cross-day rollup: %+v", quality)
	}
}
