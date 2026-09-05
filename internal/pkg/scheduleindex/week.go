package scheduleindex

import (
	"strings"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
)

func SplitTeachers(teacherText string) []string {
	text := strings.TrimSpace(teacherText)
	if text == "" {
		return nil
	}
	parts := strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == '，' || r == '、'
	})
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if _, ok := seen[part]; ok {
			continue
		}
		seen[part] = struct{}{}
		out = append(out, part)
	}
	return out
}

func CurrentWeek(startDate *time.Time, weekCount int, now time.Time) int {
	if startDate == nil {
		return 0
	}
	if weekCount <= 0 {
		weekCount = constant.ScheduleMaxWeek
	}
	loc := now.Location()
	start := time.Date(startDate.Year(), startDate.Month(), startDate.Day(), 0, 0, 0, 0, loc)
	nowDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	if nowDay.Before(start) {
		return 0
	}
	days := int(nowDay.Sub(start).Hours() / 24)
	week := days/7 + 1
	if week < 1 || week > weekCount || week > constant.ScheduleMaxWeek {
		return 0
	}
	return week
}

func WeekBit(week int) uint32 {
	if week < 1 || week > constant.ScheduleMaxWeek {
		return 0
	}
	return 1 << (week - 1)
}
