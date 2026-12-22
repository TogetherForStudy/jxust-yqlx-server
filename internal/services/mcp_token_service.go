package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type MCPTokenService struct {
	cfg *config.Config
	db  *gorm.DB
}

func NewMCPTokenService(cfg *config.Config, db *gorm.DB) *MCPTokenService {
	return &MCPTokenService{cfg: cfg, db: db}
}

// 轮转与全部撤销锁定同一用户行，即使首次签发没有旧凭证也能跨实例串行处理。
func (s *MCPTokenService) replaceTokens(ctx context.Context, userID uint, replacement *models.MCPToken) (int, error) {
	var count int64
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user models.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ?", userID).Take(&user).Error; err != nil {
			return err
		}
		deleted := tx.Where("user_id = ?", userID).Delete(&models.MCPToken{})
		if deleted.Error != nil {
			return deleted.Error
		}
		count = deleted.RowsAffected
		if replacement != nil {
			return tx.Create(replacement).Error
		}
		return nil
	})
	if err != nil {
		return 0, apperr.Wrap(constant.CommonInternal, fmt.Errorf("更新 MCP Token 失败: %w", err))
	}
	return int(count), nil
}

// Create 签发专属 sk- 风格的 MCP API Key 并持久化到 MySQL
func (s *MCPTokenService) Create(ctx context.Context, userID uint, req *request.CreateMCPTokenRequest) (*response.MCPTokenCreatedResponse, error) {
	if s == nil || s.db == nil {
		return nil, apperr.New(constant.CommonInternal)
	}
	if userID == 0 {
		return nil, apperr.New(constant.AuthMissingUserContext)
	}
	if req == nil {
		req = &request.CreateMCPTokenRequest{}
	}

	name, err := normalizeMCPTokenName(req.Name)
	if err != nil {
		return nil, err
	}

	// 生成 sk-yqlx- 风格的 API Key 及其 SHA256 哈希值
	plainKey, keyHash, tokenID, err := utils.GenerateMCPApiKey()
	if err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("生成 MCP Key 失败: %w", err))
	}

	// 持久化到 MySQL 数据库
	record := models.MCPToken{
		UserID:    userID,
		TokenID:   tokenID,
		Name:      name,
		KeyHash:   keyHash,
		KeyPrefix: utils.MCPKeyPrefix,
	}
	if _, err := s.replaceTokens(ctx, userID, &record); err != nil {
		return nil, err
	}

	logger.InfoCtx(ctx, map[string]any{
		"action":   "mcp_token_created",
		"user_id":  userID,
		"token_id": record.TokenID,
		"name":     record.Name,
	})

	return &response.MCPTokenCreatedResponse{
		Token:     plainKey,
		TokenID:   record.TokenID,
		Name:      record.Name,
		MCPURL:    s.cfg.MCPEndpointURL(),
		ExpiresAt: 0, // 永久有效
	}, nil
}

// List 列出当前用户的有效 MCP Token
func (s *MCPTokenService) List(ctx context.Context, userID uint) ([]response.MCPTokenSummaryResponse, error) {
	if s == nil || s.db == nil {
		return nil, apperr.New(constant.CommonInternal)
	}

	var tokens []models.MCPToken
	if err := s.db.WithContext(ctx).Where("user_id = ?", userID).Order("id desc").Find(&tokens).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询 MCP Token 列表失败: %w", err))
	}

	out := make([]response.MCPTokenSummaryResponse, 0, len(tokens))
	for _, t := range tokens {
		out = append(out, response.MCPTokenSummaryResponse{
			TokenID:   t.TokenID,
			Name:      t.Name,
			IssuedAt:  t.CreatedAt.UTC().Unix(),
			ExpiresAt: 0,
		})
	}
	return out, nil
}

// Revoke 撤销指定 Token
func (s *MCPTokenService) Revoke(ctx context.Context, userID uint, tokenID string) error {
	if s == nil || s.db == nil {
		return apperr.New(constant.CommonInternal)
	}
	tokenID = strings.TrimSpace(tokenID)
	if tokenID == "" {
		return apperr.New(constant.MCPTokenNotFound)
	}

	result := s.db.WithContext(ctx).Where("token_id = ? AND user_id = ?", tokenID, userID).Delete(&models.MCPToken{})
	if result.Error != nil {
		return apperr.Wrap(constant.CommonInternal, result.Error)
	}
	if result.RowsAffected == 0 {
		return apperr.New(constant.MCPTokenNotFound)
	}

	logger.InfoCtx(ctx, map[string]any{
		"action":   "mcp_token_revoked",
		"user_id":  userID,
		"token_id": tokenID,
	})
	return nil
}

// RevokeAll 撤销该用户的所有 Token
func (s *MCPTokenService) RevokeAll(ctx context.Context, userID uint) (int, error) {
	if s == nil || s.db == nil {
		return 0, apperr.New(constant.CommonInternal)
	}
	return s.replaceTokens(ctx, userID, nil)
}

// VerifyAndLookup 始终按唯一索引查有效凭证，撤销提交后立即生效。
func (s *MCPTokenService) VerifyAndLookup(ctx context.Context, plainKey string) (*models.MCPToken, error) {
	if s == nil || s.db == nil {
		return nil, apperr.New(constant.CommonInternal)
	}
	plainKey = strings.TrimSpace(plainKey)
	if plainKey == "" {
		return nil, apperr.New(constant.MCPTokenInvalid)
	}

	keyHash := utils.HashMCPKey(plainKey)

	var record models.MCPToken
	if err := s.db.WithContext(ctx).Where("key_hash = ?", keyHash).First(&record).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.New(constant.MCPTokenInvalid)
		}
		return nil, apperr.Wrap(constant.AuthStateReadFailed, err)
	}

	// 限制活跃凭证的使用时间写入频率。
	now := time.Now().UTC()
	if record.LastUsedAt == nil || now.Sub(*record.LastUsedAt) >= time.Minute {
		go func(id uint) {
			_ = s.db.Model(&models.MCPToken{}).Where("id = ?", id).
				Where("last_used_at IS NULL OR last_used_at <= ?", now.Add(-time.Minute)).
				Update("last_used_at", now).Error
		}(record.ID)
	}

	return &record, nil
}

// Lookup 通过 tokenID 查询 Token 记录
func (s *MCPTokenService) Lookup(ctx context.Context, tokenID string) (*models.MCPToken, error) {
	if s == nil || s.db == nil {
		return nil, apperr.New(constant.CommonInternal)
	}
	tokenID = strings.TrimSpace(tokenID)
	if tokenID == "" {
		return nil, apperr.New(constant.MCPTokenNotFound)
	}

	var record models.MCPToken
	if err := s.db.WithContext(ctx).Where("token_id = ?", tokenID).First(&record).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.New(constant.MCPTokenNotFound)
		}
		return nil, apperr.Wrap(constant.AuthStateReadFailed, err)
	}

	return &record, nil
}

func normalizeMCPTokenName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "mcp", nil
	}
	if utf8.RuneCountInString(name) > 32 {
		return "", apperr.Wrap(constant.CommonBadRequest, fmt.Errorf("Token 名称不能超过 32 个字符"))
	}
	return name, nil
}
