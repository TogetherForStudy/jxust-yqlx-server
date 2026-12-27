package handlers

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

type TelemetryHandler struct {
	telemetryService *services.TelemetryService
}

func NewTelemetryHandler(telemetryService *services.TelemetryService) *TelemetryHandler {
	return &TelemetryHandler{
		telemetryService: telemetryService,
	}
}

// IngestEvents 接收小程序端批量匿名遥测事件（不鉴权、不记录 IP/UA/user_id）。
func (h *TelemetryHandler) IngestEvents(c *gin.Context) {
	// 通知日志中间件本请求剥离 client_ip / user_agent，确保 CLS 中也无法做身份关联。
	c.Set(constant.LogFieldStripIdentity, true)

	if !h.telemetryService.CheckRateLimit(c.Request.Context(), c.ClientIP()) {
		helper.SuccessResponse(c, gin.H{"accepted": 0, "dropped": 0})
		return
	}

	// 验证整个请求体，包括分块传输、尾随空白和额外 JSON。
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, constant.TelemetryMaxBodyBytes))
	var req request.IngestTelemetryRequest
	if err != nil || json.Unmarshal(body, &req) != nil || binding.Validator.ValidateStruct(&req) != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}

	resp, err := h.telemetryService.IngestEvents(c.Request.Context(), &req)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, resp)
}

// GetAdminTelemetryStats 获取管理后台零隐私遥测聚合统计。
func (h *TelemetryHandler) GetAdminTelemetryStats(c *gin.Context) {
	var req struct {
		Days int `form:"days"`
	}
	if err := c.ShouldBindQuery(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	if req.Days <= 0 {
		req.Days = constant.TelemetryDefaultStatsDays
	}
	if req.Days > constant.TelemetryMaxStatsDays {
		req.Days = constant.TelemetryMaxStatsDays
	}

	stats, err := h.telemetryService.GetTelemetryStats(c.Request.Context(), req.Days)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, stats)
}
