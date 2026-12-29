package handlers

import (
	"strconv"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"

	json "github.com/bytedance/sonic"
	"github.com/gin-gonic/gin"
)

type CourseTableHandler struct {
	courseTableService *services.CourseTableService
}

func NewCourseTableHandler(courseTableService *services.CourseTableService) *CourseTableHandler {
	return &CourseTableHandler{
		courseTableService: courseTableService,
	}
}

// GetCourseTable 获取课程表
// @Summary 获取用户课程表
// @Description 根据当前用户ID和学期获取课程表数据，支持版本检测以减少不必要的数据传输
// @Tags 课程表
// @Accept json
// @Produce json
// @Param semester query string true "学期"
// @Param last_modified query int false "客户端上次获取数据的时间戳"
// @Success 200 {object} helper.Response{data=response.CourseTableResponse} "返回课程表数据，has_changes字段标识是否有数据变化"
// @Failure 400 {object} helper.Response
// @Failure 401 {object} helper.Response
// @Router /api/v0/coursetable [get]
func (h *CourseTableHandler) GetCourseTable(c *gin.Context) {
	// 从上下文中获取用户ID（通过认证中间件设置）
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	var req request.GetCourseTableRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}

	result, err := h.courseTableService.GetUserCourseTableWithVersion(c, userID, req.Semester, req.LastModified)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	if req.LastModified != nil {
		c.Set(constant.LogFieldCacheHit, !result.HasChanges)
	}
	// 统一返回200状态码，通过has_changes字段标识数据变化
	helper.SuccessResponse(c, result)
}

// SearchClasses 搜索班级
// @Summary 模糊搜索班级
// @Description 根据关键字模糊搜索班级列表
// @Tags 课程表
// @Accept json
// @Produce json
// @Param keyword query string true "搜索关键字"
// @Param page query int false "页码" default(1)
// @Param size query int false "每页数量" default(10)
// @Success 200 {object} helper.Response{data=response.SearchClassResponse}
// @Failure 400 {object} helper.Response
// @Router /api/v0/coursetable/search [get]
func (h *CourseTableHandler) SearchClasses(c *gin.Context) {
	var req request.SearchClassRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}

	// 设置默认值
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.Size <= 0 {
		req.Size = 10
	}

	result, err := h.courseTableService.SearchClasses(c, req.Keyword, req.Page, req.Size)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	c.Set(constant.LogFieldResultCount, result.Total)
	helper.SuccessResponse(c, result)
}

// UpdateUserClass 更新用户班级
// @Summary 更新用户班级
// @Description 更新当前用户的班级信息
// @Tags 课程表
// @Accept json
// @Produce json
// @Param body body request.UpdateUserClassRequest true "更新班级请求"
// @Success 200 {object} helper.Response
// @Failure 400 {object} helper.Response
// @Failure 401 {object} helper.Response
// @Router /api/v0/coursetable/class [put]
func (h *CourseTableHandler) UpdateUserClass(c *gin.Context) {
	// 从上下文中获取用户ID（通过认证中间件设置）
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	var req request.UpdateUserClassRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}

	err := h.courseTableService.UpdateUserClass(c, userID, req.ClassID)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, "班级信息更新成功")
}

// EditCourseCell 编辑用户个人课表中的单个格子
// @Summary 编辑用户个人课表中的单个格子
// @Description 前端发送 index 与 value，将该格子替换进完整课表JSON
// @Tags 课程表
// @Accept json
// @Produce json
// @Param body body request.EditCourseCellRequest true "编辑格子请求"
// @Success 200 {object} helper.Response
// @Failure 400 {object} helper.Response
// @Failure 401 {object} helper.Response
// @Router /api/v0/coursetable [put]
func (h *CourseTableHandler) EditCourseCell(c *gin.Context) {
	// 从上下文中获取用户ID（通过认证中间件设置）
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	var req request.EditCourseCellRequest
	// 检查 index 是否为 1-35 之间的字符串
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}

	indexInt, err := strconv.Atoi(req.Index)
	if err != nil || indexInt < 1 || indexInt > 35 {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}

	// 将任意值编码为 JSON 原样传入服务层
	bytesValue, err := json.Marshal(req.Value)
	if err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}

	if err := h.courseTableService.EditUserCourseCell(c, userID, req.Semester, req.Index, bytesValue); err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, "编辑成功")
}

// GetBindCount 获取当前用户的课表绑定次数
// @Summary 获取课表已绑定次数
// @Description 返回当前用户更换班级的已使用次数和不限次数权限
// @Tags 课程表
// @Produce json
// @Success 200 {object} helper.Response{data=response.BindCountResponse}
// @Failure 401 {object} helper.Response
// @Router /api/v0/coursetable/bind-count [get]
func (h *CourseTableHandler) GetBindCount(c *gin.Context) {
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	count, err := h.courseTableService.GetUserBindCount(c.Request.Context(), userID)
	if err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, response.BindCountResponse{
		BindCount: count,
		Unlimited: h.courseTableService.CanBindUnlimited(c),
	})
}

func (h *CourseTableHandler) RecordBindLimitContact(c *gin.Context) {
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}
	if !h.courseTableService.CanBindUnlimited(c) {
		if err := h.courseTableService.RecordBindLimitContact(c.Request.Context(), userID); err != nil {
			helper.HandleError(c, err)
			return
		}
	}
	helper.SuccessResponse(c, nil)
}

// ResetSchedule 重置用户个人课表
// @Summary 重置个人课表
// @Description 删除当前用户在指定学期的个人编辑课表数据，恢复为班级默认课表
// @Tags 课程表
// @Accept json
// @Produce json
// @Param semester query string true "学期"
// @Success 200 {object} helper.Response
// @Failure 400 {object} helper.Response
// @Failure 401 {object} helper.Response
// @Router /api/v0/coursetable/schedule [delete]
func (h *CourseTableHandler) ResetSchedule(c *gin.Context) {
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}

	semester := c.Query("semester")
	if semester == "" {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}

	if err := h.courseTableService.ResetUserSchedule(c, userID, semester); err != nil {
		helper.HandleError(c, err)
		return
	}

	helper.SuccessResponse(c, "个人课表重置成功")
}

// ResetUserBindCountToOne 管理员重置用户绑定次数为1
// @Summary 管理员重置用户绑定次数为1
// @Description 仅管理员可用，将指定用户的绑定次数置为1
// @Tags 课程表-管理员
// @Accept json
// @Produce json
// @Param id path int true "用户ID"
// @Success 200 {object} helper.Response
// @Failure 400 {object} helper.Response
// @Failure 401 {object} helper.Response
// @Router /api/v0/admin/users/{id}/bind-count/reset [post]
func (h *CourseTableHandler) ResetUserBindCountToOne(c *gin.Context) {
	idStr := c.Param("id")
	uid, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil || uid == 0 {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}

	if err := h.courseTableService.ResetUserBindCountToOne(c, uint(uid)); err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, "重置成功")
}
