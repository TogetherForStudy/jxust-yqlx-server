package handlers

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"

	json "github.com/bytedance/sonic"
	"github.com/mark3labs/mcp-go/mcp"
)

func (th *mcpToolHandlers) handleAdminReviews(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionReviewManage); err != nil {
		return nil, err
	}
	var params AdminReviewsParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	switch params.Action {
	case "list":
		page, size := pageOrDefault(params.Page, params.Size, 10)
		var status models.TeacherReviewStatus
		if params.Status != nil {
			status = models.TeacherReviewStatus(*params.Status)
		}
		reviews, total, err := th.reviewService.GetReviews(ctx, page, size, params.TeacherName, status)
		if err != nil {
			return nil, fmt.Errorf("获取评价列表失败: %w", err)
		}
		return mcpJSON(map[string]any{"data": reviews, "total": total, "page": page, "size": size})
	case "approve":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供评价ID")
		}
		if err := th.reviewService.ApproveReview(ctx, params.ID, params.AdminNote); err != nil {
			return nil, fmt.Errorf("审核通过失败: %w", err)
		}
		return mcpMessage("已通过")
	case "reject":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供评价ID")
		}
		if err := th.reviewService.RejectReview(ctx, params.ID, params.AdminNote); err != nil {
			return nil, fmt.Errorf("驳回失败: %w", err)
		}
		return mcpMessage("已驳回")
	case "delete":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供评价ID")
		}
		if err := th.reviewService.DeleteReview(ctx, params.ID); err != nil {
			return nil, fmt.Errorf("删除评价失败: %w", err)
		}
		return mcpMessage("删除成功")
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleAdminCourseTables(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionCourseTableManage); err != nil {
		return nil, err
	}
	var params AdminCourseTablesParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	switch params.Action {
	case "list":
		page, size := pageOrDefault(params.Page, params.PageSize, 10)
		items, total, err := th.courseTableService.ListAdminCourseTables(ctx, &request.AdminListCourseTablesRequest{
			ClassID: params.ClassID, Semester: params.Semester, Keyword: params.Keyword, Page: page, PageSize: size,
		})
		if err != nil {
			return nil, fmt.Errorf("获取课表列表失败: %w", err)
		}
		return mcpJSON(map[string]any{"data": items, "total": total, "page": page, "page_size": size})
	case "get":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供课表ID")
		}
		item, err := th.courseTableService.GetAdminCourseTableByID(ctx, params.ID)
		if err != nil {
			return nil, fmt.Errorf("获取课表失败: %w", err)
		}
		return mcpJSON(item)
	case "create":
		data, err := json.Marshal(params.CourseData)
		if err != nil {
			return nil, fmt.Errorf("课表数据无效: %w", err)
		}
		item, err := th.courseTableService.CreateAdminCourseTable(ctx, &request.AdminCreateCourseTableRequest{
			ClassID: params.ClassID, Semester: params.Semester, CourseData: data,
		})
		if err != nil {
			return nil, fmt.Errorf("创建课表失败: %w", err)
		}
		return mcpJSON(item)
	case "update":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供课表ID")
		}
		updateReq := request.AdminUpdateCourseTableRequest{}
		if params.ClassID != "" {
			updateReq.ClassID = &params.ClassID
		}
		if params.Semester != "" {
			updateReq.Semester = &params.Semester
		}
		if params.CourseData != nil {
			data, err := json.Marshal(params.CourseData)
			if err != nil {
				return nil, fmt.Errorf("课表数据无效: %w", err)
			}
			updateReq.CourseData = data
		}
		item, err := th.courseTableService.UpdateAdminCourseTable(ctx, params.ID, &updateReq)
		if err != nil {
			return nil, fmt.Errorf("更新课表失败: %w", err)
		}
		return mcpJSON(item)
	case "delete":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供课表ID")
		}
		if err := th.courseTableService.DeleteAdminCourseTable(ctx, params.ID); err != nil {
			return nil, fmt.Errorf("删除课表失败: %w", err)
		}
		return mcpMessage("删除成功")
	case "resetBindCount":
		if params.UserID == 0 {
			return nil, fmt.Errorf("请提供目标用户ID")
		}
		if err := th.courseTableService.ResetUserBindCount(ctx, params.UserID); err != nil {
			return nil, fmt.Errorf("重置绑定次数失败: %w", err)
		}
		return mcpMessage("已重置")
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleAdminHeroes(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionHeroManage); err != nil {
		return nil, err
	}
	var params AdminHeroesParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	switch params.Action {
	case "create":
		if params.Name == "" {
			return nil, fmt.Errorf("请提供名称")
		}
		hero, err := th.heroService.Create(ctx, params.Name, derefInt(params.Sort), derefBool(params.IsShow, true))
		if err != nil {
			return nil, fmt.Errorf("创建失败: %w", err)
		}
		return mcpJSON(hero)
	case "update":
		if params.ID == 0 || params.Name == "" {
			return nil, fmt.Errorf("请提供ID和名称")
		}
		if err := th.heroService.Update(ctx, params.ID, params.Name, params.Sort, params.IsShow); err != nil {
			return nil, fmt.Errorf("更新失败: %w", err)
		}
		return mcpMessage("更新成功")
	case "delete":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供ID")
		}
		if err := th.heroService.Delete(ctx, params.ID); err != nil {
			return nil, fmt.Errorf("删除失败: %w", err)
		}
		return mcpMessage("删除成功")
	case "search":
		page, size := pageOrDefault(params.Page, params.Size, 10)
		heroes, total, err := th.heroService.SearchHeroes(ctx, params.Query, params.IsShow, page, size)
		if err != nil {
			return nil, fmt.Errorf("搜索失败: %w", err)
		}
		return mcpJSON(map[string]any{"data": heroes, "total": total, "page": page, "size": size})
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleAdminConfig(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionConfigManage); err != nil {
		return nil, err
	}
	var params AdminConfigParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	switch params.Action {
	case "get":
		if params.Key == "" {
			return nil, fmt.Errorf("请提供配置键")
		}
		item, err := th.configService.GetByKey(ctx, params.Key)
		if err != nil {
			return nil, fmt.Errorf("获取配置失败: %w", err)
		}
		return mcpJSON(item)
	case "create":
		if params.Key == "" || params.Value == "" {
			return nil, fmt.Errorf("请提供配置键和值")
		}
		item, err := th.configService.Create(ctx, params.Key, params.Value, params.ValueType, "")
		if err != nil {
			return nil, fmt.Errorf("创建配置失败: %w", err)
		}
		return mcpJSON(item)
	case "update":
		if params.Key == "" || params.Value == "" {
			return nil, fmt.Errorf("请提供配置键和值")
		}
		if err := th.configService.Update(ctx, params.Key, params.Value, params.ValueType, params.Description); err != nil {
			return nil, fmt.Errorf("更新配置失败: %w", err)
		}
		return mcpMessage("更新成功")
	case "delete":
		if params.Key == "" {
			return nil, fmt.Errorf("请提供配置键")
		}
		if err := th.configService.Delete(ctx, params.Key); err != nil {
			return nil, fmt.Errorf("删除配置失败: %w", err)
		}
		return mcpMessage("删除成功")
	case "search":
		page, size := pageOrDefault(params.Page, params.Size, 10)
		items, total, err := th.configService.SearchConfigs(ctx, params.Query, page, size)
		if err != nil {
			return nil, fmt.Errorf("搜索配置失败: %w", err)
		}
		return mcpJSON(map[string]any{"data": items, "total": total, "page": page, "size": size})
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleAdminFailRates(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionFailRateManage); err != nil {
		return nil, err
	}
	var params AdminFailRatesParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	switch params.Action {
	case "list":
		page, size := pageOrDefault(params.Page, params.PageSize, 10)
		items, total, err := th.failRateService.ListAdminFailRates(ctx, &request.AdminListFailRatesRequest{
			Keyword: params.Keyword, Department: params.Department, Semester: params.Semester, Page: page, PageSize: size,
		})
		if err != nil {
			return nil, fmt.Errorf("获取挂科率列表失败: %w", err)
		}
		return mcpJSON(map[string]any{"data": items, "total": total, "page": page, "page_size": size})
	case "get":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供ID")
		}
		item, err := th.failRateService.GetAdminFailRateByID(ctx, params.ID)
		if err != nil {
			return nil, fmt.Errorf("获取挂科率失败: %w", err)
		}
		return mcpJSON(item)
	case "create":
		if params.CourseName == "" || params.Department == "" || params.Semester == "" || params.FailRate == nil {
			return nil, fmt.Errorf("请提供课程名、学院、学期和挂科率")
		}
		item, err := th.failRateService.CreateAdminFailRate(ctx, &request.AdminCreateFailRateRequest{
			CourseName: params.CourseName, Department: params.Department, Semester: params.Semester, FailRate: *params.FailRate,
		})
		if err != nil {
			return nil, fmt.Errorf("创建挂科率失败: %w", err)
		}
		return mcpJSON(item)
	case "update":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供ID")
		}
		updateReq := request.AdminUpdateFailRateRequest{FailRate: params.FailRate}
		if params.CourseName != "" {
			updateReq.CourseName = &params.CourseName
		}
		if params.Department != "" {
			updateReq.Department = &params.Department
		}
		if params.Semester != "" {
			updateReq.Semester = &params.Semester
		}
		item, err := th.failRateService.UpdateAdminFailRate(ctx, params.ID, &updateReq)
		if err != nil {
			return nil, fmt.Errorf("更新挂科率失败: %w", err)
		}
		return mcpJSON(item)
	case "delete":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供ID")
		}
		if err := th.failRateService.DeleteAdminFailRate(ctx, params.ID); err != nil {
			return nil, fmt.Errorf("删除挂科率失败: %w", err)
		}
		return mcpMessage("删除成功")
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleAdminNotifications(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var params AdminNotificationsParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	perm, err := notificationAdminPermission(params.Action)
	if err != nil {
		return nil, err
	}
	if err := th.requirePermission(ctx, perm); err != nil {
		return nil, err
	}
	userID := getUserFromContext(ctx)

	switch params.Action {
	case "list":
		page, size := pageOrDefault(params.Page, params.Size, 20)
		result, err := th.notificationService.GetAdminNotifications(ctx, &request.GetNotificationsRequest{
			Page: page, Size: size, Categories: params.Categories, Status: params.Status, Keyword: params.Keyword,
		})
		if err != nil {
			return nil, fmt.Errorf("获取通知列表失败: %w", err)
		}
		return mcpJSON(result)
	case "get":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供通知ID")
		}
		result, err := th.notificationService.GetNotificationAdminByID(ctx, params.ID)
		if err != nil {
			return nil, fmt.Errorf("获取通知详情失败: %w", err)
		}
		th.signNotificationContent(result)
		return mcpJSON(result)
	case "create":
		if params.Title == "" || params.Content == "" || len(params.Categories) == 0 {
			return nil, fmt.Errorf("请提供标题、内容和分类")
		}
		result, err := th.notificationService.CreateNotification(ctx, userID, &request.CreateNotificationRequest{
			Title: params.Title, Content: params.Content, Categories: params.Categories,
		})
		if err != nil {
			return nil, fmt.Errorf("创建通知失败: %w", err)
		}
		return mcpJSON(result)
	case "update":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供通知ID")
		}
		updateReq := request.UpdateNotificationRequest{}
		if params.Title != "" {
			updateReq.Title = &params.Title
		}
		if params.Content != "" {
			updateReq.Content = &params.Content
		}
		if len(params.Categories) > 0 {
			updateReq.Categories = &params.Categories
		}
		result, err := th.notificationService.UpdateNotification(ctx, params.ID, userID, &updateReq)
		if err != nil {
			return nil, fmt.Errorf("更新通知失败: %w", err)
		}
		return mcpJSON(result)
	case "delete":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供通知ID")
		}
		if err := th.notificationService.DeleteNotification(ctx, params.ID, userID); err != nil {
			return nil, fmt.Errorf("删除通知失败: %w", err)
		}
		return mcpMessage("删除成功")
	case "publish":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供通知ID")
		}
		if err := th.notificationService.PublishNotification(ctx, params.ID, userID); err != nil {
			return nil, fmt.Errorf("发布通知失败: %w", err)
		}
		return mcpMessage("发布成功")
	case "publishAdmin":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供通知ID")
		}
		if err := th.notificationService.PublishNotificationAdmin(ctx, params.ID, userID); err != nil {
			return nil, fmt.Errorf("直发通知失败: %w", err)
		}
		return mcpMessage("发布成功")
	case "approve":
		if params.ID == 0 || (params.Approve != 1 && params.Approve != 2) {
			return nil, fmt.Errorf("请提供通知ID和审核状态(1同意 2拒绝)")
		}
		if err := th.notificationService.ApproveNotification(ctx, params.ID, userID, &request.ApproveNotificationRequest{
			Status: request.NotificationApprovalStatusRequest(params.Approve), Note: params.Note,
		}); err != nil {
			return nil, fmt.Errorf("审核通知失败: %w", err)
		}
		return mcpMessage("审核完成")
	case "schedule":
		if params.ID == 0 || params.Title == "" || len(params.TimeSlots) == 0 {
			return nil, fmt.Errorf("请提供通知ID、日程名称和时间段")
		}
		if err := th.notificationService.ConvertToSchedule(ctx, params.ID, &request.ConvertToScheduleRequest{
			Title: params.Title, Description: params.Description, TimeSlots: params.TimeSlots,
		}); err != nil {
			return nil, fmt.Errorf("转换日程失败: %w", err)
		}
		return mcpMessage("转换成功")
	case "pin":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供通知ID")
		}
		if err := th.notificationService.PinNotification(ctx, params.ID); err != nil {
			return nil, fmt.Errorf("置顶失败: %w", err)
		}
		return mcpMessage("置顶成功")
	case "unpin":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供通知ID")
		}
		if err := th.notificationService.UnpinNotification(ctx, params.ID); err != nil {
			return nil, fmt.Errorf("取消置顶失败: %w", err)
		}
		return mcpMessage("取消置顶成功")
	case "stats":
		result, err := th.notificationService.GetNotificationStats(ctx)
		if err != nil {
			return nil, fmt.Errorf("获取通知统计失败: %w", err)
		}
		return mcpJSON(result)
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func notificationAdminPermission(action string) (string, error) {
	switch action {
	case "list", "get", "stats":
		return constant.PermissionNotificationGetAdmin, nil
	case "create":
		return constant.PermissionNotificationCreate, nil
	case "update":
		return constant.PermissionNotificationUpdate, nil
	case "delete":
		return constant.PermissionNotificationDelete, nil
	case "publish":
		return constant.PermissionNotificationPublish, nil
	case "publishAdmin":
		return constant.PermissionNotificationPublishAdmin, nil
	case "approve":
		return constant.PermissionNotificationApprove, nil
	case "schedule":
		return constant.PermissionNotificationSchedule, nil
	case "pin", "unpin":
		return constant.PermissionNotificationPin, nil
	default:
		return "", fmt.Errorf("不支持的操作: %s", action)
	}
}

func (th *mcpToolHandlers) handleAdminNotificationCategories(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionNotificationCategoryManage); err != nil {
		return nil, err
	}
	var params AdminNotificationCategoriesParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	switch params.Action {
	case "create":
		if params.Name == "" {
			return nil, fmt.Errorf("请提供分类名称")
		}
		item, err := th.notificationService.CreateCategory(ctx, &request.CreateCategoryRequest{
			Name: params.Name, Sort: derefInt(params.Sort), IsActive: derefBool(params.IsActive, true),
		})
		if err != nil {
			return nil, fmt.Errorf("创建分类失败: %w", err)
		}
		return mcpJSON(item)
	case "update":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供分类ID")
		}
		item, err := th.notificationService.UpdateCategory(ctx, params.ID, &request.UpdateCategoryRequest{
			Name: strPtr(params.Name), Sort: params.Sort, IsActive: params.IsActive,
		})
		if err != nil {
			return nil, fmt.Errorf("更新分类失败: %w", err)
		}
		return mcpJSON(item)
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleAdminQuestionProjects(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionQuestionProjectManage); err != nil {
		return nil, err
	}
	var params AdminQuestionProjectsParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	switch params.Action {
	case "list":
		page, size := pageOrDefault(params.Page, params.PageSize, 10)
		items, total, err := th.questionService.ListAdminQuestionProjects(ctx, &request.AdminListQuestionProjectsRequest{
			Keyword: params.Keyword, IsActive: params.IsActive, Page: page, PageSize: size,
		})
		if err != nil {
			return nil, fmt.Errorf("获取项目列表失败: %w", err)
		}
		return mcpJSON(map[string]any{"data": items, "total": total, "page": page, "page_size": size})
	case "get":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供项目ID")
		}
		item, err := th.questionService.GetAdminQuestionProjectByID(ctx, params.ID)
		if err != nil {
			return nil, fmt.Errorf("获取项目失败: %w", err)
		}
		return mcpJSON(item)
	case "create":
		if params.Name == "" {
			return nil, fmt.Errorf("请提供项目名称")
		}
		item, err := th.questionService.CreateAdminQuestionProject(ctx, &request.AdminCreateQuestionProjectRequest{
			Name: params.Name, Description: params.Description, Version: derefInt(params.Version), Sort: derefInt(params.Sort), IsActive: params.IsActive,
		})
		if err != nil {
			return nil, fmt.Errorf("创建项目失败: %w", err)
		}
		return mcpJSON(item)
	case "update":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供项目ID")
		}
		item, err := th.questionService.UpdateAdminQuestionProject(ctx, params.ID, &request.AdminUpdateQuestionProjectRequest{
			Name: strPtr(params.Name), Description: strPtr(params.Description), Version: params.Version, Sort: params.Sort, IsActive: params.IsActive,
		})
		if err != nil {
			return nil, fmt.Errorf("更新项目失败: %w", err)
		}
		return mcpJSON(item)
	case "delete":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供项目ID")
		}
		if err := th.questionService.DeleteAdminQuestionProject(ctx, params.ID); err != nil {
			return nil, fmt.Errorf("删除项目失败: %w", err)
		}
		return mcpMessage("删除成功")
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleAdminQuestions(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionQuestionManage); err != nil {
		return nil, err
	}
	var params AdminQuestionsParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	switch params.Action {
	case "list":
		page, size := pageOrDefault(params.Page, params.PageSize, 10)
		items, total, err := th.questionService.ListAdminQuestions(ctx, &request.AdminListQuestionsRequest{
			ProjectID: params.ProjectID, Keyword: params.Keyword, IsActive: params.IsActive, ParentID: params.ParentID, Type: params.Type, Page: page, PageSize: size,
		})
		if err != nil {
			return nil, fmt.Errorf("获取题目列表失败: %w", err)
		}
		return mcpJSON(map[string]any{"data": items, "total": total, "page": page, "page_size": size})
	case "get":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供题目ID")
		}
		item, err := th.questionService.GetAdminQuestionByID(ctx, params.ID)
		if err != nil {
			return nil, fmt.Errorf("获取题目失败: %w", err)
		}
		stripAdminQuestionContent(item)
		return mcpJSON(item)
	case "create":
		if params.ProjectID == 0 || params.Title == "" {
			return nil, fmt.Errorf("请提供项目ID和题干")
		}
		questionType := int8(constant.QuestionTypeChoice)
		if params.Type != nil {
			questionType = *params.Type
		}
		item, err := th.questionService.CreateAdminQuestion(ctx, &request.AdminCreateQuestionRequest{
			ProjectID: params.ProjectID, ParentID: params.ParentID, Type: &questionType,
			Title: params.Title, Options: params.Options, Answer: params.Answer, Sort: derefInt(params.Sort), IsActive: params.IsActive,
		})
		if err != nil {
			return nil, fmt.Errorf("创建题目失败: %w", err)
		}
		stripAdminQuestionContent(item)
		return mcpJSON(item)
	case "update":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供题目ID")
		}
		updateReq := request.AdminUpdateQuestionRequest{ParentID: params.ParentID, Type: params.Type, Sort: params.Sort, IsActive: params.IsActive}
		if params.ProjectID != 0 {
			updateReq.ProjectID = &params.ProjectID
		}
		if params.Title != "" {
			updateReq.Title = &params.Title
		}
		if params.Options != nil {
			updateReq.Options = &params.Options
		}
		if params.Answer != "" {
			updateReq.Answer = &params.Answer
		}
		item, err := th.questionService.UpdateAdminQuestion(ctx, params.ID, &updateReq)
		if err != nil {
			return nil, fmt.Errorf("更新题目失败: %w", err)
		}
		stripAdminQuestionContent(item)
		return mcpJSON(item)
	case "delete":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供题目ID")
		}
		if err := th.questionService.DeleteAdminQuestion(ctx, params.ID); err != nil {
			return nil, fmt.Errorf("删除题目失败: %w", err)
		}
		return mcpMessage("删除成功")
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func stripAdminQuestionContent(item *response.AdminQuestionResponse) {
	if item == nil {
		return
	}
	item.Content = nil
	for i := range item.SubQuestions {
		stripAdminQuestionContent(&item.SubQuestions[i])
	}
}

func (th *mcpToolHandlers) handleAdminMeals(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionMealManage); err != nil {
		return nil, err
	}
	var params AdminMealsParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	if th.mealService == nil {
		return nil, fmt.Errorf("今天吃什么服务不可用")
	}
	availability := request.MealAvailability{
		LunchAvailable:  params.LunchAvailable,
		DinnerAvailable: params.DinnerAvailable,
		SupperAvailable: params.SupperAvailable,
	}
	switch params.Action {
	case "list":
		page, size := pageOrDefault(params.Page, params.PageSize, 20)
		if size > 100 {
			size = 100
		}
		rows, total, err := th.mealService.List(ctx, request.ListMealsRequest{
			MealPageRequest:  request.MealPageRequest{Page: page, Size: size},
			Campus:           params.Campus,
			Query:            params.Query,
			Enabled:          params.Enabled,
			MealAvailability: availability,
		})
		if err != nil {
			return nil, fmt.Errorf("获取菜品列表失败: %w", err)
		}
		return mcpJSON(map[string]any{"data": rows, "total": total, "page": page, "size": size})
	case "create":
		if !isValidMealCampus(params.Campus) {
			return nil, fmt.Errorf("请提供有效校区: 三江东园/三江西园/红旗校区/南昌校区")
		}
		if params.Name == "" {
			return nil, fmt.Errorf("请提供菜品名称")
		}
		meal, err := th.mealService.Create(ctx, request.CreateMealRequest{
			Campus:           params.Campus,
			Name:             params.Name,
			Location:         params.Location,
			Tip:              params.Tip,
			MealAvailability: availability,
		})
		if err != nil {
			return nil, fmt.Errorf("新增菜品失败: %w", err)
		}
		return mcpJSON(meal)
	case "setStatus":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供菜品ID")
		}
		if params.Enabled == nil && availability == (request.MealAvailability{}) {
			return nil, fmt.Errorf("请提供上架状态或至少一个餐段的供应状态")
		}
		if err := th.mealService.SetStatus(ctx, params.ID, request.SetMealStatusRequest{
			Enabled:          params.Enabled,
			MealAvailability: availability,
		}); err != nil {
			return nil, fmt.Errorf("更新菜品状态失败: %w", err)
		}
		return mcpMessage("状态已更新")
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleAdminStats(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionStatisticManage); err != nil {
		return nil, err
	}
	var params AdminStatsParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	switch params.Action {
	case "online":
		count, err := th.statService.GetSystemOnlineCount(ctx)
		if err != nil {
			return nil, fmt.Errorf("获取在线人数失败: %w", err)
		}
		return mcpJSON(map[string]any{"online": count})
	case "projects":
		items, err := th.statService.GetAllProjectsOnlineCount(ctx)
		if err != nil {
			return nil, fmt.Errorf("获取项目在线人数失败: %w", err)
		}
		return mcpJSON(items)
	case "countdowns":
		page, size := pageOrDefault(params.Page, params.PageSize, 10)
		items, total, err := th.statService.GetCountdownCountsByUser(ctx, page, size)
		if err != nil {
			return nil, fmt.Errorf("获取倒数日统计失败: %w", err)
		}
		return mcpJSON(map[string]any{"data": items, "total": total, "page": page, "page_size": size})
	case "studyTasks":
		page, size := pageOrDefault(params.Page, params.PageSize, 10)
		items, total, err := th.statService.GetStudyTaskCountsByUser(ctx, page, size)
		if err != nil {
			return nil, fmt.Errorf("获取学习任务统计失败: %w", err)
		}
		return mcpJSON(map[string]any{"data": items, "total": total, "page": page, "page_size": size})
	case "gpaBackups":
		page, size := pageOrDefault(params.Page, params.PageSize, 10)
		items, total, err := th.statService.GetGPABackupCountsByUser(ctx, page, size)
		if err != nil {
			return nil, fmt.Errorf("获取绩点备份统计失败: %w", err)
		}
		return mcpJSON(map[string]any{"data": items, "total": total, "page": page, "page_size": size})
	case "meals":
		stats, err := th.statService.GetMealStats(ctx)
		if err != nil {
			return nil, fmt.Errorf("获取今天吃什么统计失败: %w", err)
		}
		return mcpJSON(stats)
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleAdminFeatures(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionFeatureManage); err != nil {
		return nil, err
	}
	var params AdminFeaturesParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	switch params.Action {
	case "list":
		features, err := th.featureService.ListFeatures(ctx)
		if err != nil {
			return nil, fmt.Errorf("获取功能列表失败: %w", err)
		}
		return mcpJSON(features)
	case "get":
		if params.Key == "" {
			return nil, fmt.Errorf("请提供功能标识")
		}
		feature, err := th.featureService.GetFeature(ctx, params.Key)
		if err != nil {
			return nil, fmt.Errorf("获取功能失败: %w", err)
		}
		return mcpJSON(feature)
	case "create":
		if params.Key == "" || params.FeatureName == "" {
			return nil, fmt.Errorf("请提供功能标识和名称")
		}
		feature := &models.Feature{
			FeatureKey: params.Key, FeatureName: params.FeatureName, Description: params.Description, IsEnabled: derefBool(params.IsEnabled, true),
		}
		if err := th.featureService.CreateFeature(ctx, feature); err != nil {
			return nil, fmt.Errorf("创建功能失败: %w", err)
		}
		return mcpJSON(feature)
	case "update":
		if params.Key == "" {
			return nil, fmt.Errorf("请提供功能标识")
		}
		updates := map[string]any{}
		if params.FeatureName != "" {
			updates["feature_name"] = params.FeatureName
		}
		if params.Description != "" {
			updates["description"] = params.Description
		}
		if params.IsEnabled != nil {
			updates["is_enabled"] = *params.IsEnabled
		}
		if len(updates) == 0 {
			return nil, fmt.Errorf("至少提供一个需要更新的字段")
		}
		if err := th.featureService.UpdateFeature(ctx, params.Key, updates); err != nil {
			return nil, fmt.Errorf("更新功能失败: %w", err)
		}
		return mcpMessage("更新成功")
	case "delete":
		if params.Key == "" {
			return nil, fmt.Errorf("请提供功能标识")
		}
		if err := th.featureService.DeleteFeature(ctx, params.Key); err != nil {
			return nil, fmt.Errorf("删除功能失败: %w", err)
		}
		return mcpMessage("删除成功")
	case "whitelist":
		if params.Key == "" {
			return nil, fmt.Errorf("请提供功能标识")
		}
		userIDs, err := th.featureService.GetUserIDsByFeature(ctx, params.Key)
		if err != nil {
			return nil, fmt.Errorf("获取白名单失败: %w", err)
		}
		var users []models.User
		if len(userIDs) > 0 {
			if err := th.featureService.DB().WithContext(ctx).Find(&users, userIDs).Error; err != nil {
				return nil, fmt.Errorf("查询白名单用户失败: %w", err)
			}
		}
		result := make([]map[string]any, 0, len(users))
		for _, u := range users {
			result = append(result, map[string]any{
				"user_id":    u.ID,
				"student_id": u.StudentID,
				"real_name":  u.RealName,
			})
		}
		return mcpJSON(map[string]any{"data": result, "total": len(result)})
	case "grant":
		if params.Key == "" {
			return nil, fmt.Errorf("请提供功能标识")
		}
		if params.UserID != 0 {
			if err := th.featureService.GrantFeatureToUser(ctx, params.UserID, params.Key); err != nil {
				return nil, fmt.Errorf("授权失败: %w", err)
			}
		} else if len(params.UserIDs) > 0 {
			if err := th.featureService.BatchGrantFeatureToUsers(ctx, params.UserIDs, params.Key); err != nil {
				return nil, fmt.Errorf("批量授权失败: %w", err)
			}
		} else {
			return nil, fmt.Errorf("请提供 user_id 或 user_ids")
		}
		return mcpMessage("授权成功")
	case "revoke":
		if params.Key == "" || params.UserID == 0 {
			return nil, fmt.Errorf("请提供功能标识和用户ID")
		}
		if err := th.featureService.RevokeFeatureFromUser(ctx, params.UserID, params.Key); err != nil {
			return nil, fmt.Errorf("撤销失败: %w", err)
		}
		return mcpMessage("撤销成功")
	case "grantRole":
		if params.Key == "" || params.RoleID == 0 {
			return nil, fmt.Errorf("请提供功能标识和角色ID")
		}
		if err := th.featureService.GrantRoleToFeature(ctx, params.Key, params.RoleID); err != nil {
			return nil, fmt.Errorf("添加授权角色失败: %w", err)
		}
		return mcpMessage("添加成功")
	case "revokeRole":
		if params.Key == "" || params.RoleID == 0 {
			return nil, fmt.Errorf("请提供功能标识和角色ID")
		}
		if err := th.featureService.RevokeRoleFromFeature(ctx, params.Key, params.RoleID); err != nil {
			return nil, fmt.Errorf("移除授权角色失败: %w", err)
		}
		return mcpMessage("移除成功")
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleAdminOrganizations(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionOrganizationManage); err != nil {
		return nil, err
	}
	var params AdminOrganizationsParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	switch params.Action {
	case "list":
		page, size := pageOrDefault(params.Page, params.PageSize, 10)
		items, total, err := th.organizationService.ListOrganizations(ctx, &request.ListOrganizationsRequest{
			Query: params.Query, Page: page, PageSize: size,
		})
		if err != nil {
			return nil, fmt.Errorf("获取组织列表失败: %w", err)
		}
		return mcpJSON(map[string]any{"data": items, "total": total, "page": page, "page_size": size})
	case "get":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供组织ID")
		}
		item, err := th.organizationService.GetOrganizationByID(ctx, params.ID)
		if err != nil {
			return nil, fmt.Errorf("获取组织失败: %w", err)
		}
		return mcpJSON(item)
	case "create":
		if params.Name == "" || params.OrganizationType == "" || params.Affiliation == "" || params.Campus == "" {
			return nil, fmt.Errorf("请提供完整的组织信息")
		}
		item, err := th.organizationService.CreateOrganization(ctx, &request.CreateOrganizationRequest{
			Name: params.Name, OrganizationType: params.OrganizationType, Affiliation: params.Affiliation,
			Campus: params.Campus, Introduction: params.Introduction, Contact: params.Contact,
		})
		if err != nil {
			return nil, fmt.Errorf("创建组织失败: %w", err)
		}
		return mcpJSON(item)
	case "update":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供组织ID")
		}
		item, err := th.organizationService.UpdateOrganization(ctx, params.ID, &request.UpdateOrganizationRequest{
			Name: strPtr(params.Name), OrganizationType: strPtr(params.OrganizationType), Affiliation: strPtr(params.Affiliation),
			Campus: strPtr(params.Campus), Introduction: strPtr(params.Introduction), Contact: strPtr(params.Contact),
		})
		if err != nil {
			return nil, fmt.Errorf("更新组织失败: %w", err)
		}
		return mcpJSON(item)
	case "delete":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供组织ID")
		}
		if err := th.organizationService.DeleteOrganization(ctx, params.ID); err != nil {
			return nil, fmt.Errorf("删除组织失败: %w", err)
		}
		return mcpMessage("删除成功")
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleAdminUsers(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionUserManage); err != nil {
		return nil, err
	}
	var params AdminUsersParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	operatorID := getUserFromContext(ctx)
	if params.UserID == 0 {
		return nil, fmt.Errorf("请提供目标用户ID")
	}
	switch params.Action {
	case "detail":
		detail, err := th.authService.GetUserAuthDetail(ctx, params.UserID)
		if err != nil {
			return nil, fmt.Errorf("获取用户详情失败: %w", err)
		}
		return mcpJSON(detail)
	case "features":
		features, err := th.featureService.GetUserFeatures(ctx, params.UserID)
		if err != nil {
			return nil, fmt.Errorf("获取用户功能失败: %w", err)
		}
		return mcpJSON(map[string]any{"features": features})
	case "kick":
		deleted, err := th.authService.KickUser(ctx, operatorID, params.UserID)
		if err != nil {
			return nil, fmt.Errorf("踢下线失败: %w", err)
		}
		return mcpJSON(map[string]any{"message": "已下线", "deleted_session_count": deleted})
	case "ban":
		deleted, err := th.authService.BanUser(ctx, operatorID, params.UserID, params.DurationSeconds, params.Reason)
		if err != nil {
			return nil, fmt.Errorf("封禁失败: %w", err)
		}
		return mcpJSON(map[string]any{"message": "已封禁", "deleted_session_count": deleted})
	case "unban":
		if err := th.authService.UnbanUser(ctx, operatorID, params.UserID); err != nil {
			return nil, fmt.Errorf("解封失败: %w", err)
		}
		return mcpMessage("已解封")
	case "setLogin":
		if params.Phone == "" || params.Password == "" {
			return nil, fmt.Errorf("请提供手机号和密码")
		}
		if err := th.authService.SetAdminLoginCredentials(ctx, operatorID, params.UserID, params.Phone, params.Password); err != nil {
			return nil, fmt.Errorf("设置登录凭据失败: %w", err)
		}
		return mcpMessage("设置成功")
	case "logoutSession":
		if params.SID == "" {
			return nil, fmt.Errorf("请提供会话ID")
		}
		if err := th.authService.Logout(ctx, params.UserID, params.SID); err != nil {
			return nil, fmt.Errorf("退出会话失败: %w", err)
		}
		return mcpMessage("已退出该会话")
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleAdminRBAC(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionUserManage); err != nil {
		return nil, err
	}
	var params AdminRBACParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	switch params.Action {
	case "listRoles":
		roles, err := th.rbacService.ListRoles(ctx)
		if err != nil {
			return nil, fmt.Errorf("获取角色列表失败: %w", err)
		}
		return mcpJSON(roles)
	case "listPermissions":
		perms, err := th.rbacService.ListPermissions(ctx)
		if err != nil {
			return nil, fmt.Errorf("获取权限列表失败: %w", err)
		}
		return mcpJSON(perms)
	case "listRolesWithPermissions":
		roles, rolePermMap, err := th.rbacService.GetRolesWithPermissions(ctx)
		if err != nil {
			return nil, fmt.Errorf("获取角色权限失败: %w", err)
		}
		return mcpJSON(map[string]any{"roles": roles, "role_permissions": rolePermMap})
	case "createRole":
		if params.RoleTag == "" || params.Name == "" {
			return nil, fmt.Errorf("请提供角色标识和名称")
		}
		role := &models.Role{RoleTag: params.RoleTag, Name: params.Name, Description: params.Description}
		if err := th.rbacService.CreateRole(ctx, role); err != nil {
			return nil, fmt.Errorf("创建角色失败: %w", err)
		}
		return mcpJSON(role)
	case "updateRole":
		if params.ID == 0 || params.Name == "" {
			return nil, fmt.Errorf("请提供角色ID和名称")
		}
		updates := map[string]any{"name": params.Name}
		if params.Description != "" {
			updates["description"] = params.Description
		}
		if err := th.rbacService.UpdateRole(ctx, params.ID, updates); err != nil {
			return nil, fmt.Errorf("更新角色失败: %w", err)
		}
		return mcpMessage("更新成功")
	case "createPermission":
		if params.PermissionTag == "" || params.Name == "" {
			return nil, fmt.Errorf("请提供权限标识和名称")
		}
		perm := &models.Permission{PermissionTag: params.PermissionTag, Name: params.Name, Description: params.Description}
		if err := th.rbacService.CreatePermission(ctx, perm); err != nil {
			return nil, fmt.Errorf("创建权限失败: %w", err)
		}
		return mcpJSON(perm)
	case "updateRolePermissions":
		if params.ID == 0 || params.PermissionIDs == nil {
			return nil, fmt.Errorf("请提供角色ID和权限ID列表")
		}
		if err := th.rbacService.UpdateRolePermissions(ctx, params.ID, params.PermissionIDs); err != nil {
			return nil, fmt.Errorf("更新角色权限失败: %w", err)
		}
		return mcpMessage("更新成功")
	case "updateUserRoles":
		if params.UserID == 0 || params.RoleIDs == nil {
			return nil, fmt.Errorf("请提供用户ID和角色ID列表")
		}
		if err := th.rbacService.UpdateUserRoles(ctx, params.UserID, params.RoleIDs); err != nil {
			return nil, fmt.Errorf("更新用户角色失败: %w", err)
		}
		return mcpMessage("更新成功")
	case "getUserPermissions":
		if params.UserID == 0 {
			return nil, fmt.Errorf("请提供用户ID")
		}
		perms, err := th.rbacService.GetUserPermissions(ctx, params.UserID)
		if err != nil {
			return nil, fmt.Errorf("获取用户权限失败: %w", err)
		}
		return mcpJSON(map[string]any{"permissions": perms})
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleAdminMaterials(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionMaterialManage); err != nil {
		return nil, err
	}
	var params AdminMaterialsParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	if params.MD5 == "" {
		return nil, fmt.Errorf("请提供资料 MD5")
	}
	switch params.Action {
	case "delete":
		if err := th.materialService.DeleteMaterial(ctx, params.MD5); err != nil {
			return nil, fmt.Errorf("删除资料失败: %w", err)
		}
		return mcpMessage("删除成功")
	case "updateDesc":
		if err := th.materialService.UpdateMaterialDesc(ctx, params.MD5, &request.MaterialDescUpdateRequest{
			Tags: params.Tags, Description: params.Description, ExternalLink: params.ExternalLink, IsRecommended: params.IsRecommended,
		}); err != nil {
			return nil, fmt.Errorf("更新资料描述失败: %w", err)
		}
		return mcpMessage("更新成功")
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleAdminPoints(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionPointManage); err != nil {
		return nil, err
	}
	var params AdminPointsParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	switch params.Action {
	case "grant":
		if params.UserID == 0 || params.Description == "" {
			return nil, fmt.Errorf("请提供用户ID和描述")
		}
		if err := th.pointsService.GrantPoints(ctx, params.UserID, params.Points, params.Description); err != nil {
			return nil, fmt.Errorf("赋予积分失败: %w", err)
		}
		return mcpMessage("操作成功")
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleAdminContributions(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionContributionManage); err != nil {
		return nil, err
	}
	var params AdminContributionsParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	reviewerID := getUserFromContext(ctx)
	switch params.Action {
	case "review":
		if params.ID == 0 || (params.Status != 2 && params.Status != 3) {
			return nil, fmt.Errorf("请提供投稿ID和审核结果(2采纳 3拒绝)")
		}
		if err := th.contributionService.ReviewContribution(ctx, params.ID, reviewerID, &request.ReviewContributionRequest{
			Status: params.Status, ReviewNote: params.ReviewNote, Points: params.Points,
			Title: params.Title, Content: params.Content, Categories: params.Categories,
		}); err != nil {
			return nil, fmt.Errorf("审核投稿失败: %w", err)
		}
		return mcpMessage("审核完成")
	case "stats":
		result, err := th.contributionService.GetAdminContributionStats(ctx)
		if err != nil {
			return nil, fmt.Errorf("获取投稿统计失败: %w", err)
		}
		return mcpJSON(result)
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleAdminImages(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionImageUpload); err != nil {
		return nil, err
	}
	var params AdminImagesParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	switch params.Action {
	case "list":
		page, size := pageOrDefault(params.Page, params.Size, 20)
		items, total, err := th.imageService.List(ctx, params.Query, page, size)
		if err != nil {
			return nil, fmt.Errorf("获取图片列表失败: %w", err)
		}
		return mcpJSON(map[string]any{"data": items, "total": total, "page": page, "size": size})
	case "get":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供图片ID")
		}
		item, err := th.imageService.Get(ctx, params.ID)
		if err != nil {
			return nil, fmt.Errorf("获取图片失败: %w", err)
		}
		return mcpJSON(item)
	case "update":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供图片ID")
		}
		item, err := th.imageService.Update(ctx, params.ID, params.Note, params.OriginalName)
		if err != nil {
			return nil, fmt.Errorf("更新图片失败: %w", err)
		}
		return mcpJSON(item)
	case "delete":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供图片ID")
		}
		if err := th.imageService.Delete(ctx, params.ID); err != nil {
			return nil, fmt.Errorf("删除图片失败: %w", err)
		}
		return mcpMessage("删除成功")
	case "uploadFromBase64":
		uploaderID := getUserFromContext(ctx)
		if uploaderID == 0 {
			return nil, fmt.Errorf("用户未认证")
		}
		if params.Base64 == "" {
			return nil, fmt.Errorf("请提供 base64 图片内容")
		}
		payload, err := base64.StdEncoding.DecodeString(strings.TrimSpace(params.Base64))
		if err != nil {
			return nil, fmt.Errorf("base64 解码失败: %w", err)
		}
		if int64(len(payload)) > th.imageService.MaxBytes() {
			return nil, fmt.Errorf("图片超过大小限制 %d 字节", th.imageService.MaxBytes())
		}
		note := ""
		if params.Note != nil {
			note = *params.Note
		}
		item, err := th.imageService.Save(ctx, bytes.NewReader(payload), params.FileName, note, uploaderID)
		if err != nil {
			return nil, fmt.Errorf("上传图片失败: %w", err)
		}
		return mcpJSON(item)
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleAdminStore(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionS3Manage); err != nil {
		return nil, err
	}
	var params AdminStoreParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	switch params.Action {
	case "list":
		items, err := th.s3Service.ListObjects(ctx)
		if err != nil {
			return nil, fmt.Errorf("获取对象列表失败: %w", err)
		}
		return mcpJSON(items)
	case "expired":
		items, err := th.s3Service.ListExpiredObjects(ctx)
		if err != nil {
			return nil, fmt.Errorf("获取过期对象失败: %w", err)
		}
		return mcpJSON(items)
	case "delete":
		if params.ResourceID == "" {
			return nil, fmt.Errorf("请提供资源ID")
		}
		if err := th.s3Service.DeleteObject(ctx, params.ResourceID); err != nil {
			return nil, fmt.Errorf("删除对象失败: %w", err)
		}
		return mcpMessage("删除成功")
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func derefInt(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}

func derefBool(v *bool, def bool) bool {
	if v == nil {
		return def
	}
	return *v
}
