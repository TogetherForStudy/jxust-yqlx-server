package handlers

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/mcpctx"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func registeredToolList(t *testing.T) []mcp.Tool {
	t.Helper()
	s := server.NewMCPServer("test", "1.0")
	th := &mcpToolHandlers{}
	th.registerTools(s)
	tools := s.ListTools()
	list := make([]mcp.Tool, 0, len(tools))
	for _, tool := range tools {
		list = append(list, tool.Tool)
	}
	return list
}

func toolNameSet(tools []mcp.Tool) map[string]struct{} {
	set := make(map[string]struct{}, len(tools))
	for _, tool := range tools {
		set[tool.Name] = struct{}{}
	}
	return set
}

func TestToolPermissionMapCoversRegisteredTools(t *testing.T) {
	tools := registeredToolList(t)
	seen := make(map[string]struct{}, len(tools))
	for _, tool := range tools {
		seen[tool.Name] = struct{}{}
		if _, ok := mcpToolPermissions[tool.Name]; !ok {
			t.Errorf("工具 %s 未在 mcpToolPermissions 中声明权限", tool.Name)
		}
	}
	for name := range mcpToolPermissions {
		if _, ok := seen[name]; !ok {
			t.Errorf("mcpToolPermissions 中的 %s 未注册为工具", name)
		}
	}
}

func TestFilterToolsByPermissions(t *testing.T) {
	tools := registeredToolList(t)

	basicUserPerms := []string{
		constant.PermissionUserGet,
		constant.PermissionUserUpdate,
		constant.PermissionReviewCreate,
		constant.PermissionReviewGetSelf,
		constant.PermissionCourseTableGet,
		constant.PermissionCourseTableClassSearch,
		constant.PermissionCourseTableClassUpdate,
		constant.PermissionCourseTableUpdate,
		constant.PermissionScheduleEmptyClassroom,
		constant.PermissionScheduleTeacherLocation,
		constant.PermissionScheduleAuditCourse,
		constant.PermissionFailRate,
		constant.PermissionPointGet,
		constant.PermissionCountdown,
		constant.PermissionStudyTask,
		constant.PermissionMaterialGet,
		constant.PermissionMaterialRate,
		constant.PermissionMaterialCategoryGet,
		constant.PermissionDictionary,
		constant.PermissionOrganizationGet,
		constant.PermissionNotificationGet,
	}

	tests := []struct {
		name    string
		perms   []string
		isAdmin bool
		want    []string
		wantNot []string
	}{
		{
			name:    "admin sees all tools",
			isAdmin: true,
			want:    []string{"adminStore", "adminRBAC", "meal", "emptyClassrooms"},
		},
		{
			name:    "no permissions only public tools",
			perms:   nil,
			want:    []string{"listHeroes", "teacherReview", "meal", "systemConfig"},
			wantNot: []string{"notifications", "emptyClassrooms", "adminMeals"},
		},
		{
			name:    "basic user sees user tools only",
			perms:   basicUserPerms,
			want:    []string{"emptyClassrooms", "materials", "scheduleMeta", "gpaBackup", "meal"},
			wantNot: []string{"adminMeals", "adminUsers", "adminNotifications"},
		},
		{
			name:  "operator sees operator admin tools",
			perms: append(append([]string{}, basicUserPerms...), constant.PermissionNotificationGetAdmin, constant.PermissionContributionManage, constant.PermissionImageUpload),
			want: []string{
				"adminNotifications",
				"adminContributions",
				"adminImages",
			},
			wantNot: []string{"adminMeals", "adminConfig", "adminUsers"},
		},
		{
			name:    "single permission unlocks matching tool",
			perms:   []string{constant.PermissionMealManage},
			want:    []string{"adminMeals", "meal", "listHeroes", "systemConfig"},
			wantNot: []string{"adminStats", "emptyClassrooms"},
		},
		{
			name:    "action-level permission unlocks multi-action tool",
			perms:   []string{constant.PermissionMaterialRate},
			want:    []string{"materials", "meal", "listHeroes", "systemConfig"},
			wantNot: []string{"points", "notifications"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := toolNameSet(filterToolsByPermissions(tools, tc.perms, tc.isAdmin))
			for _, name := range tc.want {
				if _, ok := got[name]; !ok {
					t.Errorf("期望工具 %s 可见，实际不可见", name)
				}
			}
			for _, name := range tc.wantNot {
				if _, ok := got[name]; ok {
					t.Errorf("期望工具 %s 不可见，实际可见", name)
				}
			}
		})
	}
}

func TestFilterToolsByPermissionsBasicUserCount(t *testing.T) {
	tools := registeredToolList(t)
	basicUserPerms := []string{
		constant.PermissionUserGet,
		constant.PermissionUserUpdate,
		constant.PermissionReviewCreate,
		constant.PermissionReviewGetSelf,
		constant.PermissionCourseTableGet,
		constant.PermissionCourseTableClassSearch,
		constant.PermissionCourseTableClassUpdate,
		constant.PermissionCourseTableUpdate,
		constant.PermissionScheduleEmptyClassroom,
		constant.PermissionScheduleTeacherLocation,
		constant.PermissionScheduleAuditCourse,
		constant.PermissionFailRate,
		constant.PermissionPointGet,
		constant.PermissionCountdown,
		constant.PermissionStudyTask,
		constant.PermissionMaterialGet,
		constant.PermissionMaterialRate,
		constant.PermissionMaterialCategoryGet,
		constant.PermissionDictionary,
		constant.PermissionOrganizationGet,
		constant.PermissionNotificationGet,
	}
	got := filterToolsByPermissions(tools, basicUserPerms, false)
	if len(got) != 23 {
		t.Errorf("基础用户期望看到全部 23 个用户工具，实际 %d 个", len(got))
	}
	for _, tool := range got {
		if strings.HasPrefix(tool.Name, "admin") {
			t.Errorf("基础用户不应看到管理工具 %s", tool.Name)
		}
	}
}

func TestFilterToolsFromContext(t *testing.T) {
	th := &mcpToolHandlers{}
	tools := registeredToolList(t)

	ctx := mcpctx.WithUserID(context.Background(), 1)
	ctx = utils.WithRBAC(ctx, []string{constant.RoleTagUserBasic}, []string{constant.PermissionMealManage}, false)
	got := toolNameSet(th.filterTools(ctx, tools))
	if _, ok := got["adminMeals"]; !ok {
		t.Errorf("拥有 meal.manage 的用户应能看到 adminMeals")
	}
	if _, ok := got["adminStats"]; ok {
		t.Errorf("未拥有 statistic.manage 的用户不应看到 adminStats")
	}

	adminCtx := utils.WithRBAC(mcpctx.WithUserID(context.Background(), 2), []string{constant.RoleTagAdmin}, nil, true)
	if len(th.filterTools(adminCtx, tools)) != len(tools) {
		t.Errorf("管理员应能看到全部 %d 个工具", len(tools))
	}
}

func listToolsViaServer(t *testing.T, s *server.MCPServer, ctx context.Context) map[string]struct{} {
	t.Helper()
	resp := s.HandleMessage(ctx, json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("序列化 tools/list 响应失败: %v", err)
	}
	var parsed struct {
		Result struct {
			Tools []mcp.Tool `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("解析 tools/list 响应失败: %v", err)
	}
	return toolNameSet(parsed.Result.Tools)
}

func TestServerListToolsFilteredByContextPermissions(t *testing.T) {
	th := &mcpToolHandlers{}
	s := server.NewMCPServer("test", "1.0", server.WithToolFilter(th.filterTools))
	th.registerTools(s)

	ctx := utils.WithRBAC(mcpctx.WithUserID(context.Background(), 1), nil, []string{constant.PermissionMealManage}, false)
	got := listToolsViaServer(t, s, ctx)
	if _, ok := got["adminMeals"]; !ok {
		t.Errorf("拥有 meal.manage 的用户应能看到 adminMeals")
	}
	if _, ok := got["adminStats"]; ok {
		t.Errorf("未拥有 statistic.manage 的用户不应看到 adminStats")
	}
	if _, ok := got["meal"]; !ok {
		t.Errorf("公共工具 meal 应始终可见")
	}

	adminCtx := utils.WithRBAC(mcpctx.WithUserID(context.Background(), 2), []string{constant.RoleTagAdmin}, nil, true)
	if got := listToolsViaServer(t, s, adminCtx); len(got) != len(mcpToolPermissions) {
		t.Errorf("管理员应能看到全部 %d 个工具，实际 %d 个", len(mcpToolPermissions), len(got))
	}

	if got := listToolsViaServer(t, s, context.Background()); len(got) != 4 {
		t.Errorf("未认证上下文应只看到 4 个公共工具，实际 %d 个", len(got))
	}
}
