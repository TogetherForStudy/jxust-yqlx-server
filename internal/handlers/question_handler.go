package handlers

import (
	"github.com/gin-gonic/gin"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
)

type QuestionHandler struct {
	questionService *services.QuestionService
}

func NewQuestionHandler(questionService *services.QuestionService) *QuestionHandler {
	return &QuestionHandler{
		questionService: questionService,
	}
}

// ===================== 用户接口 =====================

// GetProjects 获取项目列表
// @Summary 获取项目列表
// @Description 获取所有启用的项目列表（含用户使用记录）
// @Tags 刷题
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Success 200 {object} utils.Response{data=[]response.QuestionProjectResponse}
// @Failure 401 {object} utils.Response
// @Router /api/v0/questions/projects [get]
func (h *QuestionHandler) GetProjects(c *gin.Context) {
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	projects, err := h.questionService.GetProjects(c.Request.Context(), userID)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, projects)
}

// GetQuestions 获取题目列表
// @Summary 获取题目列表
// @Description 获取项目下所有题目的ID数组（顺序或乱序），只返回ID，不返回完整信息
// @Tags 刷题
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param project_id query int true "项目ID"
// @Param random query bool false "是否乱序" default(false)
// @Success 200 {object} utils.Response{data=response.QuestionListResponse}
// @Failure 400 {object} utils.Response
// @Router /api/v0/questions/list [get]
func (h *QuestionHandler) GetQuestions(c *gin.Context) {
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	var req request.GetQuestionRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}

	c.Set("log_project_id", req.ProjectID)
	result, err := h.questionService.GetQuestions(c.Request.Context(), userID, &req)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, result)
}

// GetQuestionByID 获取题目详情
// @Summary 获取题目详情
// @Description 根据题目ID获取题目的完整信息（包含答案、选项、子题等）
// @Tags 刷题
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param id path int true "题目ID"
// @Success 200 {object} utils.Response{data=response.QuestionResponse}
// @Failure 400 {object} utils.Response
// @Failure 404 {object} utils.Response
// @Router /api/v0/questions/:id [get]
func (h *QuestionHandler) GetQuestionByID(c *gin.Context) {
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	var req struct {
		ID uint `uri:"id" binding:"required"`
	}
	if err := c.ShouldBindUri(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}

	c.Set("log_question_id", req.ID)
	question, err := h.questionService.GetQuestionByID(c.Request.Context(), userID, req.ID)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	c.Set("log_project_id", question.ProjectID)
	helper.SuccessResponse(c, question)
}

// RecordStudy 记录学习
// @Summary 记录学习
// @Description 记录用户学习某题（仅记录次数）
// @Tags 刷题
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param body body request.RecordStudyRequest true "学习记录"
// @Success 200 {object} utils.Response
// @Failure 400 {object} utils.Response
// @Router /api/v0/questions/study [post]
func (h *QuestionHandler) RecordStudy(c *gin.Context) {
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	var req request.RecordStudyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}

	c.Set("log_question_id", req.QuestionID)
	projectID, err := h.questionService.RecordStudy(c.Request.Context(), userID, &req, c.GetString(constant.IdempotencyKeyCtx))
	c.Set("log_project_id", projectID)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, nil)
}

// SubmitPractice 提交做题
// @Summary 提交做题
// @Description 记录用户做题（仅记录次数）
// @Tags 刷题
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param body body request.SubmitPracticeRequest true "做题记录"
// @Success 200 {object} utils.Response
// @Failure 400 {object} utils.Response
// @Router /api/v0/questions/practice [post]
func (h *QuestionHandler) SubmitPractice(c *gin.Context) {
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	var req request.SubmitPracticeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}

	c.Set("log_question_id", req.QuestionID)
	projectID, err := h.questionService.SubmitPractice(c.Request.Context(), userID, &req, c.GetString(constant.IdempotencyKeyCtx))
	c.Set("log_project_id", projectID)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, nil)
}
