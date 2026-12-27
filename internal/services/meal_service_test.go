package services

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"gorm.io/driver/mysql"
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

func TestMealDrawQueryUsesCurrentPeriod(t *testing.T) {
	db := newDryRunDB(t)
	columns := map[string]string{
		constant.MealLunch:  "lunch_available",
		constant.MealDinner: "dinner_available",
		constant.MealSupper: "supper_available",
	}
	for period, column := range columns {
		sql := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
			return mealDrawQuery(tx, 9, "三江东园", mealPeriod{name: period}, []uint{42, 30, 20}).Take(&models.Meal{})
		})
		for _, condition := range []string{
			"campus = '三江东园' AND enabled = true", column + " = true",
			"(meals.id = 42) ASC, (meals.id = 30) ASC, (meals.id = 20) ASC",
			"v.meal_id = meals.id AND v.user_id = 9 AND v.rating = -1", "RAND()",
		} {
			if !strings.Contains(sql, condition) {
				t.Errorf("%s: missing %s in %s", period, condition, sql)
			}
		}
		if strings.Count(sql, "_available =") != 1 {
			t.Errorf("unexpected availability constraints: %s", sql)
		}
	}
}

func TestMealDrawHistoryAndAvailability(t *testing.T) {
	dsn := os.Getenv("GOJXUST_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set GOJXUST_TEST_MYSQL_DSN for MySQL integration")
	}
	db, err := gorm.Open(mysql.Open(dsn))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.FixedZone("CST", 8*3600))
	err = db.Connection(func(conn *gorm.DB) error {
		for _, table := range []string{"meals", "meal_draws", "meal_votes"} {
			if err := conn.Exec("CREATE TEMPORARY TABLE test_" + table + " LIKE " + table).Error; err != nil {
				return err
			}
			if err := conn.Exec("ALTER TABLE test_" + table + " RENAME TO " + table).Error; err != nil {
				return err
			}
		}
		s := NewMealService(conn.Session(&gorm.Session{NewDB: true, NowFunc: func() time.Time { return now }}))
		ctx := t.Context()
		const campus = "三江东园"
		for _, name := range []string{"甲", "乙", "丙", "丁", "戊", "夜市"} {
			input := request.CreateMealRequest{Campus: campus, Name: name}
			if name == "夜市" {
				input.LunchAvailable = new(false)
				input.DinnerAvailable = new(false)
				input.SupperAvailable = new(true)
			}
			if _, err := s.Create(ctx, input); err != nil {
				return err
			}
		}
		// 甲乙丙是最近三次，丁是自己的差评，戊仅有其他用户的差评。
		if err := conn.Exec("INSERT INTO meal_draws (user_id,meal_id,period_start) VALUES (9,5,1),(9,1,2),(9,2,3),(9,3,4),(10,5,5)").Error; err != nil {
			return err
		}
		if err := conn.Exec("INSERT INTO meal_votes (user_id,meal_id,rating) VALUES (9,4,-1),(10,5,-1)").Error; err != nil {
			return err
		}
		draw := func(want string) {
			t.Helper()
			got, err := s.Draw(ctx, 9, request.DrawMealRequest{Campus: campus})
			if err != nil || got == nil || got.Meal == nil || got.Name != want {
				t.Fatalf("want %s, got %+v, err=%v", want, got, err)
			}
		}
		draw("戊")
		draw("戊")
		if err := s.SetStatus(ctx, 4, request.SetMealStatusRequest{Enabled: new(false)}); err != nil {
			return err
		}
		if err := s.SetStatus(ctx, 1, request.SetMealStatusRequest{MealAvailability: request.MealAvailability{DinnerAvailable: new(false)}}); err != nil {
			return err
		}
		now = now.Add(6 * time.Hour)
		draw("乙") // 剩下乙丙戊，优先最久没抽到的乙。
		now = now.Add(5 * time.Hour)
		draw("夜市")
		now = now.Add(2 * time.Hour)
		draw("夜市")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
