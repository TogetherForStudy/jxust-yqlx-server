package handlers

import (
	"strings"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"

	"github.com/gin-gonic/gin"
)

type ScheduleIndexHandler struct {
	service *services.ScheduleIndexService
}

func NewScheduleIndexHandler(service *services.ScheduleIndexService) *ScheduleIndexHandler {
	return &ScheduleIndexHandler{service: service}
}

func (h *ScheduleIndexHandler) EmptyClassrooms(c *gin.Context) {
	var req request.EmptyClassroomRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	result, err := h.service.EmptyClassrooms(c, req)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	c.Set(constant.LogFieldResultCount, result.Total)
	helper.SuccessResponse(c, result)
}

func (h *ScheduleIndexHandler) TeacherLocations(c *gin.Context) {
	var req request.TeacherLocationRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	if strings.TrimSpace(req.Teacher) == "" {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	result, err := h.service.TeacherLocations(c, req)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	c.Set(constant.LogFieldResultCount, result.Total)
	helper.SuccessResponse(c, result)
}

func (h *ScheduleIndexHandler) AuditCourses(c *gin.Context) {
	var req request.AuditCourseRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	if strings.TrimSpace(req.Keyword) == "" {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	result, err := h.service.AuditCourses(c, req)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	c.Set(constant.LogFieldResultCount, result.Total)
	helper.SuccessResponse(c, result)
}

func (h *ScheduleIndexHandler) SuggestTeachers(c *gin.Context) {
	var req request.ScheduleSuggestRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	result, err := h.service.SuggestTeachers(c, req)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	c.Set(constant.LogFieldResultCount, len(result.List))
	helper.SuccessResponse(c, result)
}

func (h *ScheduleIndexHandler) SuggestCourses(c *gin.Context) {
	var req request.ScheduleSuggestRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	result, err := h.service.SuggestCourses(c, req)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	c.Set(constant.LogFieldResultCount, len(result.List))
	helper.SuccessResponse(c, result)
}

func (h *ScheduleIndexHandler) Meta(c *gin.Context) {
	var req request.ScheduleMetaRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	result, err := h.service.Meta(c, req.Semester)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, result)
}
