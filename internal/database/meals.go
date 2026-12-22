package database

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"fmt"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

//go:embed meals.csv
var mealCSV []byte

// 仅在空表上初始化。多个实例同时启动时，唯一索引避免重复入库。
func seedMeals(db *gorm.DB) error {
	var existing []models.Meal
	if err := db.Select("id").Limit(1).Find(&existing).Error; err != nil || len(existing) > 0 {
		return err
	}
	reader := csv.NewReader(bytes.NewReader(mealCSV))
	reader.FieldsPerRecord = 3
	rows, err := reader.ReadAll()
	if err != nil {
		return fmt.Errorf("read meals.csv: %w", err)
	}
	if len(rows) < 2 {
		return fmt.Errorf("meals.csv contains no meals")
	}
	meals := make([]models.Meal, 0, len(rows)-1)
	for _, row := range rows[1:] {
		meals = append(meals, models.Meal{Campus: row[0], Name: row[1], Location: row[2], Enabled: true})
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&meals).Error
}
