package services

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"

	json "github.com/bytedance/sonic"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type authSessionRecord struct {
	SID     string
	Session utils.AuthSession
}

func userSessionsKey(userID uint) string {
	return fmt.Sprintf(constant.AuthUserSessionsKeyFormat, userID)
}

// 前缀区分用途，定位符只用于选 Redis 键。摘要覆盖整串凭据，包括定位符。
func newSessionToken(prefix, locator string) (string, error) {
	secret, err := utils.GenerateRandomString(constant.AuthTokenRandomBytes)
	if err != nil {
		return "", err
	}
	return prefix + locator + "." + secret, nil
}

func tokenLocator(token, prefix string) string {
	rest, ok := strings.CutPrefix(token, prefix)
	if !ok {
		return ""
	}
	locator, secret, ok := strings.Cut(rest, ".")
	if !ok || len(secret) != constant.AuthTokenRandomBytes*2 {
		return ""
	}
	return locator
}

func tokenDigest(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}

// 短期凭据各自到期。只要设备已退出，即使访问键仍有 TTL 也不能通过。
// 校验与退出原子执行，命中时只需一次 Redis 往返。
var readAccessSession = redis.NewScript(`
local sid = redis.call('GET', KEYS[1])
if not sid then return false end
local expiry = redis.call('ZSCORE', KEYS[2], sid)
if expiry and tonumber(expiry) > tonumber(redis.call('TIME')[1]) then return sid end
if redis.call('EXISTS', KEYS[3]) == 1 then return 'blocked' end
return 'revoked'
`)

// Authenticate 返回经 Redis 验证的用户和设备。角色与权限由 RBAC 独立提供。
func (s *AuthService) Authenticate(ctx context.Context, token string) (uint, string, constant.ResCode) {
	if s.cache == nil {
		return 0, "", constant.AuthCacheUnavailable
	}
	if strings.HasPrefix(token, constant.AuthRefreshPrefix) {
		return 0, "", constant.AuthInvalidTokenType
	}
	if !strings.HasPrefix(token, constant.AuthAccessPrefix) {
		record, code := s.legacySession(ctx, token, constant.AuthTokenTypeAccess)
		return record.Session.UserID, record.SID, code
	}

	id, err := strconv.ParseUint(tokenLocator(token, constant.AuthAccessPrefix), 10, strconv.IntSize)
	if err != nil || id == 0 {
		return 0, "", constant.AuthInvalidToken
	}
	uid := uint(id)
	keys := []string{
		fmt.Sprintf(constant.AuthAccessKeyFormat, tokenDigest(token)),
		userSessionsKey(uid),
		fmt.Sprintf(constant.AuthBlockedKeyFormat, uid),
	}
	sid, err := s.cache.RunScript(ctx, readAccessSession, keys).Text()
	switch {
	case errors.Is(err, redis.Nil):
		return 0, "", constant.AuthInvalidToken
	case err != nil:
		return 0, "", constant.AuthStateReadFailed
	case sid == "blocked":
		return uid, "", constant.AuthAccountBlocked
	case sid == "revoked":
		return uid, "", constant.AuthSessionInvalid
	case uuid.Validate(sid) != nil:
		return 0, "", constant.AuthStateParseFailed
	}
	return uid, sid, constant.SuccessCode
}

func (s *AuthService) refreshSession(ctx context.Context, token string) (authSessionRecord, error) {
	if strings.HasPrefix(token, constant.AuthAccessPrefix) {
		return authSessionRecord{}, apperr.New(constant.AuthRefreshTokenTypeInvalid)
	}
	if !strings.HasPrefix(token, constant.AuthRefreshPrefix) {
		record, code := s.legacySession(ctx, token, constant.AuthTokenTypeRefresh)
		if code != constant.SuccessCode {
			return authSessionRecord{}, apperr.New(code)
		}
		return record, nil
	}

	sid := tokenLocator(token, constant.AuthRefreshPrefix)
	if uuid.Validate(sid) != nil {
		return authSessionRecord{}, apperr.New(constant.AuthRefreshTokenInvalid)
	}
	session, err := s.getSession(ctx, sid)
	if err != nil {
		return authSessionRecord{}, err
	}
	if session == nil || session.UserID == 0 || session.ExpiresAt <= time.Now().Unix() {
		return authSessionRecord{}, apperr.New(constant.AuthRefreshTokenSessionNotFound)
	}
	if subtle.ConstantTimeCompare([]byte(session.RefreshHash), []byte(tokenDigest(token))) != 1 {
		return authSessionRecord{}, apperr.New(constant.AuthRefreshTokenExpired)
	}
	return authSessionRecord{SID: sid, Session: *session}, nil
}

// 登录创建 SID。续签同时校验 SID 与旧续签凭据，避免并发续签或退出后恢复会话。
var saveAuthSession = redis.NewScript(`
local sessions, detail, blocked, access = KEYS[1], KEYS[2], KEYS[3], KEYS[4]
local sid, payload, expiry, previous, accessExpiry = ARGV[1], ARGV[2], ARGV[3], ARGV[4], ARGV[5]
if redis.call('EXISTS', blocked) == 1 then return 'blocked' end
local now = tonumber(redis.call('TIME')[1])
if tonumber(expiry) <= now or tonumber(accessExpiry) <= now then return 'expired' end
redis.call('ZREMRANGEBYSCORE', sessions, '-inf', now)
if previous ~= '' then
    if not redis.call('ZSCORE', sessions, sid) then return 'missing' end
    local current = redis.call('GET', detail)
    if not current then return 'missing' end
    -- 同一条 Redis 命令因网络重试再次提交，新凭据的摘要也相同。
    if current == payload then return 'ok' end
    local session = cjson.decode(current)
    if (session.refresh_hash or session.refresh_jti) ~= previous then return 'expired' end
end
redis.call('SET', access, sid, 'EXAT', accessExpiry)
redis.call('SET', detail, payload, 'EXAT', expiry)
redis.call('ZADD', sessions, expiry, sid)
local latest = redis.call('ZREVRANGE', sessions, 0, 0, 'WITHSCORES')
redis.call('EXPIREAT', sessions, latest[2])
return 'ok'
`)

func (s *AuthService) storeSession(ctx context.Context, record authSessionRecord, previous, accessToken string, accessExpiry int64) error {
	session := record.Session
	payload, err := json.MarshalString(session)
	if err != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("序列化会话失败: %w", err))
	}
	keys := []string{
		userSessionsKey(session.UserID),
		fmt.Sprintf(constant.AuthSessionKeyFormat, record.SID),
		fmt.Sprintf(constant.AuthBlockedKeyFormat, session.UserID),
		fmt.Sprintf(constant.AuthAccessKeyFormat, tokenDigest(accessToken)),
	}
	result, err := s.cache.RunScript(ctx, saveAuthSession, keys, record.SID, payload, session.ExpiresAt, previous, accessExpiry).Text()
	if err != nil {
		return apperr.Wrap(constant.AuthStateReadFailed, err)
	}
	switch result {
	case "ok":
		return nil
	case "blocked":
		block, err := s.getBlockInfo(ctx, session.UserID)
		if err != nil {
			return err
		}
		if block == nil {
			return apperr.New(constant.AuthAccountBlocked)
		}
		return blockedError(block)
	case "missing":
		return apperr.New(constant.AuthRefreshTokenSessionNotFound)
	case "expired":
		return apperr.New(constant.AuthRefreshTokenExpired)
	default:
		return apperr.New(constant.AuthStateParseFailed)
	}
}

func (s *AuthService) getSession(ctx context.Context, sid string) (*utils.AuthSession, error) {
	payload, err := s.cache.Get(ctx, fmt.Sprintf(constant.AuthSessionKeyFormat, sid))
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil
		}
		return nil, apperr.Wrap(constant.AuthStateReadFailed, err)
	}

	var session utils.AuthSession
	if err := json.UnmarshalString(payload, &session); err != nil {
		return nil, apperr.Wrap(constant.AuthStateParseFailed, err)
	}
	return &session, nil
}

func (s *AuthService) loadUserSessions(ctx context.Context, userID uint) ([]authSessionRecord, error) {
	now := time.Now().Unix()
	sids, err := s.cache.ZRangeByScore(ctx, userSessionsKey(userID), float64(now+1), math.Inf(1))
	if err != nil {
		return nil, apperr.Wrap(constant.AuthStateReadFailed, err)
	}
	if len(sids) == 0 {
		return nil, nil
	}

	pipe := s.cache.Pipeline()
	details := make([]*redis.StringCmd, len(sids))
	for i, sid := range sids {
		details[i] = pipe.Get(ctx, fmt.Sprintf(constant.AuthSessionKeyFormat, sid))
	}
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, apperr.Wrap(constant.AuthStateReadFailed, err)
	}

	records := make([]authSessionRecord, 0, len(sids))
	for i, detail := range details {
		payload, err := detail.Result()
		if errors.Is(err, redis.Nil) {
			continue
		}
		if err != nil {
			return nil, apperr.Wrap(constant.AuthStateReadFailed, err)
		}
		var session utils.AuthSession
		if err := json.UnmarshalString(payload, &session); err != nil {
			return nil, apperr.Wrap(constant.AuthStateParseFailed, err)
		}
		if session.UserID == userID && session.ExpiresAt > now {
			records = append(records, authSessionRecord{SID: sids[i], Session: session})
		}
	}
	return records, nil
}

func (s *AuthService) getBlockInfo(ctx context.Context, userID uint) (*utils.AuthBlockInfo, error) {
	if s.cache == nil {
		return nil, nil
	}

	payload, err := s.cache.Get(ctx, fmt.Sprintf(constant.AuthBlockedKeyFormat, userID))
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil
		}
		return nil, apperr.Wrap(constant.AuthStateReadFailed, err)
	}

	var blockInfo utils.AuthBlockInfo
	if err := json.UnmarshalString(payload, &blockInfo); err != nil {
		return nil, apperr.Wrap(constant.AuthStateParseFailed, err)
	}
	return &blockInfo, nil
}

func (s *AuthService) clearBlockInfo(ctx context.Context, userID uint) error {
	if s.cache == nil {
		return nil
	}
	if err := s.cache.Delete(ctx, fmt.Sprintf(constant.AuthBlockedKeyFormat, userID)); err != nil {
		if errors.Is(err, redis.Nil) {
			return nil
		}
		return apperr.Wrap(constant.CommonInternal, err)
	}
	return nil
}

// 只有 SID 属于目标用户时才能删除设备详情。重复退出视作成功。
var removeAuthSession = redis.NewScript(`
if redis.call('ZREM', KEYS[1], ARGV[1]) == 1 then
    return redis.call('DEL', KEYS[2])
end
return 0
`)

// 先原子撤销整个账号的会话，随后批量清理设备详情。即使清理失败，遗留的
// 详情也无法通过续签脚本的成员校验，并会在原有 TTL 到期时释放。
var removeUserSessions = redis.NewScript(`
local sids = redis.call('ZRANGEBYSCORE', KEYS[1], '(' .. redis.call('TIME')[1], '+inf')
if ARGV[1] ~= '' then
    redis.call('SET', KEYS[2], ARGV[1], 'PX', ARGV[2])
end
redis.call('DEL', KEYS[1])
return sids
`)

func (s *AuthService) revokeAllSessions(ctx context.Context, userID uint, block *utils.AuthBlockInfo, ttl time.Duration) (int, error) {
	if err := s.requireAuthCache(); err != nil {
		return 0, err
	}

	var payload string
	if block != nil {
		var err error
		payload, err = json.MarshalString(block)
		if err != nil {
			return 0, apperr.Wrap(constant.CommonInternal, fmt.Errorf("序列化封禁状态失败: %w", err))
		}
	}
	keys := []string{userSessionsKey(userID), fmt.Sprintf(constant.AuthBlockedKeyFormat, userID)}
	sids, err := s.cache.RunScript(ctx, removeUserSessions, keys, payload, ttl.Milliseconds()).StringSlice()
	if err != nil {
		return 0, apperr.Wrap(constant.AuthStateReadFailed, err)
	}
	if len(sids) == 0 {
		return 0, nil
	}

	details := make([]string, len(sids))
	for i, sid := range sids {
		details[i] = fmt.Sprintf(constant.AuthSessionKeyFormat, sid)
	}
	pipe := s.cache.Pipeline()
	pipe.Del(ctx, details...)
	if _, err := pipe.Exec(ctx); err != nil {
		logger.WarnCtx(ctx, map[string]any{
			"action":  "auth_session_cleanup_failed",
			"user_id": userID,
			"error":   err.Error(),
		})
	}
	return len(sids), nil
}
