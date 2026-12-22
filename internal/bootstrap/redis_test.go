package bootstrap

import (
	"context"
	"errors"
	"testing"
)

type existsMapCache struct {
	keys map[string]bool
	err  error
}

func (c existsMapCache) Exists(_ context.Context, key string) (bool, error) {
	if c.err != nil {
		return false, c.err
	}
	return c.keys[key], nil
}

func TestProjectsMissingUsageKeys(t *testing.T) {
	ctx := context.Background()
	ids := []uint{1, 2, 3}

	got := projectsMissingUsageKeys(ctx, existsMapCache{keys: map[string]bool{
		"project:usage:1": true,
		"project:usage:3": true,
	}}, ids)
	if len(got) != 1 || got[0] != 2 {
		t.Fatalf("partial cache: got %v want [2]", got)
	}

	got = projectsMissingUsageKeys(ctx, existsMapCache{keys: map[string]bool{
		"project:usage:1": true,
		"project:usage:2": true,
		"project:usage:3": true,
	}}, ids)
	if len(got) != 0 {
		t.Fatalf("all cached: got %v want empty", got)
	}

	got = projectsMissingUsageKeys(ctx, existsMapCache{keys: map[string]bool{}}, ids)
	if len(got) != 3 {
		t.Fatalf("none cached: got %v want 3 ids", got)
	}

	got = projectsMissingUsageKeys(ctx, existsMapCache{err: errors.New("redis down")}, ids)
	if len(got) != 3 {
		t.Fatalf("exists error should treat as missing, got %v", got)
	}

	if projectsMissingUsageKeys(ctx, nil, ids) != nil {
		t.Fatalf("nil cache should return nil")
	}
}
