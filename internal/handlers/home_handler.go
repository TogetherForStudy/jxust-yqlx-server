package handlers

import (
	"strings"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/gin-gonic/gin"
)

type HomeHandler struct{ service *services.HomeService }

func NewHomeHandler(service *services.HomeService) *HomeHandler {
	return &HomeHandler{service: service}
}

func (h *HomeHandler) Overview(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	sections := []string{constant.HomeNotifications, constant.HomeTasks, constant.HomeCountdowns, constant.HomeMeal}
	if raw, ok := c.GetQuery("sections"); ok {
		sections = strings.Split(raw, ",")
	}
	result, err := h.service.Overview(c.Request.Context(), helper.GetUserID(c), sections)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, result)
}
