package handlers

import (
	"context"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"

	"github.com/mark3labs/mcp-go/mcp"
)

// mcpToolPermissions 声明每个 MCP 工具至少需要其中任一权限才在 tools/list 中可见。
// 空列表表示只要求有效的 MCP Token，不额外校验 RBAC 权限。
var mcpToolPermissions = map[string][]string{
	// 用户工具
	"listHeroes":       {},
	"notifications":    {constant.PermissionNotificationGet},
	"userProfile":      {constant.PermissionUserGet, constant.PermissionUserUpdate},
	"teacherReview":    {},
	"getCourseTable":   {constant.PermissionCourseTableGet},
	"editCourseCell":   {constant.PermissionCourseTableUpdate},
	"courseTable":      {constant.PermissionCourseTableGet, constant.PermissionCourseTableUpdate, constant.PermissionCourseTableClassSearch, constant.PermissionCourseTableClassUpdate},
	"queryFailRate":    {constant.PermissionFailRate},
	"countdown":        {constant.PermissionCountdown},
	"meal":             {},
	"studyTask":        {constant.PermissionStudyTask},
	"emptyClassrooms":  {constant.PermissionScheduleEmptyClassroom},
	"teacherLocations": {constant.PermissionScheduleTeacherLocation},
	"auditCourses":     {constant.PermissionScheduleAuditCourse},
	"suggestTeachers":  {constant.PermissionScheduleTeacherLocation},
	"suggestCourses":   {constant.PermissionScheduleAuditCourse},
	"scheduleMeta":     {constant.PermissionScheduleEmptyClassroom, constant.PermissionScheduleTeacherLocation, constant.PermissionScheduleAuditCourse},
	"materials":        {constant.PermissionMaterialGet, constant.PermissionMaterialRate, constant.PermissionMaterialCategoryGet},
	"organizations":    {constant.PermissionOrganizationGet},
	"dictionaryWord":   {constant.PermissionDictionary},
	"points":           {constant.PermissionPointGet},
	"gpaBackup":        {constant.PermissionUserGet, constant.PermissionUserUpdate},
	"systemConfig":     {},

	// 管理工具
	"adminReviews":                {constant.PermissionReviewManage},
	"adminCourseTables":           {constant.PermissionCourseTableManage},
	"adminHeroes":                 {constant.PermissionHeroManage},
	"adminConfig":                 {constant.PermissionConfigManage},
	"adminFailRates":              {constant.PermissionFailRateManage},
	"adminNotifications":          {constant.PermissionNotificationGetAdmin, constant.PermissionNotificationCreate, constant.PermissionNotificationUpdate, constant.PermissionNotificationDelete, constant.PermissionNotificationPublish, constant.PermissionNotificationPublishAdmin, constant.PermissionNotificationApprove, constant.PermissionNotificationSchedule, constant.PermissionNotificationPin},
	"adminNotificationCategories": {constant.PermissionNotificationCategoryManage},
	"adminQuestionProjects":       {constant.PermissionQuestionProjectManage},
	"adminQuestions":              {constant.PermissionQuestionManage},
	"adminMeals":                  {constant.PermissionMealManage},
	"adminStats":                  {constant.PermissionStatisticManage},
	"adminFeatures":               {constant.PermissionFeatureManage},
	"adminOrganizations":          {constant.PermissionOrganizationManage},
	"adminUsers":                  {constant.PermissionUserManage},
	"adminRBAC":                   {constant.PermissionUserManage},
	"adminMaterials":              {constant.PermissionMaterialManage},
	"adminPoints":                 {constant.PermissionPointManage},
	"adminContributions":          {constant.PermissionContributionManage},
	"adminImages":                 {constant.PermissionImageUpload},
	"adminStore":                  {constant.PermissionS3Manage},
}

// filterToolsByPermissions 过滤出当前权限可见的工具：管理员可见全部工具，
// 普通用户可见无权限要求的工具以及所需权限任一命中的工具。
func filterToolsByPermissions(tools []mcp.Tool, permissions []string, isAdmin bool) []mcp.Tool {
	if isAdmin {
		return tools
	}
	permSet := make(map[string]struct{}, len(permissions))
	for _, permission := range permissions {
		permSet[permission] = struct{}{}
	}
	filtered := make([]mcp.Tool, 0, len(tools))
	for _, tool := range tools {
		required := mcpToolPermissions[tool.Name]
		if len(required) == 0 {
			filtered = append(filtered, tool)
			continue
		}
		for _, permission := range required {
			if _, ok := permSet[permission]; ok {
				filtered = append(filtered, tool)
				break
			}
		}
	}
	return filtered
}

func (th *mcpToolHandlers) filterTools(ctx context.Context, tools []mcp.Tool) []mcp.Tool {
	if getUserFromContext(ctx) == 0 {
		return filterToolsByPermissions(tools, nil, false)
	}
	return filterToolsByPermissions(tools, utils.GetUserPermissions(ctx), utils.IsAdmin(ctx))
}
