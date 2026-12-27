package handlers

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

type telemetryRateCache struct {
	cache.Cache
	err error
}

func (c telemetryRateCache) RunScript(context.Context, *redis.Script, []string, ...any) *redis.Cmd {
	return redis.NewCmdResult(int64(1), c.err)
}

func TestTelemetryUnavailableLimiter(t *testing.T) {
	for _, ca := range []cache.Cache{nil, telemetryRateCache{err: context.DeadlineExceeded}} {
		r := gin.New()
		r.POST(constant.TelemetryIngestPath, NewTelemetryHandler(services.NewTelemetryService(nil, ca)).IngestEvents)
		req := httptest.NewRequest(http.MethodPost, constant.TelemetryIngestPath, strings.NewReader("invalid json"))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"accepted":0`) || !strings.Contains(w.Body.String(), `"dropped":0`) {
			t.Fatalf("expected early drop before parsing: %d %s", w.Code, w.Body)
		}
	}
}

func TestTelemetryHandlerIngestEvents(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := services.NewTelemetryService(nil, telemetryRateCache{})
	h := NewTelemetryHandler(svc)

	var stripFlag bool
	r := gin.New()
	r.POST("/api/v0/telemetry/events", func(c *gin.Context) {
		h.IngestEvents(c)
		stripFlag = c.GetBool(constant.LogFieldStripIdentity)
	})

	body := `{"events":[{"event":"theme_state","props":{"theme":"dark"}},{"event":"unknown_bad"},{},{"event":"` + strings.Repeat("x", 65) + `"}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/v0/telemetry/events", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d: %s", w.Code, w.Body.String())
	}
	if !stripFlag {
		t.Fatal("expected LogFieldStripIdentity to be set on telemetry ingest route")
	}
	if !bytes.Contains(w.Body.Bytes(), []byte(`"accepted":1`)) || !bytes.Contains(w.Body.Bytes(), []byte(`"dropped":3`)) {
		t.Fatalf("unexpected response body: %s", w.Body.String())
	}
}

func TestTelemetryBodyLimits(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST(constant.TelemetryIngestPath, NewTelemetryHandler(services.NewTelemetryService(nil, telemetryRateCache{})).IngestEvents)
	batch := func(n int) string {
		event := `{"event":"theme_state","props":{"theme":"dark"}}`
		return `{"events":[` + strings.Repeat(event+",", n-1) + event + "]}"
	}
	body := batch(1)
	limit := body + strings.Repeat(" ", constant.TelemetryMaxBodyBytes-len(body))
	for _, tc := range []struct {
		name, payload string
		want          int
	}{
		{"at limit", limit, 200}, {"trailing whitespace", limit + " ", 400},
		{"second object", body + body, 400}, {"max events", batch(constant.TelemetryMaxBatchSize), 200},
		{"too many events", batch(constant.TelemetryMaxBatchSize + 1), 400}, {"empty", `{"events":[]}`, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, constant.TelemetryIngestPath, strings.NewReader(tc.payload))
			req.ContentLength = -1
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("got %d, want %d: %s", w.Code, tc.want, w.Body)
			}
		})
	}
}
