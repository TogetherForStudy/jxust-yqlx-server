package services

import (
	"math"
	"strings"
	"testing"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"gorm.io/gorm"
)

func TestResolveFailRateSearchWindow(t *testing.T) {
	tests := []struct {
		name           string
		page           int
		size           int
		wantOffset     int
		wantLimit      int
		wantSize       int
		wantOutOfRange bool
	}{
		{
			name:       "defaults when non-positive",
			page:       0,
			size:       0,
			wantOffset: 0,
			wantLimit:  10,
			wantSize:   10,
		},
		{
			name:       "top 50 in single page",
			page:       1,
			size:       50,
			wantOffset: 0,
			wantLimit:  50,
			wantSize:   50,
		},
		{
			name:       "oversized page size clamped to 50",
			page:       1,
			size:       100,
			wantOffset: 0,
			wantLimit:  50,
			wantSize:   50,
		},
		{
			name:       "last valid page of 10",
			page:       5,
			size:       10,
			wantOffset: 40,
			wantLimit:  10,
			wantSize:   10,
		},
		{
			name:       "partial boundary window truncated to remaining",
			page:       2,
			size:       30,
			wantOffset: 30,
			wantLimit:  20,
			wantSize:   30,
		},
		{
			name:           "page 6 of 10 out of range",
			page:           6,
			size:           10,
			wantOffset:     50,
			wantLimit:      0,
			wantSize:       10,
			wantOutOfRange: true,
		},
		{
			name:           "page 2 of 50 out of range",
			page:           2,
			size:           50,
			wantOffset:     50,
			wantLimit:      0,
			wantSize:       50,
			wantOutOfRange: true,
		},
		{
			name:           "huge page prevented from overflowing",
			page:           math.MaxInt / 2,
			size:           50,
			wantLimit:      0,
			wantSize:       50,
			wantOutOfRange: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			offset, limit, _, clampedSize, outOfRange := resolveFailRateSearchWindow(tc.page, tc.size)
			if outOfRange != tc.wantOutOfRange {
				t.Fatalf("outOfRange = %v, want %v", outOfRange, tc.wantOutOfRange)
			}
			if limit != tc.wantLimit {
				t.Fatalf("limit = %d, want %d", limit, tc.wantLimit)
			}
			if clampedSize != tc.wantSize {
				t.Fatalf("clampedSize = %d, want %d", clampedSize, tc.wantSize)
			}
			if !tc.wantOutOfRange && offset != tc.wantOffset {
				t.Fatalf("offset = %d, want %d", offset, tc.wantOffset)
			}
		})
	}
}

func TestEscapeFailRateLike(t *testing.T) {
	cases := map[string]string{
		"高等数学": "%高等数学%",
		"%":    "%!%%",
		"_":    "%!_%",
		"a%b_c!": "%a!%b!_c!!%",
	}
	for input, want := range cases {
		if got := escapeFailRateLike(input); got != want {
			t.Errorf("escapeFailRateLike(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestBuildFailRateSearchQuery(t *testing.T) {
	db := newDryRunDB(t)

	blankSQL := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
		return buildFailRateSearchQuery(tx, "   ").Find(&[]models.FailRate{})
	})
	if strings.Contains(blankSQL, "LIKE") {
		t.Fatalf("blank keyword should not add LIKE clause, got: %s", blankSQL)
	}

	wildcardSQL := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
		return buildFailRateSearchQuery(tx, " %_ ").Find(&[]models.FailRate{})
	})
	if !strings.Contains(wildcardSQL, "course_name LIKE '%!%!_%' ESCAPE '!'") {
		t.Fatalf("wildcard keyword should be trimmed and escaped, got: %s", wildcardSQL)
	}
}
