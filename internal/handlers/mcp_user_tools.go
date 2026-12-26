package handlers

import (
	"context"
	"fmt"
	"strings"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"

	"github.com/bytedance/sonic"
	"github.com/mark3labs/mcp-go/mcp"
	"gorm.io/datatypes"
)

func (th *mcpToolHandlers) handleListHeroes(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	heroes, err := th.heroService.ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("获取英雄榜失败: %w", err)
	}
	return mcpJSON(heroes)
}

func (th *mcpToolHandlers) handleNotifications(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionNotificationGet); err != nil {
		return nil, err
	}
	var params NotificationsParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	switch params.Action {
	case "list":
		page, size := pageOrDefault(params.Page, params.Size, 20)
		result, err := th.notificationService.GetNotifications(ctx, &request.GetNotificationsRequest{
			Page: page, Size: size, Categories: params.Categories, Keyword: params.Keyword,
		})
		if err != nil {
			return nil, fmt.Errorf("获取通知列表失败: %w", err)
		}
		return mcpJSON(result)
	case "get":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供通知ID")
		}
		result, err := th.notificationService.GetNotificationByID(ctx, params.ID)
		if err != nil {
			return nil, fmt.Errorf("获取通知详情失败: %w", err)
		}
		th.signNotificationContent(result)
		return mcpJSON(result)
	case "categories":
		result, err := th.notificationService.GetCategories(ctx)
		if err != nil {
			return nil, fmt.Errorf("获取通知分类失败: %w", err)
		}
		return mcpJSON(result)
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleUserProfile(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var params UserProfileParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	userID, err := th.requireUser(ctx)
	if err != nil {
		return nil, err
	}
	switch params.Action {
	case "get":
		if err := th.requirePermission(ctx, constant.PermissionUserGet); err != nil {
			return nil, err
		}
		user, err := th.authService.GetUserByID(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("获取用户信息失败: %w", err)
		}
		return mcpJSON(map[string]any{"id": user.ID, "nickname": user.Nickname, "real_name": user.RealName, "college": user.College, "major": user.Major, "class_id": user.ClassID})
	case "update":
		if err := th.requirePermission(ctx, constant.PermissionUserUpdate); err != nil {
			return nil, err
		}
		updates := map[string]any{}
		if params.Nickname != "" {
			updates["nickname"] = params.Nickname
		}
		if params.RealName != "" {
			updates["real_name"] = params.RealName
		}
		if params.College != "" {
			updates["college"] = params.College
		}
		if params.Major != "" {
			updates["major"] = params.Major
		}
		if params.ClassID != "" {
			updates["class_id"] = params.ClassID
		}
		if err := th.authService.UpdateUserProfile(ctx, userID, updates); err != nil {
			return nil, fmt.Errorf("更新用户信息失败: %w", err)
		}
		return mcpMessage("更新成功")
	case "loginDays":
		if err := th.requirePermission(ctx, constant.PermissionUserGet); err != nil {
			return nil, err
		}
		if th.userActivityService == nil {
			return nil, fmt.Errorf("用户活跃服务不可用")
		}
		days, err := th.userActivityService.GetUserLoginDays(ctx, userID, 100)
		if err != nil {
			return nil, fmt.Errorf("查询登录天数失败: %w", err)
		}
		return mcpJSON(map[string]any{"past_days": 100, "login_days": days})
	case "features":
		if err := th.requirePermission(ctx, constant.PermissionUserGet); err != nil {
			return nil, err
		}
		if th.featureService == nil {
			return nil, fmt.Errorf("功能服务不可用")
		}
		features, err := th.featureService.GetUserFeatures(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("获取用户功能失败: %w", err)
		}
		return mcpJSON(map[string]any{"features": features})
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleTeacherReview(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var params TeacherReviewParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	userID := getUserFromContext(ctx)
	switch params.Action {
	case "create":
		if err := th.requirePermission(ctx, constant.PermissionReviewCreate); err != nil {
			return nil, err
		}
		if userID == 0 {
			return nil, fmt.Errorf("用户未认证")
		}
		if params.TeacherName == "" || params.Campus == "" || params.CourseName == "" || params.Content == "" || params.Attitude == 0 {
			return nil, fmt.Errorf("请提供完整的评价信息")
		}
		if err := th.reviewService.CreateReview(ctx, userID, &request.CreateReviewRequest{
			TeacherName: params.TeacherName, Campus: params.Campus, CourseName: params.CourseName, Content: params.Content, Attitude: models.TeacherAttitude(params.Attitude),
		}); err != nil {
			return nil, fmt.Errorf("创建评价失败: %w", err)
		}
		return mcpMessage("评价提交成功，等待审核")
	case "get":
		if params.TeacherName == "" {
			return nil, fmt.Errorf("请提供教师姓名")
		}
		page, size := pageOrDefault(params.Page, params.Size, 10)
		reviews, total, err := th.reviewService.GetReviewsByTeacher(ctx, params.TeacherName, page, size)
		if err != nil {
			return nil, fmt.Errorf("获取评价失败: %w", err)
		}
		return mcpJSON(map[string]any{"data": reviews, "total": total, "page": page, "size": size})
	case "mine":
		if err := th.requirePermission(ctx, constant.PermissionReviewGetSelf); err != nil {
			return nil, err
		}
		if userID == 0 {
			return nil, fmt.Errorf("用户未认证")
		}
		page, size := pageOrDefault(params.Page, params.Size, 10)
		reviews, total, err := th.reviewService.GetUserReviews(ctx, userID, page, size)
		if err != nil {
			return nil, fmt.Errorf("获取我的评价失败: %w", err)
		}
		return mcpJSON(map[string]any{"data": reviews, "total": total, "page": page, "size": size})
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleGetCourseTable(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var params GetCourseTableParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	return th.courseTableGet(ctx, params.Semester)
}

func (th *mcpToolHandlers) handleEditCourseCell(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var params EditCourseCellParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	return th.courseTableEdit(ctx, params.Semester, params.Index, params.Value)
}

func (th *mcpToolHandlers) handleCourseTable(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var params CourseTableParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	userID, err := th.requireUser(ctx)
	if err != nil {
		return nil, err
	}
	switch params.Action {
	case "get":
		return th.courseTableGet(ctx, params.Semester)
	case "edit":
		return th.courseTableEdit(ctx, params.Semester, params.Index, params.Value)
	case "search":
		if err := th.requirePermission(ctx, constant.PermissionCourseTableClassSearch); err != nil {
			return nil, err
		}
		if params.Keyword == "" {
			return nil, fmt.Errorf("请提供搜索关键字")
		}
		page, size := pageOrDefault(params.Page, params.Size, 10)
		result, err := th.courseTableService.SearchClasses(ctx, params.Keyword, page, size)
		if err != nil {
			return nil, fmt.Errorf("搜索班级失败: %w", err)
		}
		return mcpJSON(result)
	case "bindCount":
		if err := th.requirePermission(ctx, constant.PermissionCourseTableGet); err != nil {
			return nil, err
		}
		count, err := th.courseTableService.GetUserBindCount(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("获取绑定次数失败: %w", err)
		}
		return mcpJSON(map[string]any{"bind_count": count})
	case "updateClass":
		if err := th.requirePermission(ctx, constant.PermissionCourseTableClassUpdate); err != nil {
			return nil, err
		}
		if params.ClassID == "" {
			return nil, fmt.Errorf("请提供班级ID")
		}
		if err := th.courseTableService.UpdateUserClass(ctx, userID, params.ClassID); err != nil {
			return nil, fmt.Errorf("更新班级失败: %w", err)
		}
		return mcpMessage("班级已更新")
	case "reset":
		if err := th.requirePermission(ctx, constant.PermissionCourseTableUpdate); err != nil {
			return nil, err
		}
		if params.Semester == "" {
			return nil, fmt.Errorf("请提供学期")
		}
		if err := th.courseTableService.ResetUserSchedule(ctx, userID, params.Semester); err != nil {
			return nil, fmt.Errorf("重置课表失败: %w", err)
		}
		return mcpMessage("课表已重置")
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) courseTableGet(ctx context.Context, semester string) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionCourseTableGet); err != nil {
		return nil, err
	}
	userID, err := th.requireUser(ctx)
	if err != nil {
		return nil, err
	}
	if semester == "" {
		return nil, fmt.Errorf("请提供学期")
	}
	result, err := th.courseTableService.GetUserCourseTable(ctx, userID, semester)
	if err != nil {
		return nil, fmt.Errorf("获取课程表失败: %w", err)
	}
	return mcpJSON(result)
}

func (th *mcpToolHandlers) courseTableEdit(ctx context.Context, semester, index string, value any) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionCourseTableUpdate); err != nil {
		return nil, err
	}
	userID, err := th.requireUser(ctx)
	if err != nil {
		return nil, err
	}
	valueBytes, err := sonic.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("无效的格子数据: %w", err)
	}
	if err := th.courseTableService.EditUserCourseCell(ctx, userID, semester, index, datatypes.JSON(valueBytes)); err != nil {
		return nil, fmt.Errorf("编辑课程表失败: %w", err)
	}
	return mcpMessage("编辑成功")
}

func (th *mcpToolHandlers) handleQueryFailRate(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionFailRate); err != nil {
		return nil, err
	}
	var params QueryFailRateParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	keyword := strings.TrimSpace(params.Keyword)
	if keyword == "" {
		list, err := th.failRateService.Rand(ctx, 10)
		if err != nil {
			return nil, fmt.Errorf("查询挂科率失败: %w", err)
		}
		return mcpJSON(map[string]any{"data": list})
	}
	page, size := pageOrDefault(params.Page, params.Size, services.FailRateDefaultPageSize)
	if size > services.FailRateMaxPageSize {
		size = services.FailRateMaxPageSize
	}
	list, total, err := th.failRateService.Search(ctx, keyword, page, size)
	if err != nil {
		return nil, fmt.Errorf("查询挂科率失败: %w", err)
	}
	return mcpJSON(map[string]any{"data": list, "total": total, "page": page, "size": size})
}

func (th *mcpToolHandlers) handleCountdown(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionCountdown); err != nil {
		return nil, err
	}
	var params CountdownParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	userID, err := th.requireUser(ctx)
	if err != nil {
		return nil, err
	}
	switch params.Action {
	case "create":
		if params.Title == "" || params.TargetDate == "" {
			return nil, fmt.Errorf("请提供标题和目标日期")
		}
		result, err := th.countdownService.CreateCountdown(ctx, userID, &request.CreateCountdownRequest{Title: params.Title, Description: params.Description, TargetDate: params.TargetDate})
		if err != nil {
			return nil, fmt.Errorf("创建倒数日失败: %w", err)
		}
		return mcpJSON(result)
	case "list":
		result, err := th.countdownService.GetCountdowns(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("获取倒数日列表失败: %w", err)
		}
		return mcpJSON(result)
	case "get":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供倒数日ID")
		}
		result, err := th.countdownService.GetCountdownByID(ctx, params.ID, userID)
		if err != nil {
			return nil, fmt.Errorf("获取倒数日详情失败: %w", err)
		}
		return mcpJSON(result)
	case "update":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供倒数日ID")
		}
		var titlePtr, descPtr, datePtr *string
		if params.Title != "" {
			titlePtr = &params.Title
		}
		if params.Description != "" {
			descPtr = &params.Description
		}
		if params.TargetDate != "" {
			datePtr = &params.TargetDate
		}
		result, err := th.countdownService.UpdateCountdown(ctx, params.ID, userID, &request.UpdateCountdownRequest{Title: titlePtr, Description: descPtr, TargetDate: datePtr})
		if err != nil {
			return nil, fmt.Errorf("更新倒数日失败: %w", err)
		}
		return mcpJSON(result)
	case "delete":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供倒数日ID")
		}
		if err := th.countdownService.DeleteCountdown(ctx, params.ID, userID); err != nil {
			return nil, fmt.Errorf("删除倒数日失败: %w", err)
		}
		return mcpMessage("删除成功")
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func isValidMealCampus(campus string) bool {
	switch campus {
	case "三江东园", "三江西园", "红旗校区", "南昌校区":
		return true
	default:
		return false
	}
}

func (th *mcpToolHandlers) handleMeal(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var params MealParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	userID, err := th.requireUser(ctx)
	if err != nil {
		return nil, err
	}
	if th.mealService == nil {
		return nil, fmt.Errorf("今天吃什么服务不可用")
	}
	switch params.Action {
	case "current":
		status, err := th.mealService.Current(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("获取当前抽签结果失败: %w", err)
		}
		return mcpJSON(status)
	case "draw":
		if !isValidMealCampus(params.Campus) {
			return nil, fmt.Errorf("请提供有效校区: 三江东园/三江西园/红旗校区/南昌校区")
		}
		status, err := th.mealService.Draw(ctx, userID, request.DrawMealRequest{
			Campus:     params.Campus,
			PreviousID: params.PreviousID,
		})
		if err != nil {
			return nil, fmt.Errorf("抽签失败: %w", err)
		}
		return mcpJSON(status)
	case "history":
		page, size := pageOrDefault(params.Page, params.Size, 20)
		if size > 100 {
			size = 100
		}
		rows, total, err := th.mealService.History(ctx, userID, utils.GetPagination(page, size))
		if err != nil {
			return nil, fmt.Errorf("获取历史记录失败: %w", err)
		}
		return mcpJSON(map[string]any{"data": rows, "total": total, "page": page, "size": size})
	case "rate":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供抽签记录ID")
		}
		if params.Rating == nil {
			return nil, fmt.Errorf("请提供评分(-1/0/1)")
		}
		if *params.Rating < -1 || *params.Rating > 1 {
			return nil, fmt.Errorf("评分仅支持 -1/0/1")
		}
		if err := th.mealService.Rate(ctx, userID, params.ID, *params.Rating); err != nil {
			return nil, fmt.Errorf("评分失败: %w", err)
		}
		return mcpMessage("评分成功")
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleStudyTask(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionStudyTask); err != nil {
		return nil, err
	}
	var params StudyTaskParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	userID, err := th.requireUser(ctx)
	if err != nil {
		return nil, err
	}
	switch params.Action {
	case "create":
		if params.Title == "" {
			return nil, fmt.Errorf("请提供任务标题")
		}
		priority := uint8(2)
		if params.Priority != nil {
			priority = *params.Priority
		}
		result, err := th.studyTaskService.CreateStudyTask(ctx, userID, &request.CreateStudyTaskRequest{Title: params.Title, Description: params.Description, DueDate: params.DueDate, Priority: priority})
		if err != nil {
			return nil, fmt.Errorf("创建学习任务失败: %w", err)
		}
		return mcpJSON(result)
	case "list":
		page, size := pageOrDefault(params.Page, params.Size, 20)
		result, err := th.studyTaskService.GetStudyTasks(ctx, userID, &request.GetStudyTasksRequest{Page: page, Size: size, Status: params.Status, Priority: params.Priority})
		if err != nil {
			return nil, fmt.Errorf("获取学习任务列表失败: %w", err)
		}
		return mcpJSON(result)
	case "get":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供任务ID")
		}
		result, err := th.studyTaskService.GetStudyTaskByID(ctx, params.ID, userID)
		if err != nil {
			return nil, fmt.Errorf("获取学习任务详情失败: %w", err)
		}
		return mcpJSON(result)
	case "update":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供任务ID")
		}
		var titlePtr, descPtr, datePtr *string
		if params.Title != "" {
			titlePtr = &params.Title
		}
		if params.Description != "" {
			descPtr = &params.Description
		}
		if params.DueDate != "" {
			datePtr = &params.DueDate
		}
		result, err := th.studyTaskService.UpdateStudyTask(ctx, params.ID, userID, &request.UpdateStudyTaskRequest{Title: titlePtr, Description: descPtr, DueDate: datePtr, Priority: params.Priority, Status: params.Status})
		if err != nil {
			return nil, fmt.Errorf("更新学习任务失败: %w", err)
		}
		return mcpJSON(result)
	case "delete":
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供任务ID")
		}
		if err := th.studyTaskService.DeleteStudyTask(ctx, params.ID, userID); err != nil {
			return nil, fmt.Errorf("删除学习任务失败: %w", err)
		}
		return mcpMessage("删除成功")
	case "stats":
		result, err := th.studyTaskService.GetStudyTaskStats(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("获取学习任务统计失败: %w", err)
		}
		return mcpJSON(result)
	case "completed":
		page, size := pageOrDefault(params.Page, params.Size, 20)
		result, err := th.studyTaskService.GetCompletedTasks(ctx, userID, page, size)
		if err != nil {
			return nil, fmt.Errorf("获取已完成任务失败: %w", err)
		}
		return mcpJSON(result)
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleEmptyClassrooms(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionScheduleEmptyClassroom); err != nil {
		return nil, err
	}
	var params EmptyClassroomsParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	result, err := th.scheduleService.EmptyClassrooms(ctx, request.EmptyClassroomRequest{
		Semester: params.Semester, Week: params.Week, Slot: params.Slot, Campus: params.Campus, Building: params.Building,
	})
	if err != nil {
		return nil, fmt.Errorf("查询空教室失败: %w", err)
	}
	return mcpJSON(result)
}

func (th *mcpToolHandlers) handleTeacherLocations(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionScheduleTeacherLocation); err != nil {
		return nil, err
	}
	var params TeacherLocationsParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	if params.Teacher == "" {
		return nil, fmt.Errorf("请提供教师姓名")
	}
	result, err := th.scheduleService.TeacherLocations(ctx, request.TeacherLocationRequest{
		Semester: params.Semester, Teacher: params.Teacher, Week: params.Week, Slot: params.Slot, Page: params.Page, Size: params.Size,
	})
	if err != nil {
		return nil, fmt.Errorf("查询教师行踪失败: %w", err)
	}
	return mcpJSON(result)
}

func (th *mcpToolHandlers) handleAuditCourses(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionScheduleAuditCourse); err != nil {
		return nil, err
	}
	var params AuditCoursesParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	if params.Keyword == "" {
		return nil, fmt.Errorf("请提供课程关键词")
	}
	result, err := th.scheduleService.AuditCourses(ctx, request.AuditCourseRequest{
		Semester: params.Semester, Keyword: params.Keyword, Week: params.Week, Slot: params.Slot, Campus: params.Campus, Building: params.Building, Page: params.Page, Size: params.Size,
	})
	if err != nil {
		return nil, fmt.Errorf("查询蹭课失败: %w", err)
	}
	return mcpJSON(result)
}

func (th *mcpToolHandlers) handleSuggestTeachers(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionScheduleTeacherLocation); err != nil {
		return nil, err
	}
	var params ScheduleSuggestParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	result, err := th.scheduleService.SuggestTeachers(ctx, request.ScheduleSuggestRequest{Semester: params.Semester, Keyword: params.Keyword, Size: params.Size})
	if err != nil {
		return nil, fmt.Errorf("教师联想失败: %w", err)
	}
	return mcpJSON(result)
}

func (th *mcpToolHandlers) handleSuggestCourses(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionScheduleAuditCourse); err != nil {
		return nil, err
	}
	var params ScheduleSuggestParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	result, err := th.scheduleService.SuggestCourses(ctx, request.ScheduleSuggestRequest{Semester: params.Semester, Keyword: params.Keyword, Size: params.Size})
	if err != nil {
		return nil, fmt.Errorf("课程联想失败: %w", err)
	}
	return mcpJSON(result)
}

func (th *mcpToolHandlers) handleScheduleMeta(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requireAnyPermission(ctx, constant.PermissionScheduleEmptyClassroom, constant.PermissionScheduleTeacherLocation, constant.PermissionScheduleAuditCourse); err != nil {
		return nil, err
	}
	var params ScheduleMetaParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	result, err := th.scheduleService.Meta(ctx, params.Semester)
	if err != nil {
		return nil, fmt.Errorf("获取课表元数据失败: %w", err)
	}
	return mcpJSON(result)
}

func (th *mcpToolHandlers) handleMaterials(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var params MaterialsParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	userID := getUserFromContext(ctx)
	switch params.Action {
	case "list":
		if err := th.requirePermission(ctx, constant.PermissionMaterialGet); err != nil {
			return nil, err
		}
		page, size := pageOrDefault(params.Page, params.PageSize, 20)
		sortBy := params.SortBy
		if sortBy == "" {
			sortBy = "hotness"
		}
		list, total, err := th.materialService.GetMaterialList(ctx, &request.MaterialListRequest{CategoryID: params.CategoryID, Page: page, PageSize: size, SortBy: sortBy})
		if err != nil {
			return nil, fmt.Errorf("获取资料列表失败: %w", err)
		}
		return mcpJSON(map[string]any{"data": list, "total": total, "page": page, "page_size": size})
	case "top":
		if err := th.requirePermission(ctx, constant.PermissionMaterialGet); err != nil {
			return nil, err
		}
		limit := params.Limit
		if limit <= 0 {
			limit = 10
		}
		list, err := th.materialService.GetTopMaterials(ctx, &request.TopMaterialsRequest{Limit: limit, Type: params.Type})
		if err != nil {
			return nil, fmt.Errorf("获取热门资料失败: %w", err)
		}
		return mcpJSON(list)
	case "hotWords":
		if err := th.requirePermission(ctx, constant.PermissionMaterialGet); err != nil {
			return nil, err
		}
		limit := params.Limit
		if limit <= 0 {
			limit = 10
		}
		list, err := th.materialService.GetHotWords(ctx, limit)
		if err != nil {
			return nil, fmt.Errorf("获取热词失败: %w", err)
		}
		return mcpJSON(list)
	case "search":
		if err := th.requirePermission(ctx, constant.PermissionMaterialGet); err != nil {
			return nil, err
		}
		if params.Keywords == "" {
			return nil, fmt.Errorf("请提供搜索关键词")
		}
		page, size := pageOrDefault(params.Page, params.PageSize, 20)
		result, err := th.materialService.SearchMaterials(ctx, &request.MaterialSearchRequest{Keywords: params.Keywords, Page: page, PageSize: size})
		if err != nil {
			return nil, fmt.Errorf("搜索资料失败: %w", err)
		}
		if userID != 0 {
			_ = th.materialService.CreateMaterialLog(ctx, userID, &request.MaterialLogCreateRequest{Type: 1, Keywords: params.Keywords})
		}
		return mcpJSON(result)
	case "detail":
		if err := th.requirePermission(ctx, constant.PermissionMaterialGet); err != nil {
			return nil, err
		}
		if params.MD5 == "" {
			return nil, fmt.Errorf("请提供资料 MD5")
		}
		var userIDPtr *uint
		if userID != 0 {
			userIDPtr = &userID
		}
		result, err := th.materialService.GetMaterialByMD5(ctx, params.MD5, userIDPtr)
		if err != nil {
			return nil, fmt.Errorf("获取资料详情失败: %w", err)
		}
		if userID != 0 {
			_ = th.materialService.CreateMaterialLog(ctx, userID, &request.MaterialLogCreateRequest{Type: 2, MaterialMD5: params.MD5})
		}
		return mcpJSON(result)
	case "rate":
		if err := th.requirePermission(ctx, constant.PermissionMaterialRate); err != nil {
			return nil, err
		}
		if userID == 0 {
			return nil, fmt.Errorf("用户未认证")
		}
		if params.MD5 == "" || params.Rating < 1 || params.Rating > 5 {
			return nil, fmt.Errorf("请提供资料 MD5 和 1-5 评分")
		}
		if err := th.materialService.RateMaterial(ctx, userID, params.MD5, params.Rating); err != nil {
			return nil, fmt.Errorf("评分失败: %w", err)
		}
		return mcpMessage("评分成功")
	case "categories":
		if err := th.requirePermission(ctx, constant.PermissionMaterialCategoryGet); err != nil {
			return nil, err
		}
		result, err := th.materialService.GetCategoriesByParent(ctx, params.ParentID)
		if err != nil {
			return nil, fmt.Errorf("获取资料分类失败: %w", err)
		}
		return mcpJSON(result)
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleOrganizations(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionOrganizationGet); err != nil {
		return nil, err
	}
	var params OrganizationsParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	switch params.Action {
	case "list":
		page, size := pageOrDefault(params.Page, params.PageSize, 10)
		items, total, err := th.organizationService.ListOrganizations(ctx, &request.ListOrganizationsRequest{
			Query: params.Query, OrganizationType: params.OrganizationType, Affiliation: params.Affiliation, Campus: params.Campus, Page: page, PageSize: size,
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
			return nil, fmt.Errorf("获取组织详情失败: %w", err)
		}
		return mcpJSON(item)
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleDictionaryWord(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionDictionary); err != nil {
		return nil, err
	}
	word, err := th.dictionaryService.GetRandomWord(ctx)
	if err != nil {
		return nil, fmt.Errorf("获取随机词条失败: %w", err)
	}
	return mcpJSON(word)
}

func (th *mcpToolHandlers) handlePoints(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := th.requirePermission(ctx, constant.PermissionPointGet); err != nil {
		return nil, err
	}
	var params PointsParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	userID, err := th.requireUser(ctx)
	if err != nil {
		return nil, err
	}
	switch params.Action {
	case "get":
		result, err := th.pointsService.GetUserPoints(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("获取积分失败: %w", err)
		}
		return mcpJSON(result)
	case "transactions":
		page, size := pageOrDefault(params.Page, params.Size, 20)
		result, err := th.pointsService.GetPointsTransactions(ctx, userID, &request.GetPointsTransactionsRequest{Page: page, Size: size, Type: params.Type, Source: params.Source})
		if err != nil {
			return nil, fmt.Errorf("获取积分流水失败: %w", err)
		}
		return mcpJSON(result)
	case "stats":
		result, err := th.pointsService.GetUserPointsStats(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("获取积分统计失败: %w", err)
		}
		return mcpJSON(result)
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleGPABackup(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var params GPABackupParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	userID, err := th.requireUser(ctx)
	if err != nil {
		return nil, err
	}
	switch params.Action {
	case "list":
		if err := th.requirePermission(ctx, constant.PermissionUserGet); err != nil {
			return nil, err
		}
		result, err := th.gpaService.ListBackups(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("获取绩点备份失败: %w", err)
		}
		return mcpJSON(result)
	case "get":
		if err := th.requirePermission(ctx, constant.PermissionUserGet); err != nil {
			return nil, err
		}
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供备份ID")
		}
		result, err := th.gpaService.GetBackupByID(ctx, userID, params.ID)
		if err != nil {
			return nil, fmt.Errorf("获取绩点备份详情失败: %w", err)
		}
		return mcpJSON(result)
	case "create":
		if err := th.requirePermission(ctx, constant.PermissionUserUpdate); err != nil {
			return nil, err
		}
		if params.Title == "" {
			return nil, fmt.Errorf("请提供备份标题")
		}
		dataMap, _ := params.Data.(map[string]any)
		if dataMap == nil {
			return nil, fmt.Errorf("请提供有效的绩点 JSON 数据")
		}
		now := utils.FormatDateTime(utils.GetLocalTime())
		dataMap["create"] = now
		dataMap["update"] = now
		body, err := sonic.Marshal(dataMap)
		if err != nil {
			return nil, fmt.Errorf("绩点数据序列化失败: %w", err)
		}
		result, err := th.gpaService.CreateBackup(ctx, userID, params.Title, body)
		if err != nil {
			return nil, fmt.Errorf("创建绩点备份失败: %w", err)
		}
		return mcpJSON(result)
	case "delete":
		if err := th.requirePermission(ctx, constant.PermissionUserUpdate); err != nil {
			return nil, err
		}
		if params.ID == 0 {
			return nil, fmt.Errorf("请提供备份ID")
		}
		if err := th.gpaService.DeleteBackup(ctx, userID, params.ID); err != nil {
			return nil, fmt.Errorf("删除绩点备份失败: %w", err)
		}
		return mcpMessage("删除成功")
	default:
		return nil, fmt.Errorf("不支持的操作: %s", params.Action)
	}
}

func (th *mcpToolHandlers) handleSystemConfig(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var params SystemConfigParams
	if err := req.BindArguments(&params); err != nil {
		return nil, fmt.Errorf("参数解析失败: %w", err)
	}
	if params.Key == "" {
		return nil, fmt.Errorf("请提供配置键")
	}
	if !constant.IsPublicConfigKey(params.Key) {
		return nil, fmt.Errorf("该配置不对 MCP 开放: %s", params.Key)
	}
	item, err := th.configService.GetByKey(ctx, params.Key)
	if err != nil {
		return nil, fmt.Errorf("获取配置失败: %w", err)
	}
	return mcpJSON(map[string]any{"key": item.Key, "value": item.Value, "value_type": item.ValueType})
}
