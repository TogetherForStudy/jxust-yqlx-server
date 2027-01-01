package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/metrics"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

func TestMiniProgramTraffic(t *testing.T) {
	r := gin.New()
	r.Use(Logger("wx-test"))
	r.GET("/shared", func(c *gin.Context) { c.Status(401) })
	r.GET("/api/mcp", func(c *gin.Context) { c.Status(200) })
	const referer = "https://servicewechat.com/wx-test/42/page-frame.html"
	for _, req := range []struct{ path, ref string }{
		{"/shared", referer}, {"/shared", ""}, {"/shared", "https://servicewechat.com/wx-test2/42/page-frame.html"},
		{"/shared", "https://admin.example/"}, {"/api/mcp", referer},
	} {
		request := httptest.NewRequest("GET", req.path, nil)
		request.Header.Set("Referer", req.ref)
		r.ServeHTTP(httptest.NewRecorder(), request)
	}
	var total, mini, errors int
	for _, m := range metrics.Default.Take(time.Now().Add(time.Minute), nil) {
		for _, count := range m.Seconds {
			total += count
		}
		mini += m.MiniProgram.HTTP.Count
		errors += m.MiniProgram.HTTP.Status[401]
	}
	if total != 5 || mini != 1 || errors != 1 {
		t.Fatal(total, mini, errors)
	}
}

type logFixtureCache struct{ cache.Cache }

func (logFixtureCache) RunScript(context.Context, *redis.Script, []string, ...any) *redis.Cmd {
	return redis.NewCmdResult(int64(1), nil)
}

// 在子进程捕获实际输出，覆盖 Gin 的恢复日志和业务错误分支，不修改全局 logger。
func TestTelemetryLogPrivacy(t *testing.T) {
	if os.Getenv("TELEMETRY_LOG_FIXTURE") == "1" {
		serveLogFixtures(t)
		return
	}
	for _, level := range []string{"info", "debug"} {
		t.Run(level, func(t *testing.T) { checkLogPrivacy(t, level) })
	}
}

func checkLogPrivacy(t *testing.T, level string) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestTelemetryLogPrivacy$")
	cmd.Env = append(os.Environ(), "TELEMETRY_LOG_FIXTURE=1", "ENV_LOG_FORMAT=JSON", "ENV_RUNNING_LEVEL="+level)
	out, err := cmd.CombinedOutput()
	if err != nil || bytes.Contains(out, []byte("private-marker")) {
		t.Fatalf("request data in logs or fixture failure: %v\n%s", err, out)
	}
	var errors, panics, events, searches, requests int
	for _, line := range bytes.Split(out, []byte("\n")) {
		var fields map[string]any
		if json.Unmarshal(line, &fields) != nil || fields["action"] == nil {
			continue
		}
		if fields["result_count"] == "3" {
			searches++
		}
		for _, key := range []string{"client_ip", "user_id", "user_agent", "request_id", "query", "panic", "errors"} {
			if _, exists := fields[key]; exists {
				t.Fatalf("leaked %s in %s", key, line)
			}
		}
		switch fields["action"] {
		case "http_request":
			requests++
		case "http_error_response":
			errors++
		case "panic_recovered":
			panics++
		case "client_telemetry":
			events++
		}
	}
	if level == "info" && (errors != 0 || panics != 1 || events != 0 || searches != 0 || requests != 0) {
		t.Fatalf("unexpected production output: %s", out)
	}
	if level == "debug" && (errors != 1 || panics != 1 || events != 1 || searches != 8 || requests != 9) {
		t.Fatalf("missing expected log records: %s", out)
	}
}

func serveLogFixtures(t *testing.T) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(RequestID(), Logger("wx-test"), RecoveryJSON())
	h := handlers.NewTelemetryHandler(services.NewTelemetryService(nil, logFixtureCache{}))
	r.POST(constant.TelemetryIngestPath, h.IngestEvents)
	r.GET("/api/v0/config/:key", func(c *gin.Context) { panic("private-marker") })
	serve := func(method, path, body string, status int) {
		req := httptest.NewRequest(method, path+"?keyword=private-marker", strings.NewReader(body))
		req.Header.Set("User-Agent", "test-agent")
		req.Header.Set("X-Request-ID", "test-id")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
	serve("POST", constant.TelemetryIngestPath, `{"events":[]}`, 400)
	serve("POST", constant.TelemetryIngestPath, `{"events":[{"event":"review_session_summary","props":{"mode":"practice","scope":"all","keyword":"private-marker"}}]}`, 200)
	serve("GET", constant.TelemetryConfigPath, "", 500)
	for _, path := range []string{"materials/search", "failrate/search", "coursetable/search", "schedule/teacher-locations", "schedule/audit-courses", "schedule/teachers/suggest", "schedule/courses/suggest", "reviews/teacher"} {
		r.GET("/api/v0/"+path, func(c *gin.Context) {
			c.Set("user_id", uint(42))
			c.Set(constant.LogFieldResultCount, 3)
			helper.SuccessResponse(c, nil)
		})
		serve("GET", "/api/v0/"+path, "", 200)
	}
}
