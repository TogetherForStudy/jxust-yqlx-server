package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/metrics"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Logger 结构化日志中间件
func Logger(appID string) gin.HandlerFunc {
	miniPrefix := "https://servicewechat.com/" + appID + "/"
	return func(c *gin.Context) {
		start := time.Now()
		// 在任何处理器、鉴权及异常恢复之前确定日志策略，校验失败也适用。
		path := strings.TrimSuffix(c.Request.URL.Path, "/")
		switch path {
		case constant.TelemetryIngestPath, constant.TelemetryConfigPath:
			c.Set(constant.LogFieldStripIdentity, true)
		case "/api/v0/schedule/teacher-locations", "/api/v0/schedule/audit-courses",
			"/api/v0/schedule/teachers/suggest", "/api/v0/schedule/courses/suggest",
			"/api/v0/reviews/teacher":
			c.Set(constant.LogFieldStripQuery, true)
		default:
			if strings.HasSuffix(path, "/search") || strings.HasPrefix(path, "/api/v0/auth/") || strings.HasPrefix(path, "/api/v0/admin/auth/") {
				c.Set(constant.LogFieldStripQuery, true)
			}
		}

		if c.GetBool(constant.LogFieldStripQuery) || c.GetBool(constant.LogFieldStripIdentity) {
			c.Request = c.Request.WithContext(logger.Private(c.Request.Context()))
		}
		c.Next()
		if c.FullPath() == "/health" && c.Writer.Status() == http.StatusOK {
			return
		}

		route := "unmatched"
		if c.FullPath() != "" {
			route = c.Request.Method + " " + c.FullPath()
		}
		req := metrics.Request{
			Route: route, Status: c.Writer.Status(), Code: int(helper.GetResponseBizCode(c)),
			Bytes: c.Writer.Size(), Latency: time.Since(start), Reason: c.GetString("auth_rejection"),
		}
		if kind := c.GetString("response_error_kind"); kind != "" {
			req.Reason = kind
		}
		if !c.GetBool(constant.LogFieldStripIdentity) {
			req.UserID = c.GetUint("user_id")
			req.QuestionID = c.GetUint("log_question_id")
			req.ProjectID = c.GetUint("log_project_id")
			if req.UserID != 0 && (req.Status >= 400 || req.Code != 0 || req.Latency >= metrics.SlowRequest) && !c.GetBool(constant.LogFieldStripQuery) {
				if id := helper.GetRequestID(c); len(id) == 36 && uuid.Validate(id) == nil {
					req.RequestID = id
				}
			}
		}
		cacheHit, _ := c.Get(constant.LogFieldCacheHit)
		req.CacheHit, req.HasCache = cacheHit.(bool)
		results, ok := c.Get(constant.LogFieldResultCount)
		req.HasResults = ok
		req.Empty = results == 0 || results == int64(0)
		// 同一接口可供管理端和小程序调用。来源仅用于统计，不记录原始 Referer。
		if appID != "" {
			req.Source = metrics.SourceOther
			if strings.HasPrefix(c.Request.Referer(), miniPrefix) && !IsMCPProtocolPath(path) {
				req.Source = metrics.SourceMiniProgram
			}
		}
		metrics.Default.HTTP(req)

		// 预期的 4xx 和业务错误只做汇总。调试时仍可查看单次响应。
		trace := c.GetString("panic_trace")
		mcp := c.FullPath() == constant.MCPProtocolPath
		slow := req.Latency >= metrics.SlowRequest && !(mcp && c.Request.Method == http.MethodGet)
		if req.Status < http.StatusInternalServerError && !slow && trace == "" && !logger.DebugEnabled() {
			return
		}
		fields := map[string]any{
			"http_status": req.Status, "biz_code": req.Code, "latency_ms": req.Latency.Milliseconds(),
		}
		if req.Reason != "" {
			fields["reason_code"] = req.Reason
		}
		switch {
		case trace != "":
			fields["action"] = "panic_recovered"
			fields["trace"] = trace
			logger.ErrorGin(c, fields)
		case req.Status >= http.StatusInternalServerError:
			fields["action"] = "http_error_response"
			logger.ErrorGin(c, fields)
		case slow:
			fields["action"] = "slow_request"
			if mcp {
				fields["action"] = "mcp_slow"
			}
			logger.WarnGin(c, fields)
		default:
			fields["action"] = "http_request"
			if req.Code != 0 || req.Status >= http.StatusBadRequest {
				fields["action"] = "http_error_response"
			}
			if req.HasResults {
				fields["result_count"] = results
			}
			if req.HasCache {
				fields["cache_hit"] = req.CacheHit
			}
			logger.DebugGin(c, fields)
		}
	}
}
