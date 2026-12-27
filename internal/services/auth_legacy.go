package services

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"

	json "github.com/bytedance/sonic"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
)

// 只读过渡入口。旧 JWT 必须对应签发 JWT 时就存在的设备，新登录没有旧 JTI 或过渡窗口。
type legacyClaims struct {
	UserID       uint   `json:"user_id"`
	SID          string `json:"sid"`
	TokenType    string `json:"token_type"`
	SessionBound bool   `json:"sb"`
	jwt.RegisteredClaims
}

func (s *AuthService) legacySession(ctx context.Context, raw, kind string) (authSessionRecord, constant.ResCode) {
	var empty authSessionRecord
	invalid, wrongType := constant.AuthInvalidToken, constant.AuthInvalidTokenType
	if kind == constant.AuthTokenTypeRefresh {
		invalid, wrongType = constant.AuthRefreshTokenInvalid, constant.AuthRefreshTokenTypeInvalid
	}
	if s.cfg == nil || strings.Count(raw, ".") != 2 {
		return empty, invalid
	}
	secret := s.cfg.JWTSecret
	if kind == constant.AuthTokenTypeRefresh && s.cfg.RefreshTokenSecret != "" {
		secret = s.cfg.RefreshTokenSecret
	}
	if secret == "" {
		return empty, invalid
	}

	var claims legacyClaims
	_, err := jwt.ParseWithClaims(raw, &claims, func(*jwt.Token) (any, error) {
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired(), jwt.WithIssuedAt())
	if err != nil {
		return empty, invalid
	}
	if claims.TokenType != kind {
		return empty, wrongType
	}
	if claims.UserID == 0 || claims.SID == "" || claims.ID == "" || claims.IssuedAt == nil {
		if kind == constant.AuthTokenTypeAccess {
			return empty, constant.AuthInvalidTokenClaims
		}
		return empty, invalid
	}

	// 更早的版本曾独立写入退出标记，避免把已经撤销的设备迁入新会话。
	pipe := s.cache.Pipeline()
	blocked := pipe.Exists(ctx, fmt.Sprintf(constant.AuthBlockedKeyFormat, claims.UserID))
	revoked := pipe.Exists(ctx, fmt.Sprintf(constant.AuthRevokedSessionKeyFormat, claims.SID))
	detail := pipe.Get(ctx, fmt.Sprintf(constant.AuthSessionKeyFormat, claims.SID))
	expiry := pipe.ZScore(ctx, userSessionsKey(claims.UserID), claims.SID)
	cutoff := pipe.Get(ctx, fmt.Sprintf(constant.AuthRevokedBeforeKeyFormat, claims.UserID))
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return empty, constant.AuthStateReadFailed
	}
	if blocked.Val() > 0 {
		return empty, constant.AuthAccountBlocked
	}
	now := time.Now().Unix()
	if expiry.Val() <= float64(now) || errors.Is(detail.Err(), redis.Nil) {
		return empty, constant.AuthSessionInvalid
	}
	if !claims.SessionBound {
		if revoked.Val() > 0 {
			return empty, constant.AuthSessionInvalid
		}
		if cutoff.Err() == nil {
			at, err := strconv.ParseInt(cutoff.Val(), 10, 64)
			if err != nil {
				return empty, constant.AuthStateParseFailed
			}
			if claims.IssuedAt.Unix() <= at {
				return empty, constant.AuthSessionInvalid
			}
		}
	}

	var session utils.AuthSession
	if err := json.UnmarshalString(detail.Val(), &session); err != nil {
		return empty, constant.AuthStateParseFailed
	}
	if session.UserID != claims.UserID || session.ExpiresAt <= now {
		return empty, constant.AuthSessionInvalid
	}
	if kind == constant.AuthTokenTypeRefresh {
		if session.LegacyRefreshJTI != claims.ID || session.RefreshHash != "" {
			return empty, constant.AuthRefreshTokenExpired
		}
	} else if session.LegacyRefreshJTI == "" && session.LegacyAccessUntil <= now {
		return empty, constant.AuthSessionInvalid
	}
	return authSessionRecord{SID: claims.SID, Session: session}, constant.SuccessCode
}
