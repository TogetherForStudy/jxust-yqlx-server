package handlers

import (
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"

	"github.com/gin-gonic/gin"
)

type FailRateHandler struct {
	service *services.FailRateService
}

func NewFailRateHandler(service *services.FailRateService) *FailRateHandler {
	return &FailRateHandler{service: service}
}

// SearchFailRate 搜索接口：按课程名关键词分页，默认 failrate 降序
func (h *FailRateHandler) SearchFailRate(c *gin.Context) {
	var req request.SearchFailRateRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}

	if req.Page <= 0 {
		req.Page = 1
	}
	if req.Size <= 0 {
		req.Size = services.FailRateDefaultPageSize
	} else if req.Size > services.FailRateMaxPageSize {
		req.Size = services.FailRateMaxPageSize
	}

	ctx := c.Request.Context()
	list, total, err := h.service.Search(ctx, req.Keyword, req.Semester, req.Page, req.Size)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	var semesters []string
	if req.Page == 1 && req.Keyword != "" {
		semesters, err = h.service.Semesters(ctx, req.Keyword)
		if err != nil {
			helper.HandleError(c, err)
			return
		}
	}
	items := make([]response.FailRateItem, 0, len(list))
	for _, it := range list {
		items = append(items, response.FailRateItem{
			ID:         it.ID,
			CourseName: it.CourseName,
			Department: it.Department,
			Semester:   it.Semester,
			FailRate:   it.FailRate,
		})
	}

	c.Set(constant.LogFieldResultCount, total)
	helper.SuccessResponse(c, response.FailRateListResponse{
		Semesters: semesters,
		List:      items,
		Total:     total,
		Page:      req.Page,
		Size:      req.Size,
	})
}

// RandFailRate 随机返回10条
func (h *FailRateHandler) RandFailRate(c *gin.Context) {
	list, err := h.service.Rand(c, 10)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	items := make([]response.FailRateItem, 0, len(list))
	for _, it := range list {
		items = append(items, response.FailRateItem{
			ID:         it.ID,
			CourseName: it.CourseName,
			Department: it.Department,
			Semester:   it.Semester,
			FailRate:   it.FailRate,
		})
	}

	c.Set(constant.LogFieldResultCount, len(items))
	helper.SuccessResponse(c, response.FailRateListResponse{List: items})
}
