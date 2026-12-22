package services

import (
	"context"
	"errors"
	"testing"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"
	"gorm.io/gorm"
)

func TestMCPTokenRevocationFailure(t *testing.T) {
	db := newDryRunDB(t)
	deleteErr := errors.New("revoke failed")
	err := db.Callback().Delete().Before("gorm:delete").Register("test:fail_revoke", func(tx *gorm.DB) {
		tx.AddError(deleteErr)
	})
	if err != nil {
		t.Fatal(err)
	}
	svc := NewMCPTokenService(&config.Config{}, db)
	ctx := context.Background()
	if err := svc.Revoke(ctx, 7, "token-id"); !errors.Is(err, deleteErr) {
		t.Fatalf("Revoke: %v", err)
	}
	if count, err := svc.RevokeAll(ctx, 7); count != 0 || !errors.Is(err, deleteErr) {
		t.Fatalf("RevokeAll: count=%d err=%v", count, err)
	}
	if issued, err := svc.Create(ctx, 7, nil); issued != nil || !errors.Is(err, deleteErr) {
		t.Fatalf("rotation should abort on revoke failure: %v", err)
	}
}

func TestNormalizeMCPTokenName(t *testing.T) {
	got, err := normalizeMCPTokenName("  ")
	if err != nil || got != "mcp" {
		t.Fatalf("empty: got %q err %v", got, err)
	}
	got, err = normalizeMCPTokenName(" cursor ")
	if err != nil || got != "cursor" {
		t.Fatalf("trim: got %q err %v", got, err)
	}
	if _, err := normalizeMCPTokenName(string(make([]rune, 33))); err == nil {
		t.Fatal("expected too-long name to fail")
	}
}

func TestMCPEndpointURL(t *testing.T) {
	got := (&config.Config{MCPHost: "mcp.ntrun.com"}).MCPEndpointURL()
	if got != "https://mcp.ntrun.com/api/mcp" {
		t.Fatalf("dedicated host: %s", got)
	}
	got = (&config.Config{Host: "localhost:8085", Scheme: "http"}).MCPEndpointURL()
	if got != "http://localhost:8085/api/mcp" {
		t.Fatalf("fallback host: %s", got)
	}
	got = (&config.Config{MCPHost: "mcp.ntrun.com", MCPScheme: "http"}).MCPEndpointURL()
	if got != "http://mcp.ntrun.com/api/mcp" {
		t.Fatalf("custom scheme: %s", got)
	}
}

func TestGenerateMCPApiKey(t *testing.T) {
	plainKey, keyHash, tokenID, err := utils.GenerateMCPApiKey()
	if err != nil {
		t.Fatalf("generate failed: %v", err)
	}
	if plainKey == "" || keyHash == "" || tokenID == "" {
		t.Fatalf("empty fields: key=%s, hash=%s, id=%s", plainKey, keyHash, tokenID)
	}
	if len(plainKey) <= len(utils.MCPKeyPrefix) {
		t.Fatalf("key too short: %s", plainKey)
	}
	if utils.HashMCPKey(plainKey) != keyHash {
		t.Fatalf("hash mismatch: got %s, expected %s", utils.HashMCPKey(plainKey), keyHash)
	}
}
