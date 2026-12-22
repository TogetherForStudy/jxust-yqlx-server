package mcpctx

import (
	"context"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
)

func WithUserID(ctx context.Context, userID uint) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, constant.MCPUserIDContextKey{}, userID)
}

func UserID(ctx context.Context) uint {
	if ctx == nil {
		return 0
	}
	userID, _ := ctx.Value(constant.MCPUserIDContextKey{}).(uint)
	return userID
}
