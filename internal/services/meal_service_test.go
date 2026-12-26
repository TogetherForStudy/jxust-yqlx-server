package services

import (
	"strings"
	"testing"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"gorm.io/gorm"
)

func TestMealPeriodAtBeijingBoundaries(t *testing.T) {
	for _, test := range []struct {
		utc   string
		name  string
		start string
		end   string
	}{
		{"2026-12-31T07:59:59Z", "午餐", "12-31 06:00", "12-31 16:00"},
		{"2026-12-31T08:00:00Z", "晚餐", "12-31 16:00", "12-31 21:00"},
		{"2026-12-31T12:59:59Z", "晚餐", "12-31 16:00", "12-31 21:00"},
		{"2026-12-31T13:00:00Z", "夜宵", "12-31 21:00", "01-01 06:00"},
		{"2026-12-31T16:00:00Z", "夜宵", "12-31 21:00", "01-01 06:00"},
		{"2026-12-31T21:59:59Z", "夜宵", "12-31 21:00", "01-01 06:00"},
		{"2026-12-31T22:00:00Z", "午餐", "01-01 06:00", "01-01 16:00"},
	} {
		now, err := time.Parse(time.RFC3339, test.utc)
		if err != nil {
			t.Fatal(err)
		}
		period := mealPeriodAt(now)
		if period.name != test.name || period.start.Format("01-02 15:04") != test.start || period.end.Format("01-02 15:04") != test.end {
			t.Errorf("%s: got %s [%s, %s), want %s [%s, %s)", test.utc, period.name, period.start, period.end, test.name, test.start, test.end)
		}
	}
}

func TestMealDrawQueryFiltersOnlySupper(t *testing.T) {
	db := newDryRunDB(t)
	req := request.DrawMealRequest{Campus: "三江东园", PreviousID: 42}
	for _, period := range []string{constant.MealLunch, constant.MealDinner, constant.MealSupper} {
		sql := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
			return mealDrawQuery(tx, req, mealPeriod{name: period}).Take(&models.Meal{})
		})
		if !strings.Contains(sql, "campus = '三江东园' AND enabled = true") || !strings.Contains(sql, "(id = 42) ASC, RAND()") {
			t.Errorf("%s: missing campus, enabled or previous meal constraint: %s", period, sql)
		}
		if strings.Contains(sql, "supper_available = true") != (period == constant.MealSupper) {
			t.Errorf("%s: unexpected supper availability condition: %s", period, sql)
		}
	}
}
