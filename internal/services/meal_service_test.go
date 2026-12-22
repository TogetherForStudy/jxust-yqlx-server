package services

import (
	"testing"
	"time"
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
