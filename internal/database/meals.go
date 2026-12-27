package database

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

//go:embed meals.csv
var mealCSV []byte

// 新增列后只有旧菜品的 tip 为 NULL。空字符串表示无建议或已手动清空。
func migrateMealTips(db *gorm.DB) error {
	var ids []uint
	err := db.Model(&models.Meal{}).Where("tip IS NULL").Order("id").Pluck("id", &ids).Error
	if err != nil || len(ids) == 0 {
		return err
	}

	// 保留原配置供旧版小程序读取。按旧客户端的规则，只接受以菜品 ID 为键的字符串。
	var config models.SystemConfig
	result := db.Where("`key` = ?", "mealTips").Limit(1).Find(&config)
	if result.Error != nil {
		return result.Error
	}
	var tips map[string]any
	if result.RowsAffected > 0 {
		if err := json.Unmarshal([]byte(config.Value), &tips); err != nil {
			logger.Warnf("无法解析 mealTips，保留原配置供修正后重试: %v", err)
			return nil
		}
	}

	return db.Transaction(func(tx *gorm.DB) error {
		for _, id := range ids {
			tip, _ := tips[strconv.FormatUint(uint64(id), 10)].(string)
			tip = strings.TrimSpace(tip)
			if tip == "" {
				continue
			}
			if err := tx.Model(&models.Meal{}).Where("id = ? AND tip IS NULL", id).UpdateColumn("tip", tip).Error; err != nil {
				return err
			}
		}
		return tx.Model(&models.Meal{}).Where("tip IS NULL").UpdateColumn("tip", "").Error
	})
}

// 仅在空表上初始化。多个实例同时启动时，唯一索引避免重复入库。
func seedMeals(db *gorm.DB) error {
	var existing []models.Meal
	if err := db.Select("id").Limit(1).Find(&existing).Error; err != nil || len(existing) > 0 {
		return err
	}
	reader := csv.NewReader(bytes.NewReader(mealCSV))
	reader.FieldsPerRecord = 4
	rows, err := reader.ReadAll()
	if err != nil {
		return fmt.Errorf("read meals.csv: %w", err)
	}
	if len(rows) < 2 {
		return fmt.Errorf("meals.csv contains no meals")
	}
	meals := make([]models.Meal, 0, len(rows)-1)
	for i, row := range rows[1:] {
		supperAvailable, err := strconv.ParseBool(row[3])
		if err != nil {
			return fmt.Errorf("meals.csv line %d: invalid supper_available: %w", i+2, err)
		}
		meals = append(meals, models.Meal{
			Campus:          row[0],
			Name:            row[1],
			Location:        row[2],
			Enabled:         true,
			LunchAvailable:  new(!strings.Contains(row[2], "夜市")),
			SupperAvailable: supperAvailable,
		})
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&meals).Error
}
