package logger

import (
	"context"
	"strings"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
)

type contextKey int

const (
	ctxUser contextKey = iota
	ctxPrivate
)

// Private propagates the route's logging policy to services and background work.
func Private(ctx context.Context) context.Context {
	return context.WithValue(ctx, ctxPrivate, true)
}

func EnrichContext(ctx context.Context, fields map[string]any) context.Context {
	if id, ok := fields["request_id"].(string); ok && id != "" {
		ctx = context.WithValue(ctx, constant.RequestID, id)
	}
	if uid, ok := fields["user_id"].(uint); ok && uid != 0 {
		ctx = context.WithValue(ctx, ctxUser, uid)
	}
	return ctx
}

// Classify known errors without copying SQL, credentials, URLs or request data.
func ErrorKind(message string) string {
	message = strings.ToLower(message)
	for _, kind := range [...]string{"context canceled", "deadline exceeded", "timeout", "connection refused", "connection reset", "broken pipe", "record not found", "deadlock", "duplicate entry", "too many connections", "no space left", "permission denied", "unexpected eof"} {
		if strings.Contains(message, kind) {
			return kind
		}
	}
	return "internal"
}
