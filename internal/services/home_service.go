package services

import (
	"context"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"
)

type HomeService struct {
	rbac          *RBACService
	notifications *NotificationService
	tasks         *StudyTaskService
	countdowns    *CountdownService
	meals         *MealService
}

func NewHomeService(rbac *RBACService, notifications *NotificationService, tasks *StudyTaskService, countdowns *CountdownService, meals *MealService) *HomeService {
	return &HomeService{rbac: rbac, notifications: notifications, tasks: tasks, countdowns: countdowns, meals: meals}
}

// 本餐和 /meals/current 一样只要求登录，其他卡片分别校验各自的权限。
var homePermissions = map[string]string{
	constant.HomeNotifications: constant.PermissionNotificationGet,
	constant.HomeTasks:         constant.PermissionStudyTask,
	constant.HomeCountdowns:    constant.PermissionCountdown,
	constant.HomeMeal:          "",
}

func (s *HomeService) Overview(ctx context.Context, userID uint, sections []string) (*response.HomeOverview, error) {
	if userID == 0 {
		return nil, apperr.New(constant.CommonUnauthorized)
	}
	if len(sections) == 0 || len(sections) > len(homePermissions) {
		return nil, apperr.New(constant.CommonBadRequest)
	}
	seen := make(map[string]bool, len(sections))
	for _, name := range sections {
		if _, ok := homePermissions[name]; !ok || seen[name] {
			return nil, apperr.New(constant.CommonBadRequest)
		}
		seen[name] = true
	}

	result := &response.HomeOverview{Errors: make(map[string]constant.ResCode)}
	var snapshot *UserPermissionSnapshot
	var permissionErr error
	if len(sections) > 1 || !seen[constant.HomeMeal] {
		snapshot, permissionErr = s.rbac.GetUserPermissionSnapshot(ctx, userID)
		if permissionErr != nil {
			logger.ErrorCtx(ctx, map[string]any{"action": "home_permissions", "error": permissionErr.Error()})
		}
	}

	// 串行执行，避免两核部署下每次打开首页并发占用多个数据库连接。
	for _, name := range sections {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if permission := homePermissions[name]; permission != "" {
			if permissionErr != nil {
				result.Errors[name] = constant.CommonInternal
				continue
			}
			if !snapshot.HasPermission(permission) {
				result.Errors[name] = constant.CommonForbidden
				continue
			}
		}
		if err := s.loadSection(ctx, userID, name, result); err != nil {
			result.Errors[name] = apperr.FromError(err).Code
			logger.ErrorCtx(ctx, map[string]any{"action": "home_overview", "section": name, "error": err.Error()})
		}
	}
	return result, nil
}

func (s *HomeService) loadSection(ctx context.Context, userID uint, name string, result *response.HomeOverview) error {
	switch name {
	case constant.HomeNotifications:
		items, err := s.notifications.homeNotifications(ctx)
		if err != nil {
			return err
		}
		result.Notifications = &items
	case constant.HomeTasks:
		tasks, err := s.tasks.homeTasks(ctx, userID)
		if err != nil {
			return err
		}
		result.Tasks = tasks
	case constant.HomeCountdowns:
		items, err := s.countdowns.GetCountdowns(ctx, userID)
		if err != nil {
			return err
		}
		if items == nil {
			items = []response.CountdownResponse{}
		}
		result.Countdowns = &items
	case constant.HomeMeal:
		meal, err := s.meals.Current(ctx, userID)
		if err != nil {
			return err
		}
		result.Meal = meal
	}
	return nil
}
