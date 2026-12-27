package database

import (
	"os"
	"slices"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestMigrateMealTipsPreservesEditsAndClears(t *testing.T) {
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

	err = db.Connection(func(conn *gorm.DB) error {
		conn = conn.Session(&gorm.Session{NewDB: true})
		for _, sql := range []string{
			"CREATE TEMPORARY TABLE meals (id INT PRIMARY KEY, tip TEXT)",
			"CREATE TEMPORARY TABLE system_configs (`key` VARCHAR(191), value TEXT, deleted_at DATETIME)",
			"INSERT INTO meals VALUES (1, NULL), (2, '已修改'), (3, NULL), (4, NULL)",
		} {
			if err := conn.Exec(sql).Error; err != nil {
				return err
			}
		}
		tips := `{"1":"  少辣\n加蛋  ","2":"原建议","3":false,"99":"无对应菜品"}`
		if err := conn.Exec("INSERT INTO system_configs VALUES ('mealTips', ?, NULL)", tips).Error; err != nil {
			return err
		}
		checkMigration := func(wantFirst string) error {
			if err := migrateMealTips(conn); err != nil {
				return err
			}
			var got []string
			if err := conn.Table("meals").Order("id").Pluck("tip", &got).Error; err != nil {
				return err
			}
			if !slices.Equal(got, []string{wantFirst, "已修改", "", ""}) {
				t.Fatalf("unexpected tips after migration: %q", got)
			}
			return nil
		}
		if err := checkMigration("少辣\n加蛋"); err != nil {
			return err
		}
		if err := conn.Exec("UPDATE meals SET tip = '' WHERE id = 1").Error; err != nil {
			return err
		}
		return checkMigration("")
	})
	if err != nil {
		t.Fatal(err)
	}
}
