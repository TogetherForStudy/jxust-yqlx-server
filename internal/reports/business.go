// Package reports provides the same read-only business snapshot for web and CLI exports.
package reports

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"
	"gorm.io/gorm"
)

func DateRange(start, end string) (time.Time, time.Time, error) {
	loc := utils.GetChinaLocation()
	from, err := time.ParseInLocation(time.DateOnly, start, loc)
	if err != nil || from.Year() < 1000 {
		return time.Time{}, time.Time{}, fmt.Errorf("开始日期无效")
	}
	through, err := time.ParseInLocation(time.DateOnly, end, loc)
	if err != nil || through.Before(from) || through.Sub(from) > 365*24*time.Hour {
		return time.Time{}, time.Time{}, fmt.Errorf("日期范围需为 1 至 366 天")
	}
	return from, through, nil
}

func ReadBusiness(ctx context.Context, db *gorm.DB, start, end string, summaryOnly bool) (*Business, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	data := &Business{From: start, Through: end}
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return data.read(tx, summaryOnly)
	}, &sql.TxOptions{ReadOnly: true})
	return data, err
}

type Business struct {
	From    string `json:"from"`
	Through string `json:"through"`
	LogDir  string `json:"log_dir,omitempty"`
	Active  int64  `json:"active"`
	Days    []struct {
		Day    string `json:"day"`
		Active int    `json:"active"`
	} `json:"days"`
	Signups []struct {
		Day      string `json:"day"`
		NewUsers int    `json:"new_users"`
	} `json:"signups"`
	Events []struct {
		Day       string `json:"day"`
		Event     string `json:"event"`
		MetricKey string `json:"metric_key"`
		Dimension string `json:"dimension"`
		Count     int64  `json:"count"`
		ValueSum  int64  `json:"value_sum"`
	} `json:"events"`
	Projects []struct {
		ID   uint   `json:"id"`
		Name string `json:"name"`
	} `json:"projects"`
	Questions []struct {
		ID        uint `json:"id"`
		ProjectID uint `json:"project_id"`
	} `json:"questions"`
}

func (b *Business) read(tx *gorm.DB, summaryOnly bool) error {
	from, through := b.From, b.Through
	active := tx.Table("user_activities").Where("date BETWEEN ? AND ?", from, through)
	if err := active.Session(&gorm.Session{}).Distinct("user_id").Count(&b.Active).Error; err != nil {
		return err
	}
	if err := active.Select("CAST(date AS CHAR) AS day, COUNT(DISTINCT user_id) AS active").Group("date").Scan(&b.Days).Error; err != nil {
		return err
	}
	if err := tx.Table("users").Select("CAST(DATE(created_at) AS CHAR) AS day, COUNT(*) AS new_users").
		Where("created_at >= ? AND created_at < DATE_ADD(?, INTERVAL 1 DAY)", from, through).
		Group("day").Scan(&b.Signups).Error; err != nil {
		return err
	}
	events := tx.Table("telemetry_daily_metrics").Select("CAST(stat_date AS CHAR) AS day, event, metric_key, dimension, count, value_sum").
		Where("stat_date BETWEEN ? AND ?", from, through)
	if summaryOnly {
		return events.Where("event = ? AND metric_key IN (?, ?)", constant.TelemetryEventReviewSessionSummary,
			constant.TelemetryMetricMode, constant.TelemetryMetricSummary).Scan(&b.Events).Error
	}
	if err := events.Order("stat_date,event,metric_key,dimension").Scan(&b.Events).Error; err != nil {
		return err
	}
	if err := tx.Table("question_projects").Select("id,name").Scan(&b.Projects).Error; err != nil {
		return err
	}
	// Read only the ID mapping at export time so the worker needs no extra queries.
	return tx.Table("questions").Select("id,project_id").Scan(&b.Questions).Error
}
