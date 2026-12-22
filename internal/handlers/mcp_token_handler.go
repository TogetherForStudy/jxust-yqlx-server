package handlers

import (
	"errors"
	"io"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"

	"github.com/gin-gonic/gin"
)

type MCPTokenHandler struct {
	service *services.MCPTokenService
}

func NewMCPTokenHandler(service *services.MCPTokenService) *MCPTokenHandler {
	return &MCPTokenHandler{service: service}
}

func (h *MCPTokenHandler) Create(c *gin.Context) {
	var req request.CreateMCPTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}

	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	result, err := h.service.Create(c.Request.Context(), userID, &req)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, result)
}

func (h *MCPTokenHandler) List(c *gin.Context) {
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	result, err := h.service.List(c.Request.Context(), userID)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, result)
}

func (h *MCPTokenHandler) Revoke(c *gin.Context) {
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	tokenID := c.Param("id")
	if err := h.service.Revoke(c.Request.Context(), userID, tokenID); err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, gin.H{"message": "撤销成功"})
}
