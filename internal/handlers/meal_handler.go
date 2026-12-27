package handlers

import (
	"strconv"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"
	"github.com/gin-gonic/gin"
)

type MealHandler struct{ service *services.MealService }

func NewMealHandler(service *services.MealService) *MealHandler {
	return &MealHandler{service: service}
}

func (h *MealHandler) Current(c *gin.Context) {
	status, err := h.service.Current(c.Request.Context(), helper.GetUserID(c))
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, status)
}

func (h *MealHandler) Draw(c *gin.Context) {
	var req request.DrawMealRequest
	if c.ShouldBindJSON(&req) != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	meal, err := h.service.Draw(c.Request.Context(), helper.GetUserID(c), req)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, meal)
}

func (h *MealHandler) History(c *gin.Context) {
	var req request.MealPageRequest
	if c.ShouldBindQuery(&req) != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	page := utils.GetPagination(req.Page, req.Size)
	rows, total, err := h.service.History(c.Request.Context(), helper.GetUserID(c), page)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.PageSuccessResponse(c, rows, total, page.Page, page.Size)
}

func (h *MealHandler) Rate(c *gin.Context) {
	var req request.RateMealRequest
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 || c.ShouldBindJSON(&req) != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	if err := h.service.Rate(c.Request.Context(), helper.GetUserID(c), uint(id), *req.Rating); err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, req)
}

func (h *MealHandler) List(c *gin.Context) {
	var req request.ListMealsRequest
	if c.ShouldBindQuery(&req) != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	rows, total, err := h.service.List(c.Request.Context(), req)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.PageSuccessResponse(c, rows, total, req.Page, req.Size)
}

func (h *MealHandler) Create(c *gin.Context) {
	var req request.CreateMealRequest
	if c.ShouldBindJSON(&req) != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	meal, err := h.service.Create(c.Request.Context(), req)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, meal)
}

func (h *MealHandler) Update(c *gin.Context) {
	var req request.UpdateMealRequest
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 || c.ShouldBindJSON(&req) != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	meal, err := h.service.Update(c.Request.Context(), uint(id), req)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, meal)
}

func (h *MealHandler) SetStatus(c *gin.Context) {
	var req request.SetMealStatusRequest
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 || c.ShouldBindJSON(&req) != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	if err := h.service.SetStatus(c.Request.Context(), uint(id), req); err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, req)
}
