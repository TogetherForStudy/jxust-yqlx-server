package router

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/middleware"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func configureTrustedProxies(r *gin.Engine, proxies []string) {
	if err := r.SetTrustedProxies(proxies); err != nil {
		// Gin 在遇到非法地址前可能已解析部分条目，整组回退为直连模式。
		_ = r.SetTrustedProxies(nil)
		logger.Warnf("Invalid TRUSTED_PROXIES, ignoring forwarded client IP headers: %v", err)
	}
}

func NewRouter(db *gorm.DB, cfg *config.Config, materialService *services.MaterialService) *gin.Engine {
	r := gin.New()
	configureTrustedProxies(r, cfg.TrustedProxies)
	if cfg.IsRelease() && len(cfg.AdminOrigins) == 0 {
		logger.Warnf("No valid ADMIN_ORIGINS configured, browser admin authentication will reject all origins")
	}
	r.HandleMethodNotAllowed = true
	ca := cache.GlobalCache

	// 添加中间件
	r.Use(middleware.RequestID())
	r.Use(middleware.CORS(cfg))
	r.Use(middleware.Logger(cfg.WechatAppID))
	r.Use(middleware.ResponseCompression())
	r.Use(middleware.RecoveryJSON())
	r.Use(middleware.MCPHostGuard(cfg))

	r.NoRoute(func(c *gin.Context) {
		helper.HandleErrCode(c, constant.CommonRouteNotFound)
	})
	r.NoMethod(func(c *gin.Context) {
		helper.HandleErrCode(c, constant.CommonMethodNotAllowed)
	})

	// 初始化服务
	rbacService := services.NewRBACService(db)
	if cfg.InitRbac {
		if err := rbacService.SeedDefaults(context.Background()); err != nil {
			logger.Warnf("RBAC seed 初始化失败: %v", err)
		}
	}

	mcpTokenService := services.NewMCPTokenService(cfg, db)
	authService := services.NewAuthService(db, cfg, rbacService, ca)
	authService.SetMCPTokenService(mcpTokenService)
	pointsService := services.NewPointsService(db)
	reviewService := services.NewReviewService(db, pointsService)
	courseTableService := services.NewCourseTableService(db, ca)
	scheduleIndexService := services.NewScheduleIndexService(db)
	failRateService := services.NewFailRateService(db)
	heroService := services.NewHeroService(db)
	configService := services.NewConfigService(db)
	ossService := services.NewOSSService(cfg)
	s3Service := services.NewS3Service(db, cfg)
	imageService := services.NewImageService(db, cfg)
	notificationService := services.NewNotificationService(db, rbacService)
	contributionService := services.NewContributionService(db, pointsService)
	countdownService := services.NewCountdownService(db)
	mealService := services.NewMealService(db)
	studyTaskService := services.NewStudyTaskService(db)
	homeService := services.NewHomeService(rbacService, notificationService, studyTaskService, countdownService, mealService)
	featureService := services.NewFeatureService(db)
	validateFeatureKeys(featureService)
	questionService := services.NewQuestionService(db, featureService)
	gpaBackupService := services.NewGPABackupService(db)
	pomodoroService := services.NewPomodoroService(db)
	statService := services.NewStatService(db)
	dictionaryService := services.NewDictionaryService(db)
	chatService := services.NewChatService(db, cfg)
	userActivityService := services.NewUserActivityService(db, rbacService)
	organizationService := services.NewOrganizationService(db)
	telemetryService := services.NewTelemetryService(db, ca)

	// 初始化处理器
	rbacHandler := handlers.NewRBACHandler(rbacService)
	authHandler := handlers.NewAuthHandler(authService)
	reviewHandler := handlers.NewReviewHandler(reviewService)
	courseTableHandler := handlers.NewCourseTableHandler(courseTableService)
	scheduleIndexHandler := handlers.NewScheduleIndexHandler(scheduleIndexService)
	failRateHandler := handlers.NewFailRateHandler(failRateService)
	heroHandler := handlers.NewHeroHandler(heroService)
	configHandler := handlers.NewConfigHandler(configService)
	ossHandler := handlers.NewOSSHandler(ossService)
	storeHandler := handlers.NewStoreHandler(s3Service)
	imageHandler := handlers.NewImageHandler(imageService)
	notificationHandler := handlers.NewNotificationHandler(notificationService)
	contributionHandler := handlers.NewContributionHandler(contributionService)
	pointsHandler := handlers.NewPointsHandler(pointsService)
	countdownHandler := handlers.NewCountdownHandler(countdownService)
	mealHandler := handlers.NewMealHandler(mealService)
	studyTaskHandler := handlers.NewStudyTaskHandler(studyTaskService)
	homeHandler := handlers.NewHomeHandler(homeService)
	featureHandler := handlers.NewFeatureHandler(featureService)
	materialHandler := handlers.NewMaterialHandler(materialService)
	questionHandler := handlers.NewQuestionHandler(questionService)
	gpaBackupHandler := handlers.NewGPABackupHandler(gpaBackupService)
	pomodoroHandler := handlers.NewPomodoroHandler(pomodoroService)
	statHandler := handlers.NewStatHandler(statService)
	dictionaryHandler := handlers.NewDictionaryHandler(dictionaryService)
	chatHandler := handlers.NewChatHandler(chatService)
	userActivityHandler := handlers.NewUserActivityHandler(userActivityService)
	organizationHandler := handlers.NewOrganizationHandler(organizationService)
	mcpTokenHandler := handlers.NewMCPTokenHandler(mcpTokenService)
	telemetryHandler := handlers.NewTelemetryHandler(telemetryService)
	logHandler := handlers.NewLogHandler(services.NewLogService(db, cfg.MetricsDir()))

	// 普通探活保持轻量。发布切流前单独确认数据库与登录、刷题依赖的 Redis。
	r.GET("/health", func(c *gin.Context) {
		if c.Query("ready") == "true" {
			ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
			defer cancel()
			sqlDB, err := db.DB()
			if err != nil || sqlDB.PingContext(ctx) != nil || ca == nil {
				helper.HandleErrCode(c, constant.CommonServiceUnavailable)
				return
			}
			if _, err := ca.Exists(ctx, constant.QuestionUsageQueue); err != nil {
				helper.HandleErrCode(c, constant.CommonServiceUnavailable)
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "ready", "message": "GoJxust API is ready", "http_only": cfg.HTTPOnly, "mcp_drain": true})
			return
		}
		c.JSON(200, gin.H{
			"status":  "ok",
			"message": "GoJxust API is running",
		})
	})

	// OpenResty 切 /images/ 之前由进程兜底出图；切流后这段不会被打到。
	r.GET("/images/*filepath", imageHandler.Serve)
	r.HEAD("/images/*filepath", imageHandler.Serve)

	// API路由组
	api := r.Group("/api")

	// MCP endpoint for LLM tool calling. Public clients must use MCP_HOST + MCP Token.
	mcpGroup := api.Group("/mcp")
	{
		mcpHandler := handlers.NewMCPHandler(handlers.MCPDeps{
			Host:         cfg.MCPHost,
			RBAC:         rbacService,
			Hero:         heroService,
			Notification: notificationService,
			Auth:         authService,
			Review:       reviewService,
			CourseTable:  courseTableService,
			FailRate:     failRateService,
			Countdown:    countdownService,
			Meal:         mealService,
			StudyTask:    studyTaskService,
			Schedule:     scheduleIndexService,
			Material:     materialService,
			Organization: organizationService,
			Dictionary:   dictionaryService,
			Points:       pointsService,
			GPA:          gpaBackupService,
			Config:       configService,
			Image:        imageService,
			Question:     questionService,
			Feature:      featureService,
			Stat:         statService,
			Contribution: contributionService,
			S3:           s3Service,
			UserActivity: userActivityService,
			Telemetry:    telemetryService,
		})
		chatService.SetMCPServer(mcpHandler.Server())
		mcpGroup.Use(middleware.MCPAuthMiddleware(cfg, mcpTokenService, ca))
		mcpGroup.Use(middleware.RequireFeature(featureService, constant.FeatureMCP))
		// 工具级权限由各 handler 内的 requirePermission 校验，这里不再叠加 chat.study，
		// 否则 feature.mcp 白名单会被 RBAC 权限覆盖。
		mcpGroup.Any("", mcpHandler.Handle)
	}

	v0 := api.Group("/v0")
	{ // 认证相关路由
		auth := v0.Group("/auth", middleware.NoStore())
		{
			auth.POST("/wechat-login", authHandler.WechatLogin)
			auth.POST("/refresh", authHandler.RefreshToken)
			if !cfg.IsRelease() {
				auth.POST("/mock-wechat-login", authHandler.MockWechatLogin)
			}
		}

		adminAuth := v0.Group("/admin/auth", middleware.NoStore())
		{
			adminAuth.POST("/login", authHandler.AdminLogin)
			browser := adminAuth.Group("/browser", middleware.AdminBrowserAuth(cfg))
			browser.POST("/login", authHandler.BrowserLogin)
			browser.POST("/refresh", authHandler.BrowserRefresh)
			browser.POST("/logout", middleware.AuthMiddleware(authService), authHandler.BrowserLogout)
		}

		// 评价相关路由（公开查询）
		reviews := v0.Group("/reviews")
		{
			reviews.GET("/teacher", reviewHandler.GetReviewsByTeacher)
		}

		// 配置相关路由（公开查询）
		configs := v0.Group("/config")
		{
			configs.GET("/:key", configHandler.GetByKey)
		}

		// 英雄榜相关路由（公开查询）
		heroes := v0.Group("/heroes")
		{
			heroes.GET("/", heroHandler.ListAll)
		}

		// 匿名遥测上报路由（公开不鉴权，剥离身份与 IP）
		telemetry := v0.Group("/telemetry")
		{
			telemetry.POST("/events", telemetryHandler.IngestEvents)
		}

		// 需要认证的路由
		authorized := v0.Group("/")
		authorized.Use(middleware.AuthMiddleware(authService))
		authorized.Use(middleware.RequestRecordMiddleware(db, pointsService)) // 通用请求记录中间件（每日登录、在线人数统计）
		{
			authorized.GET("/home/overview", homeHandler.Overview)

			authProtected := authorized.Group("/auth")
			{
				authProtected.POST("/logout", authHandler.Logout)
				authProtected.POST("/logout-all", authHandler.LogoutAll)
				authProtected.GET("/sessions", authHandler.GetUserSessions)
				authProtected.POST("/sessions/:sid/logout", authHandler.LogoutSession)
			}

			// 用户（需认证）
			user := authorized.Group("/user")
			{
				user.GET("/profile", middleware.RequirePermission(rbacService, constant.PermissionUserGet), authHandler.GetProfile)
				user.PUT("/profile", middleware.RequirePermission(rbacService, constant.PermissionUserUpdate), authHandler.UpdateProfile)
				user.GET("/features", middleware.RequirePermission(rbacService, constant.PermissionUserGet), featureHandler.GetUserFeatures)     // 获取用户功能列表
				user.GET("/login-days", middleware.RequirePermission(rbacService, constant.PermissionUserGet), userActivityHandler.GetLoginDays) // 获取过去100天登录天数
			}

			gpa := authorized.Group("/gpa")
			{
				gpa.GET("/backup", middleware.RequirePermission(rbacService, constant.PermissionUserGet), gpaBackupHandler.ListBackups)
				gpa.GET("/backup/:id", middleware.RequirePermission(rbacService, constant.PermissionUserGet), gpaBackupHandler.GetBackupByID)
				gpa.POST("/backup", middleware.RequirePermission(rbacService, constant.PermissionUserUpdate), middleware.IdempotencyRecommended(ca), gpaBackupHandler.CreateBackup)
				gpa.DELETE("/backup/:id", middleware.RequirePermission(rbacService, constant.PermissionUserUpdate), gpaBackupHandler.DeleteBackup)
			}
			// OSS/CDN Token （需认证）——又拍云 _upt，切流期间保持
			oss := authorized.Group("/oss")
			{
				oss.POST("/token", middleware.RequirePermission(rbacService, constant.PermissionOSSTokenGet), ossHandler.GetToken)
			}
			// 本地图 _ims 签发（与 /oss/token 分开）
			imageSign := authorized.Group("/images")
			{
				imageSign.POST("/sign", middleware.RequirePermission(rbacService, constant.PermissionImageSign), imageHandler.Sign)
			}
			mcpTokens := authorized.Group("/mcp")
			{
				mcpTokens.POST("/tokens", middleware.RequirePermission(rbacService, constant.PermissionMCPToken), middleware.RequireFeature(featureService, constant.FeatureMCP), middleware.IdempotencyRecommended(ca), mcpTokenHandler.Create)
				mcpTokens.GET("/tokens", middleware.RequirePermission(rbacService, constant.PermissionMCPToken), mcpTokenHandler.List)
				mcpTokens.DELETE("/tokens/:id", middleware.RequirePermission(rbacService, constant.PermissionMCPToken), mcpTokenHandler.Revoke)
			}
			// 评价（需认证）
			authReviews := authorized.Group("/reviews")
			{
				authReviews.POST("/", middleware.RequirePermission(rbacService, constant.PermissionReviewCreate), middleware.IdempotencyRecommended(ca), reviewHandler.CreateReview)
				authReviews.GET("/user", middleware.RequirePermission(rbacService, constant.PermissionReviewGetSelf), reviewHandler.GetUserReviews)
			}

			// 评价管理（管理员）
			adminReviews := authorized.Group("/admin/reviews")
			adminReviews.Use(middleware.RequirePermission(rbacService, constant.PermissionReviewManage))
			{
				adminReviews.GET("", reviewHandler.GetReviews)
				adminReviews.POST("/:id/approve", middleware.IdempotencyRecommended(ca), reviewHandler.ApproveReview)
				adminReviews.POST("/:id/reject", middleware.IdempotencyRecommended(ca), reviewHandler.RejectReview)
				adminReviews.DELETE("/:id", reviewHandler.DeleteReview)
			}

			// 课程表（需认证）
			courseTable := authorized.Group("/coursetable")
			{
				courseTable.GET("/", middleware.RequirePermission(rbacService, constant.PermissionCourseTableGet), courseTableHandler.GetCourseTable)              // 获取用户课程表
				courseTable.GET("/search", middleware.RequirePermission(rbacService, constant.PermissionCourseTableClassSearch), courseTableHandler.SearchClasses) // 搜索班级
				courseTable.GET("/bind-count", middleware.RequirePermission(rbacService, constant.PermissionCourseTableGet), courseTableHandler.GetBindCount)      // 获取课表已绑定次数
				courseTable.POST("/bind-limit/contact", middleware.RequirePermission(rbacService, constant.PermissionCourseTableClassUpdate), courseTableHandler.RecordBindLimitContact)
				courseTable.PUT("/class", middleware.RequirePermission(rbacService, constant.PermissionCourseTableClassUpdate), courseTableHandler.UpdateUserClass) // 更新用户班级
				courseTable.PUT("/", middleware.RequirePermission(rbacService, constant.PermissionCourseTableUpdate), courseTableHandler.EditCourseCell)            // 编辑个人课表的单个格子
				courseTable.DELETE("/schedule", middleware.RequirePermission(rbacService, constant.PermissionCourseTableUpdate), courseTableHandler.ResetSchedule)  // 重置个人课表
			}

			schedule := authorized.Group("/schedule")
			{
				schedule.GET("/empty-classrooms", middleware.RequirePermission(rbacService, constant.PermissionScheduleEmptyClassroom), scheduleIndexHandler.EmptyClassrooms)
				schedule.GET("/teacher-locations", middleware.RequirePermission(rbacService, constant.PermissionScheduleTeacherLocation), scheduleIndexHandler.TeacherLocations)
				schedule.GET("/audit-courses", middleware.RequirePermission(rbacService, constant.PermissionScheduleAuditCourse), scheduleIndexHandler.AuditCourses)
				schedule.GET("/teachers/suggest", middleware.RequirePermission(rbacService, constant.PermissionScheduleTeacherLocation), scheduleIndexHandler.SuggestTeachers)
				schedule.GET("/courses/suggest", middleware.RequirePermission(rbacService, constant.PermissionScheduleAuditCourse), scheduleIndexHandler.SuggestCourses)
				schedule.GET("/meta", middleware.RequirePermission(rbacService,
					constant.PermissionScheduleEmptyClassroom,
					constant.PermissionScheduleTeacherLocation,
					constant.PermissionScheduleAuditCourse,
				), scheduleIndexHandler.Meta)
			}

			// 挂科率（需认证）
			failrate := authorized.Group("/failrate")
			{
				failrate.GET("/search", middleware.RequirePermission(rbacService, constant.PermissionFailRate), failRateHandler.SearchFailRate)
				failrate.GET("/rand", middleware.RequirePermission(rbacService, constant.PermissionFailRate), failRateHandler.RandFailRate)
			}

			// 英雄榜管理（管理员）
			adminHeroes := authorized.Group("/admin/heroes")
			adminHeroes.Use(middleware.RequirePermission(rbacService, constant.PermissionHeroManage))
			{
				adminHeroes.POST("", middleware.IdempotencyRecommended(ca), heroHandler.Create)
				adminHeroes.PUT("/:id", heroHandler.Update)
				adminHeroes.DELETE("/:id", heroHandler.Delete)
				adminHeroes.GET("/search", heroHandler.SearchHeroes)
			}

			// 配置管理（管理员）
			adminConfig := authorized.Group("/admin/config")
			adminConfig.Use(middleware.RequirePermission(rbacService, constant.PermissionConfigManage))
			{
				adminConfig.POST("", middleware.IdempotencyRecommended(ca), configHandler.Create)
				adminConfig.PUT("/:key", middleware.IdempotencyRecommended(ca), configHandler.Update)
				adminConfig.DELETE("/:key", middleware.IdempotencyRecommended(ca), configHandler.Delete)
				adminConfig.GET("/search", configHandler.SearchConfigs)
			}

			// 存储（需认证）
			store := authorized.Group("/store")
			{
				store.GET("/:resource_id/url", storeHandler.GetFileURL)
				store.GET("/:resource_id/stream", storeHandler.GetFileStream)
			}

			// 存储管理（管理员）
			adminStore := authorized.Group("/admin/store")
			adminStore.Use(middleware.RequirePermission(rbacService, constant.PermissionS3Manage))
			{
				adminStore.POST("", storeHandler.UploadFile)
				adminStore.DELETE("/:resource_id", storeHandler.DeleteFile)
				adminStore.GET("/list", storeHandler.ListFiles)
				adminStore.GET("/expired", storeHandler.ListExpiredFiles)
			}

			// 本地图片上传（运营 + 管理员）；读走 /images/，不经过此组
			adminImages := authorized.Group("/admin/images")
			adminImages.Use(middleware.RequirePermission(rbacService, constant.PermissionImageUpload))
			{
				adminImages.GET("", imageHandler.List)
				adminImages.POST("", middleware.IdempotencyRecommended(ca), imageHandler.Upload)
				adminImages.GET("/:id", imageHandler.Get)
				adminImages.PUT("/:id", imageHandler.Update)
				adminImages.DELETE("/:id", imageHandler.Delete)
			}

			// 积分（需认证）
			points := authorized.Group("/points")
			{
				points.GET("/", middleware.RequirePermission(rbacService, constant.PermissionPointGet), pointsHandler.GetUserPoints)
				points.GET("/transactions", middleware.RequirePermission(rbacService, constant.PermissionPointGet), pointsHandler.GetPointsTransactions)
				points.POST("/spend", middleware.RequirePermission(rbacService, constant.PermissionPointSpend), middleware.IdempotencyRecommended(ca), pointsHandler.SpendPoints)
				points.GET("/stats", middleware.RequirePermission(rbacService, constant.PermissionPointGet), pointsHandler.GetUserPointsStats)
			}

			// 积分管理（管理员）
			adminPoints := authorized.Group("/admin/points")
			adminPoints.Use(middleware.RequirePermission(rbacService, constant.PermissionPointManage))
			{
				adminPoints.POST("/grant", middleware.IdempotencyRecommended(ca), pointsHandler.GrantPoints) // 管理员手动赋予积分
			}

			// 投稿（需认证）
			contributions := authorized.Group("/contributions")
			{
				contributions.POST("/", middleware.RequirePermission(rbacService, constant.PermissionContributionCreate), middleware.IdempotencyRecommended(ca), contributionHandler.CreateContribution)
				contributions.GET("/", middleware.RequirePermission(rbacService, constant.PermissionContributionGet), contributionHandler.GetContributions)
				contributions.GET("/:id", middleware.RequirePermission(rbacService, constant.PermissionContributionGet), contributionHandler.GetContributionByID)
				contributions.GET("/stats", middleware.RequirePermission(rbacService, constant.PermissionContributionGet), contributionHandler.GetUserContributionStats)
			}

			// 投稿管理（管理员）
			adminContributions := authorized.Group("/admin/contributions")
			adminContributions.Use(middleware.RequirePermission(rbacService, constant.PermissionContributionManage))
			{
				adminContributions.POST("/:id/review", middleware.IdempotencyRecommended(ca), contributionHandler.ReviewContribution) // 审核投稿（幂等性保护）
				adminContributions.GET("/stats-admin", contributionHandler.GetAdminContributionStats)                                 // 管理员投稿统计
			}

			// 今天吃什么（需认证）
			meals := authorized.Group("/meals")
			{
				meals.GET("/current", mealHandler.Current)
				meals.POST("/draw", middleware.IdempotencyRecommended(ca), mealHandler.Draw)
				meals.GET("/history", mealHandler.History)
				meals.PUT("/history/:id/rating", mealHandler.Rate)
			}

			adminMeals := authorized.Group("/admin/meals")
			adminMeals.Use(middleware.RequirePermission(rbacService, constant.PermissionMealManage))
			{
				adminMeals.GET("", mealHandler.List)
				adminMeals.POST("", middleware.IdempotencyRecommended(ca), mealHandler.Create)
				adminMeals.PUT("/:id", mealHandler.Update)
				adminMeals.PUT("/:id/status", mealHandler.SetStatus)
			}

			// 倒数日（需认证）
			countdowns := authorized.Group("/countdowns")
			{
				countdowns.POST("/", middleware.RequirePermission(rbacService, constant.PermissionCountdown), middleware.IdempotencyRecommended(ca), countdownHandler.CreateCountdown)
				countdowns.GET("/", middleware.RequirePermission(rbacService, constant.PermissionCountdown), countdownHandler.GetCountdowns)
				countdowns.GET("/:id", middleware.RequirePermission(rbacService, constant.PermissionCountdown), countdownHandler.GetCountdownByID)
				countdowns.PUT("/:id", middleware.RequirePermission(rbacService, constant.PermissionCountdown), middleware.IdempotencyRecommended(ca), countdownHandler.UpdateCountdown)
				countdowns.DELETE("/:id", middleware.RequirePermission(rbacService, constant.PermissionCountdown), countdownHandler.DeleteCountdown)
			}

			// 学习清单（需认证）
			studyTasks := authorized.Group("/study-tasks")
			{
				studyTasks.POST("/", middleware.RequirePermission(rbacService, constant.PermissionStudyTask), middleware.IdempotencyRecommended(ca), studyTaskHandler.CreateStudyTask)
				studyTasks.GET("/", middleware.RequirePermission(rbacService, constant.PermissionStudyTask), studyTaskHandler.GetStudyTasks)
				studyTasks.GET("/:id", middleware.RequirePermission(rbacService, constant.PermissionStudyTask), studyTaskHandler.GetStudyTaskByID)
				studyTasks.PUT("/:id", middleware.RequirePermission(rbacService, constant.PermissionStudyTask), middleware.IdempotencyRecommended(ca), studyTaskHandler.UpdateStudyTask)
				studyTasks.DELETE("/:id", middleware.RequirePermission(rbacService, constant.PermissionStudyTask), studyTaskHandler.DeleteStudyTask)
				studyTasks.GET("/stats", middleware.RequirePermission(rbacService, constant.PermissionStudyTask), studyTaskHandler.GetStudyTaskStats)
				studyTasks.GET("/completed", middleware.RequirePermission(rbacService, constant.PermissionStudyTask), studyTaskHandler.GetCompletedTasks)
			}

			// 资料（需认证）
			materials := authorized.Group("/materials")
			{
				materials.GET("/", middleware.RequirePermission(rbacService, constant.PermissionMaterialGet), materialHandler.GetMaterialList)                     // 获取资料列表
				materials.GET("/top", middleware.RequirePermission(rbacService, constant.PermissionMaterialGet), materialHandler.GetTopMaterials)                  // 获取热门资料
				materials.GET("/hot-words", middleware.RequirePermission(rbacService, constant.PermissionMaterialGet), materialHandler.GetHotWords)                // 获取热词
				materials.GET("/search", middleware.RequirePermission(rbacService, constant.PermissionMaterialGet), materialHandler.SearchMaterials)               // 搜索资料
				materials.GET("/:md5", middleware.RequirePermission(rbacService, constant.PermissionMaterialGet), materialHandler.GetMaterialDetail)               // 获取资料详情
				materials.POST("/:md5/rating", middleware.RequirePermission(rbacService, constant.PermissionMaterialRate), materialHandler.RateMaterial)           // 资料评分
				materials.POST("/:md5/download", middleware.RequirePermission(rbacService, constant.PermissionMaterialDownload), materialHandler.DownloadMaterial) // 下载资料
			}

			// 资料分类（需认证）
			materialCategories := authorized.Group("/material-categories")
			{
				materialCategories.GET("/", middleware.RequirePermission(rbacService, constant.PermissionMaterialCategoryGet), materialHandler.GetCategories) // 获取分类列表
			}

			// 通知（需认证）
			notifications := authorized.Group("/notifications")
			{
				notifications.GET("/", middleware.RequirePermission(rbacService, constant.PermissionNotificationGet), notificationHandler.GetNotifications)       // 获取通知列表
				notifications.GET("/:id", middleware.RequirePermission(rbacService, constant.PermissionNotificationGet), notificationHandler.GetNotificationByID) // 获取通知详情
			}

			// 组织（需认证）
			organizations := authorized.Group("/organizations")
			{
				organizations.GET("/", middleware.RequirePermission(rbacService, constant.PermissionOrganizationGet), organizationHandler.ListOrganizations)
				organizations.GET("/:id", middleware.RequirePermission(rbacService, constant.PermissionOrganizationGet), organizationHandler.GetOrganizationByID)
			}

			// 通知分类（需认证）
			categories := authorized.Group("/categories")
			{
				categories.GET("/", middleware.RequirePermission(rbacService, constant.PermissionNotificationGet), notificationHandler.GetCategories) // 获取所有分类
			}

			// 刷题（需认证）
			questions := authorized.Group("/questions")
			{
				questions.GET("/projects", middleware.RequirePermission(rbacService, constant.PermissionQuestion), questionHandler.GetProjects) // 获取项目列表
				questions.GET("/list", middleware.RequirePermission(rbacService, constant.PermissionQuestion), questionHandler.GetQuestions)    // 获取题目ID列表
				questions.GET("/:id", middleware.RequirePermission(rbacService, constant.PermissionQuestion), questionHandler.GetQuestionByID)  // 获取题目详情
				questions.POST("/study", middleware.RequirePermission(rbacService, constant.PermissionQuestion), middleware.IdempotencyForQueue(), questionHandler.RecordStudy)
				questions.POST("/practice", middleware.RequirePermission(rbacService, constant.PermissionQuestion), middleware.IdempotencyForQueue(), questionHandler.SubmitPractice)
			}

			// 番茄钟（需认证）
			pomodoro := authorized.Group("/pomodoro")
			{
				pomodoro.GET("/count", middleware.RequirePermission(rbacService, constant.PermissionPomodoro), pomodoroHandler.GetCount)       // 获取当前用户次数
				pomodoro.POST("/increment", middleware.RequirePermission(rbacService, constant.PermissionPomodoro), pomodoroHandler.Increment) // 增加次数
				pomodoro.GET("/ranking", middleware.RequirePermission(rbacService, constant.PermissionPomodoro), pomodoroHandler.GetRanking)   // 获取排名
			}

			// 聊天对话相关路由（需认证）
			chat := authorized.Group("/chat", middleware.RequirePermission(rbacService, constant.PermissionChatStudy))
			{
				chat.POST("/conversations", middleware.IdempotencyRecommended(ca), chatHandler.CreateConversation) // 创建对话
				chat.GET("/conversations", chatHandler.ListConversations)                                          // 列出对话
				chat.GET("/conversations/:id", chatHandler.ChooseConversation)                                     // 选择对话（返回历史消息）
				chat.PUT("/conversations/:id", chatHandler.UpdateConversation)                                     // 更新对话
				chat.DELETE("/conversations/:id", chatHandler.DeleteConversation)                                  // 删除对话
				chat.GET("/conversations/:id/export", chatHandler.ExportConversation)                              // 导出对话
				chat.POST("/conversation", chatHandler.StreamConversation)                                         // 流式对话
			}

			// 通知管理路由（需要运营权限）
			// 统计（需认证）
			stat := authorized.Group("/stat")
			{
				stat.GET("/system/online", middleware.RequirePermission(rbacService, constant.PermissionStatisticGet), statHandler.GetSystemOnlineCount)               // 获取系统在线人数
				stat.GET("/project/:project_id/online", middleware.RequirePermission(rbacService, constant.PermissionStatisticGet), statHandler.GetProjectOnlineCount) // 获取项目在线人数
			}

			// 词典（需认证）
			dictionary := authorized.Group("/dictionary")
			{
				dictionary.GET("/word", middleware.RequirePermission(rbacService, constant.PermissionDictionary), dictionaryHandler.GetRandomWord)
			}

			adminCourseTables := authorized.Group("/admin/coursetables")
			adminCourseTables.Use(middleware.RequirePermission(rbacService, constant.PermissionCourseTableManage))
			{
				adminCourseTables.GET("", courseTableHandler.AdminListCourseTables)
				adminCourseTables.GET("/:id", courseTableHandler.AdminGetCourseTableByID)
				adminCourseTables.POST("", middleware.IdempotencyRecommended(ca), courseTableHandler.AdminCreateCourseTable)
				adminCourseTables.PUT("/:id", courseTableHandler.AdminUpdateCourseTable)
				adminCourseTables.DELETE("/:id", courseTableHandler.AdminDeleteCourseTable)
				adminCourseTables.POST("/reset/:id", courseTableHandler.ResetUserBindCount)
			}

			adminQuestionProjects := authorized.Group("/admin/questions/projects")
			adminQuestionProjects.Use(middleware.RequirePermission(rbacService, constant.PermissionQuestionProjectManage))
			{
				adminQuestionProjects.GET("", questionHandler.AdminListQuestionProjects)
				adminQuestionProjects.GET("/:id", questionHandler.AdminGetQuestionProjectByID)
				adminQuestionProjects.POST("", middleware.IdempotencyRecommended(ca), questionHandler.AdminCreateQuestionProject)
				adminQuestionProjects.PUT("/:id", questionHandler.AdminUpdateQuestionProject)
				adminQuestionProjects.DELETE("/:id", questionHandler.AdminDeleteQuestionProject)
			}

			adminQuestions := authorized.Group("/admin/questions")
			adminQuestions.Use(middleware.RequirePermission(rbacService, constant.PermissionQuestionManage))
			{
				adminQuestions.GET("", questionHandler.AdminListQuestions)
				adminQuestions.GET("/:id", questionHandler.AdminGetQuestionByID)
				adminQuestions.POST("", middleware.IdempotencyRecommended(ca), questionHandler.AdminCreateQuestion)
				adminQuestions.PUT("/:id", questionHandler.AdminUpdateQuestion)
				adminQuestions.DELETE("/:id", questionHandler.AdminDeleteQuestion)
			}

			adminFailRates := authorized.Group("/admin/failrates")
			adminFailRates.Use(middleware.RequirePermission(rbacService, constant.PermissionFailRateManage))
			{
				adminFailRates.GET("", failRateHandler.AdminListFailRates)
				adminFailRates.GET("/:id", failRateHandler.AdminGetFailRateByID)
				adminFailRates.POST("", middleware.IdempotencyRecommended(ca), failRateHandler.AdminCreateFailRate)
				adminFailRates.PUT("/:id", failRateHandler.AdminUpdateFailRate)
				adminFailRates.DELETE("/:id", failRateHandler.AdminDeleteFailRate)
			}

			adminStats := authorized.Group("/admin/stats")
			adminStats.Use(middleware.RequirePermission(rbacService, constant.PermissionStatisticManage))
			{
				adminStats.GET("/meals", statHandler.GetMealStats)
				adminStats.GET("/logs", middleware.NoStore(), logHandler.Overview)
				adminStats.GET("/logs/issues", middleware.NoStore(), logHandler.Issues)
				adminStats.POST("/logs/trail", middleware.NoStore(), middleware.RequirePermission(rbacService, constant.PermissionUserManage), logHandler.Trail)
				adminStats.GET("/logs/download", middleware.NoStore(), logHandler.Download)
				adminStats.GET("/telemetry", telemetryHandler.GetAdminTelemetryStats)
				adminStats.GET("/countdowns/by-user", statHandler.GetCountdownCountsByUser)
				adminStats.GET("/studytasks/by-user", statHandler.GetStudyTaskCountsByUser)
				adminStats.GET("/gpa-backups/by-user", statHandler.GetGPABackupCountsByUser)
				adminStats.GET("/projects/online", statHandler.GetAllProjectsOnlineCount) // 获取所有启用项目在线人数
			}

			// 通知管理（管理员）
			notificationAdmin := authorized.Group("/admin/notifications")
			{
				notificationAdmin.GET("/", middleware.RequirePermission(rbacService, constant.PermissionNotificationGetAdmin), notificationHandler.GetAdminNotifications)                                                                 // 获取管理员通知列表
				notificationAdmin.GET("/stats", middleware.RequirePermission(rbacService, constant.PermissionNotificationGetAdmin), notificationHandler.GetNotificationStats)                                                             // 获取通知统计信息
				notificationAdmin.GET("/:id", middleware.RequirePermission(rbacService, constant.PermissionNotificationGetAdmin), notificationHandler.GetNotificationAdminByID)                                                           // 获取通知详情
				notificationAdmin.POST("/", middleware.RequirePermission(rbacService, constant.PermissionNotificationCreate), middleware.IdempotencyRecommended(ca), notificationHandler.CreateNotification)                              // 创建通知（幂等性保护）
				notificationAdmin.POST("/:id/publish", middleware.RequirePermission(rbacService, constant.PermissionNotificationPublish), middleware.IdempotencyRecommended(ca), notificationHandler.PublishNotification)                 // 发布通知（幂等性保护）
				notificationAdmin.PUT("/:id", middleware.RequirePermission(rbacService, constant.PermissionNotificationUpdate), notificationHandler.UpdateNotification)                                                                   // 更新通知
				notificationAdmin.POST("/:id/approve", middleware.RequirePermission(rbacService, constant.PermissionNotificationApprove), middleware.IdempotencyRecommended(ca), notificationHandler.ApproveNotification)                 // 审核通知（幂等性保护）
				notificationAdmin.POST("/:id/schedule", middleware.RequirePermission(rbacService, constant.PermissionNotificationSchedule), middleware.IdempotencyRecommended(ca), notificationHandler.ConvertToSchedule)                 // 转换为日程（幂等性保护）
				notificationAdmin.DELETE("/:id", middleware.RequirePermission(rbacService, constant.PermissionNotificationDelete), notificationHandler.DeleteNotification)                                                                // 删除通知
				notificationAdmin.POST("/:id/publish-admin", middleware.RequirePermission(rbacService, constant.PermissionNotificationPublishAdmin), middleware.IdempotencyRecommended(ca), notificationHandler.PublishNotificationAdmin) // 管理员直接发布通知（跳过审核，幂等性保护）
				notificationAdmin.POST("/:id/pin", middleware.RequirePermission(rbacService, constant.PermissionNotificationPin), middleware.IdempotencyRecommended(ca), notificationHandler.PinNotification)                             // 置顶通知（幂等性保护）
				notificationAdmin.POST("/:id/unpin", middleware.RequirePermission(rbacService, constant.PermissionNotificationPin), middleware.IdempotencyRecommended(ca), notificationHandler.UnpinNotification)                         // 取消置顶通知（幂等性保护）
			}

			// 通知分类管理（管理员）
			categoryAdmin := authorized.Group("/admin/categories")
			categoryAdmin.Use(middleware.RequirePermission(rbacService, constant.PermissionNotificationCategoryManage))
			{
				categoryAdmin.POST("/", middleware.IdempotencyRecommended(ca), notificationHandler.CreateCategory) // 创建分类（幂等性保护）
				categoryAdmin.PUT("/:id", notificationHandler.UpdateCategory)                                      // 更新分类
			}

			// 功能管理（管理员）
			featureAdmin := authorized.Group("/admin/features")
			featureAdmin.Use(middleware.RequirePermission(rbacService, constant.PermissionFeatureManage))
			{
				featureAdmin.GET("", featureHandler.ListFeatures)                                                          // 获取所有功能列表
				featureAdmin.GET("/:key", featureHandler.GetFeature)                                                       // 获取功能详情
				featureAdmin.POST("", middleware.IdempotencyRecommended(ca), featureHandler.CreateFeature)                 // 创建功能（幂等性保护）
				featureAdmin.PUT("/:key", featureHandler.UpdateFeature)                                                    // 更新功能
				featureAdmin.DELETE("/:key", featureHandler.DeleteFeature)                                                 // 删除功能
				featureAdmin.GET("/:key/whitelist", featureHandler.ListWhitelist)                                          // 获取白名单列表
				featureAdmin.POST("/:key/whitelist", middleware.IdempotencyRecommended(ca), featureHandler.GrantFeature)   // 授予权限（单个/批量，幂等性保护）
				featureAdmin.DELETE("/:key/whitelist/:uid", featureHandler.RevokeFeature)                                  // 撤销权限
				featureAdmin.POST("/:key/roles", middleware.IdempotencyRecommended(ca), featureHandler.GrantRoleToFeature) // 添加授权角色
				featureAdmin.DELETE("/:key/roles/:rid", featureHandler.RevokeRoleFromFeature)                              // 移除授权角色
			}

			organizationAdmin := authorized.Group("/admin/organizations")
			organizationAdmin.Use(middleware.RequirePermission(rbacService, constant.PermissionOrganizationManage))
			{
				organizationAdmin.GET("", organizationHandler.AdminListOrganizations)
				organizationAdmin.GET("/:id", organizationHandler.AdminGetOrganizationByID)
				organizationAdmin.POST("", middleware.IdempotencyRecommended(ca), organizationHandler.AdminCreateOrganization)
				organizationAdmin.PUT("/:id", organizationHandler.AdminUpdateOrganization)
				organizationAdmin.DELETE("/:id", organizationHandler.AdminDeleteOrganization)
			}

			// 用户管理（管理员）
			userFeatureAdmin := authorized.Group("/admin/users")
			userFeatureAdmin.Use(middleware.RequirePermission(rbacService, constant.PermissionUserManage))
			{
				userFeatureAdmin.GET("/:id", authHandler.GetUserDetail)
				userFeatureAdmin.POST("/:id/sessions/:sid/logout", authHandler.AdminLogoutSession)
				userFeatureAdmin.PUT("/:id/login-credentials", authHandler.SetAdminLoginCredentials)
				userFeatureAdmin.POST("/:id/kick", authHandler.KickUser)
				userFeatureAdmin.POST("/:id/ban", authHandler.BanUser)
				userFeatureAdmin.POST("/:id/unban", authHandler.UnbanUser)
				userFeatureAdmin.GET("/:id/features", featureHandler.GetUserFeatureDetails) // 查看用户功能权限详情
			}

			adminUserBindLimits := authorized.Group("/admin/users")
			adminUserBindLimits.Use(middleware.RequirePermission(rbacService, constant.PermissionUserManage, constant.PermissionCourseTableManage))
			{
				adminUserBindLimits.GET("/bind-limit-records", courseTableHandler.AdminListBindLimitRecords)
				adminUserBindLimits.POST("/:id/bind-count/reset", courseTableHandler.ResetUserBindCount)
			}

			// RBAC 管理（管理员）
			rbacAdmin := authorized.Group("/admin/rbac")
			rbacAdmin.Use(middleware.RequirePermission(rbacService, constant.PermissionUserManage))
			{
				rbacAdmin.GET("/roles", rbacHandler.ListRoles)
				rbacAdmin.GET("/roles/permissions", rbacHandler.ListRolesWithPermissions) // 获取所有角色及其权限列表
				rbacAdmin.POST("/roles", rbacHandler.CreateRole)
				rbacAdmin.PUT("/roles/:id", rbacHandler.UpdateRole)
				// rbacAdmin.DELETE("/roles/:id", rbacHandler.DeleteRole)
				rbacAdmin.GET("/permissions", rbacHandler.ListPermissions)
				rbacAdmin.POST("/permissions", rbacHandler.CreatePermission)
				rbacAdmin.POST("/roles/:id/permissions", rbacHandler.UpdateRolePermissions)
				rbacAdmin.POST("/users/:id/roles", rbacHandler.UpdateUserRoles)
				rbacAdmin.GET("/users/:id/permissions", rbacHandler.GetUserPermissions)
			}

			// 资料管理（管理员）
			materialAdmin := authorized.Group("/admin")
			materialAdmin.Use(middleware.RequirePermission(rbacService, constant.PermissionMaterialManage))
			{
				// 资料管理
				materialAdmin.DELETE("/materials/:md5", materialHandler.DeleteMaterial) // 删除资料

				// 资料描述管理
				materialAdmin.PUT("/material-desc/:md5", materialHandler.UpdateMaterialDesc) // 更新资料描述
			}
		}
	}

	// Minio proxy:
	minioProxy := r.Group(fmt.Sprintf("/%s", cfg.BucketName))
	minioProxy.Use(middleware.RequestID())
	// todo: 这里需要添加认证中间件，确保只有授权用户可以访问MinIO资源
	//  然后做下资源区分，哪些是公开资源，哪些是私有资源
	//  公开资源可以直接访问，私有资源需要做权限校验
	{
		scheme := "http"
		if cfg.MinIO.MinIOUseSSL {
			scheme = "https"
		}
		remote, err := url.Parse(fmt.Sprintf("%s://%s", scheme, cfg.MinIO.MinIOEndpoint))
		if err != nil {
			panic(err)
		}
		proxy := httputil.NewSingleHostReverseProxy(remote)
		// MinIO会根据Host头来验证签名。
		// 为了确保签名验证通过，需要重写请求的Host头，使其与MinIO原始的主机名匹配。
		originalDirector := proxy.Director
		proxy.Director = func(req *http.Request) {
			originalDirector(req)
			req.Host = remote.Host
		}

		minioProxy.Any("/*proxyPath", func(c *gin.Context) {
			proxy.ServeHTTP(c.Writer, c.Request)
		})
	}
	return r
}

// validateFeatureKeys 启动时校验代码引用的功能开关在 features 表中已存在。
// feature_key 查不到记录时门控会静默放行（fail-open），这里在启动日志里暴露出来。
func validateFeatureKeys(featureService *services.FeatureService) {
	keys := []string{constant.FeatureMCP}

	missing, err := featureService.MissingFeatures(context.Background(), keys...)
	if err != nil {
		logger.Warnf("功能开关校验失败: %v", err)
		return
	}
	if len(missing) > 0 {
		logger.Errorf("功能开关未在 features 表建记录，相关门控将不生效: %v", missing)
	}
}
