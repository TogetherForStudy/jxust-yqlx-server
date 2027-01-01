package handlers

import (
	"fmt"
	"net/http"
	"sync"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/gin-gonic/gin"
)

type LogHandler struct {
	service  *services.LogService
	transfer sync.Mutex
}

func NewLogHandler(service *services.LogService) *LogHandler {
	return &LogHandler{service: service}
}

func (h *LogHandler) Overview(c *gin.Context) {
	var req request.LogRange
	if err := c.ShouldBindQuery(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	result, err := h.service.Overview(c.Request.Context(), req)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, result)
}

func (h *LogHandler) Issues(c *gin.Context) {
	var req request.LogIssues
	if err := c.ShouldBindQuery(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	result, err := h.service.Issues(c.Request.Context(), req)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, result)
}

func (h *LogHandler) Trail(c *gin.Context) {
	var req request.LogTrail
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	result, err := h.service.Trail(c.Request.Context(), req)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, result)
}

func (h *LogHandler) Download(c *gin.Context) {
	var req request.LogDownload
	if err := c.ShouldBindQuery(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	// Keep the slot until the slowest client has released the temporary ZIP.
	if !h.transfer.TryLock() {
		helper.HandleErrCode(c, constant.CommonConflict)
		return
	}
	defer h.transfer.Unlock()
	f, size, err := h.service.Download(c.Request.Context(), req)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	defer f.Close()
	name := fmt.Sprintf("metrics-%s-%s-%s.zip", req.Start, req.End, req.Kind)
	c.Header("Content-Disposition", "attachment; filename="+name)
	c.DataFromReader(http.StatusOK, size, "application/zip", f, nil)
}
