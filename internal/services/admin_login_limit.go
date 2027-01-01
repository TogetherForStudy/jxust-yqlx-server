package services

import (
	"context"
	"strings"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// 两个入口共用预算。校验密码前先占位，避免并发请求一起越过限制。
// 达到上限后从最后一次获准的尝试开始冷却，拒绝的请求不延长冷却。
var reserveAdminLogin = redis.NewScript(`
local requests = redis.call('INCR', KEYS[1])
if requests == 1 or redis.call('TTL', KEYS[1]) < 0 then redis.call('EXPIRE', KEYS[1], ARGV[2]) end
if requests > tonumber(ARGV[1]) then
    return {math.max(1, redis.call('TTL', KEYS[1])), 0}
end
if #KEYS == 2 then
    local limit = tonumber(ARGV[3])
    local existing = redis.call('LLEN', KEYS[2])
    if existing > 0 and redis.call('TTL', KEYS[2]) < 0 then redis.call('EXPIRE', KEYS[2], ARGV[4]) end
    if existing >= limit then
        return {0, math.max(1, redis.call('TTL', KEYS[2]))}
    end
    local size = redis.call('RPUSH', KEYS[2], ARGV[5])
    if size == 1 or size == limit then redis.call('EXPIRE', KEYS[2], ARGV[4]) end
end
return {0, 0}
`)

// 登录成功只清除本次及更早的失败记录。内部故障只归还本次占位。
var finishAdminLogin = redis.NewScript(`
if ARGV[2] == '1' then
    local pos = redis.call('LPOS', KEYS[1], ARGV[1])
    if pos then redis.call('LTRIM', KEYS[1], pos + 1, -1) end
else
    redis.call('LREM', KEYS[1], 1, ARGV[1])
end
return 1
`)

type AdminLoginAttempt struct {
	cache      cache.Cache
	key, id    string
	RetryAfter int64
	LimitedBy  string
}

func (s *AuthService) BeginAdminLogin(ctx context.Context, ip, phone string) (*AdminLoginAttempt, error) {
	if err := s.requireAuthCache(); err != nil {
		return nil, err
	}
	a := &AdminLoginAttempt{cache: s.cache}
	keys := []string{constant.AdminLoginIPKey + tokenDigest(ip)}
	if phone = normalizePhone(phone); phone != "" {
		a.key = constant.AdminLoginAccountKey + tokenDigest(strings.ToLower(phone))
		a.id = uuid.NewString()
		keys = append(keys, a.key)
	}
	wait, err := s.cache.RunScript(ctx, reserveAdminLogin, keys,
		constant.AdminLoginIPLimit, int(constant.AdminLoginIPWindow/time.Second),
		constant.AdminLoginFailureLimit, int(constant.AdminLoginCooldown/time.Second), a.id).Int64Slice()
	if err != nil {
		return nil, apperr.Wrap(constant.AuthStateReadFailed, err)
	}
	if wait[0] > 0 {
		a.RetryAfter, a.LimitedBy = wait[0], "ip"
	} else if wait[1] > 0 {
		a.RetryAfter, a.LimitedBy = wait[1], "account"
	}
	return a, nil
}

func (a *AdminLoginAttempt) Finish(ctx context.Context, loginErr error) {
	if a.key == "" || a.RetryAfter > 0 {
		return
	}
	if e, ok := apperr.As(loginErr); ok && e.Code == constant.AuthAdminLoginFailed {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	if err := a.cache.RunScript(ctx, finishAdminLogin, []string{a.key}, a.id, loginErr == nil).Err(); err != nil {
		logger.WarnCtx(ctx, map[string]any{"action": "admin_login_limit_cleanup_failed", "error": err.Error()})
	}
}
