package services

import (
	"context"
	"testing"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
)

type homePermissionCache struct {
	cache.Cache
	reads int
}

func (c *homePermissionCache) Get(context.Context, string) (string, error) {
	c.reads++
	return `{"permission_tags":["countdown"]}`, nil
}

func TestHomeOverviewChecksEachSectionOnce(t *testing.T) {
	db := newDryRunDB(t)
	permissions := &homePermissionCache{}
	// 不具备权限的卡片不能调用对应服务，即使其他卡片允许访问。
	home := NewHomeService(&RBACService{cache: permissions}, nil, nil, NewCountdownService(db), NewMealService(db))
	ctx := context.Background()
	result, err := home.Overview(ctx, 12, []string{"meal", "notifications", "countdowns", "tasks"})
	if err != nil {
		t.Fatal(err)
	}
	if permissions.reads != 1 || result.Meal == nil || result.Countdowns == nil || *result.Countdowns == nil {
		t.Fatalf("expected one snapshot, current meal and an empty countdown list: %+v", result)
	}
	if result.Tasks != nil || result.Notifications != nil || len(result.Errors) != 2 ||
		result.Errors["tasks"] != constant.CommonForbidden || result.Errors["notifications"] != constant.CommonForbidden {
		t.Fatalf("unexpected permission filtering: %+v", result)
	}

	result, err = home.Overview(ctx, 12, []string{"meal"})
	if err != nil || permissions.reads != 1 || result.Meal == nil || result.Countdowns != nil || len(result.Errors) != 0 {
		t.Fatalf("meal-only request should skip permissions and other sections: %+v, %v", result, err)
	}
}

func TestHomeOverviewRejectsInvalidInputBeforeLoading(t *testing.T) {
	home := &HomeService{}
	ctx := context.Background()
	for _, sections := range [][]string{nil, {""}, {"tasks", "tasks"}, {"meal", "unknown"}} {
		if _, err := home.Overview(ctx, 1, sections); apperr.FromError(err).Code != constant.CommonBadRequest {
			t.Fatalf("expected bad request for %v, got %v", sections, err)
		}
	}
	if _, err := home.Overview(ctx, 0, []string{"meal"}); apperr.FromError(err).Code != constant.CommonUnauthorized {
		t.Fatalf("expected authentication error, got %v", err)
	}
}
