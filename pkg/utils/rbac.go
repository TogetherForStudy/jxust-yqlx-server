package utils

import (
	"context"
	"slices"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/gin-gonic/gin"
)

type rbacContextKey struct{ name string }

var (
	rbacRolesKey = rbacContextKey{"user_roles"}
	rbacPermsKey = rbacContextKey{"user_permissions"}
	rbacAdminKey = rbacContextKey{"is_admin"}
)

// WithRBAC 把角色/权限快照写入标准 context，供 MCP 等非 Gin 调用链使用。
func WithRBAC(ctx context.Context, roles, permissions []string, isAdmin bool) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx = context.WithValue(ctx, rbacRolesKey, roles)
	ctx = context.WithValue(ctx, rbacPermsKey, permissions)
	ctx = context.WithValue(ctx, rbacAdminKey, isAdmin)
	return ctx
}

func getGinContext(ctx context.Context) *gin.Context {
	if c, ok := ctx.(*gin.Context); ok {
		return c
	}
	return nil
}

func GetUserRoles(ctx context.Context) []string {
	if c := getGinContext(ctx); c != nil {
		if roles, ok := c.Get("user_roles"); ok {
			if roleList, ok := roles.([]string); ok {
				return roleList
			}
		}
	}
	if roles, ok := ctx.Value(rbacRolesKey).([]string); ok {
		return roles
	}
	return nil
}

// HasUserRole 检查 context 中的用户是否拥有指定角色
func HasUserRole(ctx context.Context, role string) bool {
	roles := GetUserRoles(ctx)
	return slices.Contains(roles, role)
}

// IsAdmin 检查 context 中的用户是否是管理员
func IsAdmin(ctx context.Context) bool {
	if c := getGinContext(ctx); c != nil {
		if isAdmin, ok := c.Get("is_admin"); ok {
			if admin, ok := isAdmin.(bool); ok {
				return admin
			}
		}
	}
	if isAdmin, ok := ctx.Value(rbacAdminKey).(bool); ok {
		return isAdmin
	}
	return HasUserRole(ctx, constant.RoleTagAdmin)
}

func GetUserPermissions(ctx context.Context) []string {
	if c := getGinContext(ctx); c != nil {
		if permissions, ok := c.Get("user_permissions"); ok {
			if permList, ok := permissions.([]string); ok {
				return permList
			}
		}
	}
	if permissions, ok := ctx.Value(rbacPermsKey).([]string); ok {
		return permissions
	}
	return nil
}

// HasPermission 检查 context 中的用户是否拥有指定权限
func HasPermission(ctx context.Context, permission string) bool {
	permissions := GetUserPermissions(ctx)
	return slices.Contains(permissions, permission)
}
