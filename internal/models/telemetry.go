package models

import "time"

// TelemetryDailyMetric 零隐私遥测日聚合表（不存储任何用户标识、IP 或自由文本）
type TelemetryDailyMetric struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	StatDate  time.Time `gorm:"type:date;not null;uniqueIndex:uniq_telemetry_daily,priority:1" json:"stat_date"`
	Event     string    `gorm:"type:varchar(64);not null;uniqueIndex:uniq_telemetry_daily,priority:2" json:"event"`
	MetricKey string    `gorm:"type:varchar(64);not null;uniqueIndex:uniq_telemetry_daily,priority:3" json:"metric_key"`
	Dimension string    `gorm:"type:varchar(128);not null;uniqueIndex:uniq_telemetry_daily,priority:4" json:"dimension"`
	Count     int64     `gorm:"not null;default:0" json:"count"`
	ValueSum  int64     `gorm:"not null;default:0" json:"value_sum"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (TelemetryDailyMetric) TableName() string {
	return "telemetry_daily_metrics"
}
