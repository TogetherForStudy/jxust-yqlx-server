package handlers

import (
	"context"
	"fmt"
	"net/http"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/mcpctx"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"

	"github.com/bytedance/sonic"
	"github.com/gin-gonic/gin"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

type MCPHandler struct {
	mcpServer  *server.MCPServer
	httpServer *server.StreamableHTTPServer
	tools      *mcpToolHandlers
}

type MCPDeps struct {
	Host         string
	RBAC         *services.RBACService
	Hero         *services.HeroService
	Notification *services.NotificationService
	Auth         *services.AuthService
	Review       *services.ReviewService
	CourseTable  *services.CourseTableService
	FailRate     *services.FailRateService
	Countdown    *services.CountdownService
	Meal         *services.MealService
	StudyTask    *services.StudyTaskService
	Schedule     *services.ScheduleIndexService
	Material     *services.MaterialService
	Organization *services.OrganizationService
	Dictionary   *services.DictionaryService
	Points       *services.PointsService
	GPA          *services.GPABackupService
	Config       *services.ConfigService
	Image        *services.ImageService
	Question     *services.QuestionService
	Feature      *services.FeatureService
	Stat         *services.StatService
	Contribution *services.ContributionService
	S3           services.S3ServiceInterface
	UserActivity *services.UserActivityService
	Telemetry    *services.TelemetryService
}

type mcpToolHandlers struct {
	rbacService         *services.RBACService
	heroService         *services.HeroService
	notificationService *services.NotificationService
	authService         *services.AuthService
	reviewService       *services.ReviewService
	courseTableService  *services.CourseTableService
	failRateService     *services.FailRateService
	countdownService    *services.CountdownService
	mealService         *services.MealService
	studyTaskService    *services.StudyTaskService
	scheduleService     *services.ScheduleIndexService
	materialService     *services.MaterialService
	organizationService *services.OrganizationService
	dictionaryService   *services.DictionaryService
	pointsService       *services.PointsService
	gpaService          *services.GPABackupService
	configService       *services.ConfigService
	imageService        *services.ImageService
	questionService     *services.QuestionService
	featureService      *services.FeatureService
	statService         *services.StatService
	contributionService *services.ContributionService
	s3Service           services.S3ServiceInterface
	userActivityService *services.UserActivityService
	telemetryService    *services.TelemetryService
}

func NewMCPHandler(deps MCPDeps) *MCPHandler {
	th := &mcpToolHandlers{
		rbacService:         deps.RBAC,
		heroService:         deps.Hero,
		notificationService: deps.Notification,
		authService:         deps.Auth,
		reviewService:       deps.Review,
		courseTableService:  deps.CourseTable,
		failRateService:     deps.FailRate,
		countdownService:    deps.Countdown,
		mealService:         deps.Meal,
		studyTaskService:    deps.StudyTask,
		scheduleService:     deps.Schedule,
		materialService:     deps.Material,
		organizationService: deps.Organization,
		dictionaryService:   deps.Dictionary,
		pointsService:       deps.Points,
		gpaService:          deps.GPA,
		configService:       deps.Config,
		imageService:        deps.Image,
		questionService:     deps.Question,
		featureService:      deps.Feature,
		statService:         deps.Stat,
		contributionService: deps.Contribution,
		s3Service:           deps.S3,
		userActivityService: deps.UserActivity,
		telemetryService:    deps.Telemetry,
	}

	mcpServer := server.NewMCPServer(
		"gojxust-mcp-server",
		"0.1.0",
		server.WithToolFilter(th.filterTools),
		server.WithToolHandlerMiddleware(th.toolTelemetryMiddleware),
	)
	th.registerTools(mcpServer)
	options := []server.StreamableHTTPOption{server.WithHeartbeatInterval(constant.MCPHeartbeatInterval)}
	if host := strings.TrimSpace(deps.Host); host != "" {
		options = append(options, server.WithAllowedHosts(host))
	}
	httpServer := server.NewStreamableHTTPServer(mcpServer, options...)

	return &MCPHandler{
		mcpServer:  mcpServer,
		httpServer: httpServer,
		tools:      th,
	}
}

func (h *MCPHandler) Server() *server.MCPServer {
	if h == nil {
		return nil
	}
	return h.mcpServer
}

func (h *MCPHandler) Handle(c *gin.Context) {
	userID := helper.GetUserID(c)
	if userID == 0 {
		helper.HandleErrCode(c, constant.AuthMissingUserContext)
		return
	}
	ctx := mcpctx.WithUserID(c.Request.Context(), userID)
	c.Header("X-Accel-Buffering", "no")
	if c.Request.Method == http.MethodGet {
		// 发布切流后唤醒旧实例上的监听连接，正在执行工具的 POST 仍正常排空。
		var stop context.CancelFunc
		ctx, stop = signal.NotifyContext(ctx, syscall.SIGUSR1, syscall.SIGTERM, syscall.SIGINT)
		defer stop()
	}
	if h.tools != nil && h.tools.rbacService != nil {
		snap, err := h.tools.rbacService.GetUserPermissionSnapshot(ctx, userID)
		if err != nil {
			logger.WarnCtx(ctx, map[string]any{
				"action":  "mcp_load_rbac_snapshot_failed",
				"user_id": userID,
				"error":   err.Error(),
			})
		} else if snap != nil {
			ctx = utils.WithRBAC(ctx, snap.RoleTags, snap.PermissionTags, snap.IsAdmin)
		}
	}
	h.httpServer.ServeHTTP(c.Writer, c.Request.WithContext(ctx))
}

func getUserFromContext(ctx context.Context) uint {
	return mcpctx.UserID(ctx)
}

func (th *mcpToolHandlers) requireUser(ctx context.Context) (uint, error) {
	userID := getUserFromContext(ctx)
	if userID == 0 {
		return 0, fmt.Errorf("用户未认证")
	}
	return userID, nil
}

func (th *mcpToolHandlers) requirePermission(ctx context.Context, permission string) error {
	return th.requireAnyPermission(ctx, permission)
}

func (th *mcpToolHandlers) requireAnyPermission(ctx context.Context, permissions ...string) error {
	userID, err := th.requireUser(ctx)
	if err != nil {
		return err
	}
	if th.rbacService == nil {
		return fmt.Errorf("权限服务不可用")
	}
	if len(permissions) == 0 {
		return fmt.Errorf("权限不足")
	}
	for _, permission := range permissions {
		ok, err := th.rbacService.CheckPermission(ctx, userID, permission)
		if err != nil {
			return fmt.Errorf("校验权限失败: %w", err)
		}
		if ok {
			return nil
		}
	}
	if len(permissions) == 1 {
		return fmt.Errorf("权限不足: %s", permissions[0])
	}
	return fmt.Errorf("权限不足: %v", permissions)
}

func mcpJSON(v any) (*mcp.CallToolResult, error) {
	data, err := sonic.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("序列化失败: %w", err)
	}
	return &mcp.CallToolResult{Content: []mcp.Content{mcp.NewTextContent(string(data))}}, nil
}

func mcpMessage(msg string) (*mcp.CallToolResult, error) {
	return mcpJSON(map[string]string{"message": msg})
}

func pageOrDefault(page, size, defaultSize int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = defaultSize
	}
	return page, size
}

func (th *mcpToolHandlers) toolTelemetryMiddleware(next server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		start := time.Now()
		res, err := next(ctx, req)
		latencyMs := time.Since(start).Milliseconds()
		toolName := req.Params.Name
		success := err == nil && (res == nil || !res.IsError)

		// 仅记录工具名、耗时与成功标志，不记录任何调用参数或用户标识。
		logger.DebugCtx(context.Background(), map[string]any{
			"action":     constant.TelemetryEventMCPToolCall,
			"mcp_tool":   toolName,
			"latency_ms": latencyMs,
			"success":    success,
		})
		if th != nil && th.telemetryService != nil {
			th.telemetryService.RecordMCPToolCall(toolName, latencyMs, success)
		}
		return res, err
	}
}

func (th *mcpToolHandlers) signNotificationContent(item *response.NotificationResponse) {
	if item == nil || th.imageService == nil {
		return
	}
	item.Content = th.imageService.SignMarkdownImages(item.Content)
}

func (th *mcpToolHandlers) registerTools(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("listHeroes", mcp.WithDescription("列出英雄榜（为项目贡献代码或学习资料的贡献者）"), mcp.WithInputSchema[ListHeroesParams]()), th.handleListHeroes)
	s.AddTool(mcp.NewTool("notifications", mcp.WithDescription("通知：list/get/categories。详情正文中的本地图片会签发 _ims，可直接拉图。"), mcp.WithInputSchema[NotificationsParams]()), th.handleNotifications)
	s.AddTool(mcp.NewTool("userProfile", mcp.WithDescription("用户信息：get/update/loginDays/features（昵称、真名、学院、专业、班级、登录天数、可用功能）"), mcp.WithInputSchema[UserProfileParams]()), th.handleUserProfile)
	s.AddTool(mcp.NewTool("teacherReview", mcp.WithDescription("教师评价：create 提交评价，get 按教师查询，mine 查看我的评价"), mcp.WithInputSchema[TeacherReviewParams]()), th.handleTeacherReview)
	s.AddTool(mcp.NewTool("getCourseTable", mcp.WithDescription("获取当前用户课程表"), mcp.WithInputSchema[GetCourseTableParams]()), th.handleGetCourseTable)
	s.AddTool(mcp.NewTool("editCourseCell", mcp.WithDescription("编辑个人课程表中的单个格子"), mcp.WithInputSchema[EditCourseCellParams]()), th.handleEditCourseCell)
	s.AddTool(mcp.NewTool("courseTable", mcp.WithDescription("课表：get/edit/search/bindCount/updateClass/reset"), mcp.WithInputSchema[CourseTableParams]()), th.handleCourseTable)
	s.AddTool(mcp.NewTool("queryFailRate", mcp.WithDescription("查询挂科率；不指定课程名则随机返回10条"), mcp.WithInputSchema[QueryFailRateParams]()), th.handleQueryFailRate)
	s.AddTool(mcp.NewTool("countdown", mcp.WithDescription("倒数日：create/list/get/update/delete"), mcp.WithInputSchema[CountdownParams]()), th.handleCountdown)
	s.AddTool(mcp.NewTool("meal", mcp.WithDescription("今天吃什么：current 查看当前餐次结果，draw 按校区抽签，history 历史记录，rate 给抽到的菜品评分"), mcp.WithInputSchema[MealParams]()), th.handleMeal)
	s.AddTool(mcp.NewTool("studyTask", mcp.WithDescription("学习清单：create/list/get/update/delete/stats/completed"), mcp.WithInputSchema[StudyTaskParams]()), th.handleStudyTask)
	s.AddTool(mcp.NewTool("emptyClassrooms", mcp.WithDescription("查询空教室。semester+slot 必填，可选 week/campus/building"), mcp.WithInputSchema[EmptyClassroomsParams]()), th.handleEmptyClassrooms)
	s.AddTool(mcp.NewTool("teacherLocations", mcp.WithDescription("找老师：按教师姓名查该学期课表/行踪"), mcp.WithInputSchema[TeacherLocationsParams]()), th.handleTeacherLocations)
	s.AddTool(mcp.NewTool("auditCourses", mcp.WithDescription("蹭课旁听：按课程关键词查询可旁听课堂"), mcp.WithInputSchema[AuditCoursesParams]()), th.handleAuditCourses)
	s.AddTool(mcp.NewTool("suggestTeachers", mcp.WithDescription("教师姓名联想"), mcp.WithInputSchema[ScheduleSuggestParams]()), th.handleSuggestTeachers)
	s.AddTool(mcp.NewTool("suggestCourses", mcp.WithDescription("课程名称联想"), mcp.WithInputSchema[ScheduleSuggestParams]()), th.handleSuggestCourses)
	s.AddTool(mcp.NewTool("scheduleMeta", mcp.WithDescription("课表索引元数据：学期、当前周、校区/教学楼"), mcp.WithInputSchema[ScheduleMetaParams]()), th.handleScheduleMeta)
	s.AddTool(mcp.NewTool("materials", mcp.WithDescription("学习资料（不含下载）：list/top/hotWords/search/detail/rate/categories"), mcp.WithInputSchema[MaterialsParams]()), th.handleMaterials)
	s.AddTool(mcp.NewTool("organizations", mcp.WithDescription("学生组织：list/get"), mcp.WithInputSchema[OrganizationsParams]()), th.handleOrganizations)
	s.AddTool(mcp.NewTool("dictionaryWord", mcp.WithDescription("词典随机词条"), mcp.WithInputSchema[DictionaryWordParams]()), th.handleDictionaryWord)
	s.AddTool(mcp.NewTool("points", mcp.WithDescription("积分查询：get/transactions/stats，不含消费"), mcp.WithInputSchema[PointsParams]()), th.handlePoints)
	s.AddTool(mcp.NewTool("gpaBackup", mcp.WithDescription("绩点计算备份：list/get/create/delete"), mcp.WithInputSchema[GPABackupParams]()), th.handleGPABackup)
	s.AddTool(mcp.NewTool("systemConfig", mcp.WithDescription("读取公开系统配置。key 仅限 exchangeNotice/testlist/qualificationList/competitionList/majorQA/majorData/majorList/majorExplain/majorNotice/semesters/bygpa/GROUPCHAT"), mcp.WithInputSchema[SystemConfigParams]()), th.handleSystemConfig)

	s.AddTool(mcp.NewTool("adminReviews", mcp.WithDescription("管理评价：list/approve/reject/delete"), mcp.WithInputSchema[AdminReviewsParams]()), th.handleAdminReviews)
	s.AddTool(mcp.NewTool("adminCourseTables", mcp.WithDescription("管理课表：list/get/create/update/delete/resetBindCount"), mcp.WithInputSchema[AdminCourseTablesParams]()), th.handleAdminCourseTables)
	s.AddTool(mcp.NewTool("adminHeroes", mcp.WithDescription("管理英雄榜：create/update/delete/search"), mcp.WithInputSchema[AdminHeroesParams]()), th.handleAdminHeroes)
	s.AddTool(mcp.NewTool("adminConfig", mcp.WithDescription("管理系统配置：get/create/update/delete/search，不限公开 key"), mcp.WithInputSchema[AdminConfigParams]()), th.handleAdminConfig)
	s.AddTool(mcp.NewTool("adminFailRates", mcp.WithDescription("管理挂科率：list/get/create/update/delete"), mcp.WithInputSchema[AdminFailRatesParams]()), th.handleAdminFailRates)
	s.AddTool(mcp.NewTool("adminNotifications", mcp.WithDescription("管理通知：list/get/create/update/delete/publish/publishAdmin/approve/schedule/pin/unpin/stats。详情图片会签发 _ims"), mcp.WithInputSchema[AdminNotificationsParams]()), th.handleAdminNotifications)
	s.AddTool(mcp.NewTool("adminNotificationCategories", mcp.WithDescription("管理通知分类：create/update"), mcp.WithInputSchema[AdminNotificationCategoriesParams]()), th.handleAdminNotificationCategories)
	s.AddTool(mcp.NewTool("adminQuestionProjects", mcp.WithDescription("管理刷题项目：list/get/create/update/delete"), mcp.WithInputSchema[AdminQuestionProjectsParams]()), th.handleAdminQuestionProjects)
	s.AddTool(mcp.NewTool("adminMeals", mcp.WithDescription("管理今天吃什么：list 菜品列表，create 新增菜品，setStatus 设置上架状态或午餐、晚餐、夜宵供应"), mcp.WithInputSchema[AdminMealsParams]()), th.handleAdminMeals)
	s.AddTool(mcp.NewTool("adminQuestions", mcp.WithDescription("管理题目：list/get/create/update/delete"), mcp.WithInputSchema[AdminQuestionsParams]()), th.handleAdminQuestions)
	s.AddTool(mcp.NewTool("adminStats", mcp.WithDescription("管理统计：online/projects/countdowns/studyTasks/gpaBackups/meals"), mcp.WithInputSchema[AdminStatsParams]()), th.handleAdminStats)
	s.AddTool(mcp.NewTool("adminFeatures", mcp.WithDescription("管理功能开关：list/get/create/update/delete/whitelist/grant/revoke/grantRole/revokeRole。whitelist 返回白名单用户明细"), mcp.WithInputSchema[AdminFeaturesParams]()), th.handleAdminFeatures)
	s.AddTool(mcp.NewTool("adminOrganizations", mcp.WithDescription("管理组织：list/get/create/update/delete"), mcp.WithInputSchema[AdminOrganizationsParams]()), th.handleAdminOrganizations)
	s.AddTool(mcp.NewTool("adminUsers", mcp.WithDescription("管理用户：detail/features/kick/ban/unban/setLogin/logoutSession"), mcp.WithInputSchema[AdminUsersParams]()), th.handleAdminUsers)
	s.AddTool(mcp.NewTool("adminRBAC", mcp.WithDescription("管理角色权限：listRoles/listPermissions/listRolesWithPermissions/createRole/updateRole/createPermission/updateRolePermissions/updateUserRoles/getUserPermissions"), mcp.WithInputSchema[AdminRBACParams]()), th.handleAdminRBAC)
	s.AddTool(mcp.NewTool("adminMaterials", mcp.WithDescription("管理资料：delete/updateDesc"), mcp.WithInputSchema[AdminMaterialsParams]()), th.handleAdminMaterials)
	s.AddTool(mcp.NewTool("adminPoints", mcp.WithDescription("管理积分：grant"), mcp.WithInputSchema[AdminPointsParams]()), th.handleAdminPoints)
	s.AddTool(mcp.NewTool("adminContributions", mcp.WithDescription("管理投稿：review/stats"), mcp.WithInputSchema[AdminContributionsParams]()), th.handleAdminContributions)
	s.AddTool(mcp.NewTool("adminImages", mcp.WithDescription("管理本地图片：list/get/update/delete/uploadFromBase64（上传走 base64）"), mcp.WithInputSchema[AdminImagesParams]()), th.handleAdminImages)
	s.AddTool(mcp.NewTool("adminStore", mcp.WithDescription("管理对象存储：list/delete/expired（不含上传）"), mcp.WithInputSchema[AdminStoreParams]()), th.handleAdminStore)
}
