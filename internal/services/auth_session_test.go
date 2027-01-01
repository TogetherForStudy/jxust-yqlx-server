package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"

	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
)

type sessionLookup struct {
	cache.Cache
	value string
	err   error
	keys  []string
}

func (s *sessionLookup) RunScript(ctx context.Context, _ *redis.Script, keys []string, args ...any) *redis.Cmd {
	s.keys = keys
	cmd := redis.NewCmd(ctx, args...)
	cmd.SetVal(s.value)
	cmd.SetErr(s.err)
	return cmd
}

func TestAccessSession(t *testing.T) {
	token, err := newSessionToken(constant.AuthAccessPrefix, "42")
	if err != nil {
		t.Fatal(err)
	}
	sid := utils.NewSessionID()
	for _, test := range []struct {
		name  string
		value string
		err   error
		code  constant.ResCode
	}{
		{"active", sid, nil, constant.SuccessCode},
		{"expired", "", redis.Nil, constant.AuthInvalidToken},
		{"logged out", "revoked", nil, constant.AuthSessionInvalid},
		{"banned", "blocked", nil, constant.AuthAccountBlocked},
		{"invalid record", "bad-sid", nil, constant.AuthStateParseFailed},
		{"unavailable", "", errors.New("offline"), constant.AuthStateReadFailed},
	} {
		t.Run(test.name, func(t *testing.T) {
			lookup := &sessionLookup{value: test.value, err: test.err}
			service := NewAuthService(nil, &config.Config{}, nil, lookup)
			uid, device, code := service.Authenticate(t.Context(), token)
			if code != test.code || (code == constant.SuccessCode && (uid != 42 || device != sid)) {
				t.Fatalf("unexpected identity or result: %d, %q, %d", uid, device, code)
			}
			if len(lookup.keys) != 3 || lookup.keys[0] != "auth:access:"+tokenDigest(token) || lookup.keys[1] != "auth:user_sessions:42" {
				t.Fatal("expected access digest and matching account keys")
			}
		})
	}
}

type sessionTestRedis struct{ redis.UniversalClient }

func (r sessionTestRedis) GetRedisCli() redis.UniversalClient { return r.UniversalClient }

func sessionTestService(t *testing.T) (*AuthService, *redis.Client) {
	t.Helper()
	addr := os.Getenv("GOJXUST_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set GOJXUST_TEST_REDIS_ADDR to run Redis session tests")
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	saved := cache.GlobalCache
	t.Cleanup(func() {
		cache.GlobalCache = saved
		client.Close()
	})
	ca := cache.NewRedisCache(sessionTestRedis{client})
	cfg := &config.Config{AccessTokenTTL: time.Minute, RefreshTokenTTL: 2 * time.Minute}
	return NewAuthService(nil, cfg, nil, ca), client
}

func requireAuthError(t *testing.T, err error, want constant.ResCode) {
	t.Helper()
	if app, ok := apperr.As(err); !ok || app.Code != want {
		t.Fatalf("want error %d, got %v", want, err)
	}
}

func TestAdminLoginReservations(t *testing.T) {
	s, client := sessionTestService(t)
	ctx := t.Context()
	ip, phone := utils.NewSessionID(), utils.NewSessionID()
	defer client.Del(ctx, constant.AdminLoginIPKey+tokenDigest(ip), constant.AdminLoginIPKey+tokenDigest(ip+"2"),
		constant.AdminLoginAccountKey+tokenDigest(strings.ToLower(phone)))
	reserve := func(from, account string) *AdminLoginAttempt {
		t.Helper()
		a, err := s.BeginAdminLogin(ctx, from, account)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	first := reserve(ip, phone)
	second := reserve(ip, phone)
	third := reserve(ip, phone)
	first.Finish(ctx, nil)
	second.Finish(ctx, apperr.New(constant.AuthAdminLoginFailed))
	third.Finish(ctx, apperr.New(constant.CommonInternal))
	if n := client.LLen(ctx, first.key).Val(); n != 1 {
		t.Fatalf("expected only the later failure, got %d", n)
	}
	for i := 1; i < constant.AdminLoginFailureLimit; i++ {
		if a := reserve(ip, phone); a.RetryAfter > 0 {
			t.Fatal("account blocked early")
		}
	}
	if a := reserve(ip+"2", " "+phone+" "); a.LimitedBy != "account" || a.RetryAfter < 1 {
		t.Fatal("missing shared account cooldown")
	}
	client.Expire(ctx, first.key, 5*time.Second)
	if a := reserve(ip, phone); a.RetryAfter > 5 || a.RetryAfter < 1 {
		t.Fatal("rejected request changed cooldown")
	}
	// 无效请求只有 IP 配额，账号冷却不影响 IP 计数。
	for i := 1; i < constant.AdminLoginIPLimit; i++ {
		if a := reserve(ip+"2", ""); a.RetryAfter != 0 {
			t.Fatal("IP blocked early")
		}
	}
	if a := reserve(ip+"2", ""); a.LimitedBy != "ip" || a.RetryAfter < 1 {
		t.Fatal("missing IP limit")
	}
}

// 同一份记录模拟已经通过读取校验的两个续签请求，只有第一个能提交。
func TestSessionRotationAndRevocation(t *testing.T) {
	service, client := sessionTestService(t)
	ctx := t.Context()
	uid := uint(time.Now().UnixNano())
	user := &models.User{ID: uid, Role: 1, Status: models.UserStatusNormal}
	first, err := service.completeLogin(ctx, user, "iPhone")
	if err != nil {
		t.Fatal(err)
	}
	id, sid, code := service.Authenticate(ctx, first.Token)
	if code != constant.SuccessCode || id != uid || sid == "" {
		t.Fatalf("login: %d, %q, %d", id, sid, code)
	}
	detail := fmt.Sprintf(constant.AuthSessionKeyFormat, sid)
	defer client.Del(ctx, userSessionsKey(uid), detail, fmt.Sprintf(constant.AuthBlockedKeyFormat, uid),
		fmt.Sprintf(constant.AuthAccessKeyFormat, tokenDigest(first.Token)))
	payload, err := client.Get(ctx, detail).Result()
	if err != nil || !strings.Contains(payload, tokenDigest(first.RefreshToken)) || strings.Contains(payload, first.RefreshToken) {
		t.Fatalf("expected only a refresh digest in Redis: %v", err)
	}
	for _, invalid := range []string{sid, first.RefreshToken} {
		if _, _, code := service.Authenticate(ctx, invalid); code == constant.SuccessCode {
			t.Fatal("accepted a device ID or refresh token as access")
		}
	}
	if err := service.Logout(ctx, uid+1, sid); err != nil {
		t.Fatal(err)
	}
	record, err := service.refreshSession(ctx, first.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.issueTokenPair(ctx, user, record, "refresh")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Del(ctx, fmt.Sprintf(constant.AuthAccessKeyFormat, tokenDigest(second.Token)))
	_, err = service.issueTokenPair(ctx, user, record, "late-refresh")
	requireAuthError(t, err, constant.AuthRefreshTokenExpired)
	_, err = service.refreshSession(ctx, first.RefreshToken)
	requireAuthError(t, err, constant.AuthRefreshTokenExpired)
	checkBoth := func(want constant.ResCode) {
		t.Helper()
		for _, token := range []string{first.Token, second.Token} {
			_, device, code := service.Authenticate(ctx, token)
			if code != want || (code == constant.SuccessCode && device != sid) {
				t.Fatalf("expected %d, got %d for device %q", want, code, device)
			}
		}
	}
	checkBoth(constant.SuccessCode)
	record, err = service.refreshSession(ctx, second.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	block := &utils.AuthBlockInfo{Type: constant.AuthBlockTypeTempBan}
	if n, err := service.revokeAllSessions(ctx, uid, block, time.Minute); err != nil || n != 1 {
		t.Fatalf("ban: revoked %d, error %v", n, err)
	}
	checkBoth(constant.AuthAccountBlocked)
	_, err = service.completeLogin(ctx, user, "iPhone")
	requireAuthError(t, err, constant.AuthAccountTempBanned)
	if err := service.clearBlockInfo(ctx, uid); err != nil {
		t.Fatal(err)
	}
	checkBoth(constant.AuthSessionInvalid)
	_, err = service.issueTokenPair(ctx, user, record, "after-logout")
	requireAuthError(t, err, constant.AuthRefreshTokenSessionNotFound)
}

func TestLegacySessionMigration(t *testing.T) {
	service, client := sessionTestService(t)
	ctx := t.Context()
	uid := uint(time.Now().UnixNano())
	sid, jti := utils.NewSessionID(), utils.NewSessionID()
	now := time.Now().Unix()
	key := fmt.Sprintf(constant.AuthSessionKeyFormat, sid)
	revoked := fmt.Sprintf(constant.AuthRevokedSessionKeyFormat, sid)
	defer client.Del(ctx, key, revoked, userSessionsKey(uid))
	payload := fmt.Sprintf(`{"user_id":%d,"refresh_jti":%q,"issued_at":%d,"last_refresh_at":%d,"expires_at":%d}`, uid, jti, now, now, now+120)
	if err := client.Set(ctx, key, payload, 2*time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	if err := client.ZAdd(ctx, userSessionsKey(uid), redis.Z{Score: float64(now + 120), Member: sid}).Err(); err != nil {
		t.Fatal(err)
	}
	secret := utils.NewSessionID()
	sign := func(kind, device string) string {
		t.Helper()
		claims := jwt.MapClaims{"user_id": uid, "sid": device, "jti": jti, "token_type": kind, "iat": now, "exp": now + 60}
		token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	access, refresh := sign("access", sid), sign("refresh", sid)
	if _, _, code := service.Authenticate(ctx, access); code != constant.AuthInvalidToken {
		t.Fatalf("missing secret: %d", code)
	}
	service.cfg.JWTSecret = secret
	if err := client.Set(ctx, revoked, "1", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	_, err := service.refreshSession(ctx, refresh)
	requireAuthError(t, err, constant.AuthSessionInvalid)
	if err := client.Del(ctx, revoked).Err(); err != nil {
		t.Fatal(err)
	}
	record, err := service.refreshSession(ctx, refresh)
	if err != nil {
		t.Fatal(err)
	}
	pair, err := service.issueTokenPair(ctx, &models.User{ID: uid, Role: 1}, record, "migrate")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Del(ctx, fmt.Sprintf(constant.AuthAccessKeyFormat, tokenDigest(pair.Token)))
	_, err = service.refreshSession(ctx, refresh)
	requireAuthError(t, err, constant.AuthRefreshTokenExpired)
	for _, token := range []string{access, pair.Token} {
		if id, device, code := service.Authenticate(ctx, token); code != constant.SuccessCode || id != uid || device != sid {
			t.Fatalf("migrated access: %d, %q, %d", id, device, code)
		}
	}
	if err := service.Logout(ctx, uid, sid); err != nil {
		t.Fatal(err)
	}
	if _, _, code := service.Authenticate(ctx, access); code != constant.AuthSessionInvalid {
		t.Fatalf("legacy access after logout: %d", code)
	}
	_, err = service.refreshSession(ctx, pair.RefreshToken)
	requireAuthError(t, err, constant.AuthRefreshTokenSessionNotFound)

	// 即使升级期间仍配置了旧密钥，新设备也只能使用 Redis 签发的凭据。
	fresh, err := service.completeLogin(ctx, &models.User{ID: uid, Role: 1}, "iPhone")
	if err != nil {
		t.Fatal(err)
	}
	_, newSID, code := service.Authenticate(ctx, fresh.Token)
	if code != constant.SuccessCode {
		t.Fatalf("new device: %d", code)
	}
	defer client.Del(ctx, fmt.Sprintf(constant.AuthSessionKeyFormat, newSID), fmt.Sprintf(constant.AuthAccessKeyFormat, tokenDigest(fresh.Token)))
	if _, _, code := service.Authenticate(ctx, sign("access", newSID)); code != constant.AuthSessionInvalid {
		t.Fatalf("legacy JWT on a new device: %d", code)
	}
}
