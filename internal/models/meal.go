package models

import "time"

type Meal struct {
	ID       uint   `gorm:"primaryKey" json:"id"`
	Campus   string `gorm:"size:16;not null;uniqueIndex:uk_meal;index:idx_meal_pool" json:"campus"`
	Name     string `gorm:"size:64;not null;uniqueIndex:uk_meal" json:"name"`
	Location string `gorm:"size:100;not null;uniqueIndex:uk_meal" json:"location"`
	Tip      string `gorm:"type:text;comment:同学建议" json:"tip"`
	Enabled  bool   `gorm:"not null;index:idx_meal_pool" json:"enabled"`
	// 指针区分未设置和显式关闭，避免 GORM 在创建时把 false 替换成默认值。
	LunchAvailable  *bool     `gorm:"not null;default:true;comment:是否供应午餐" json:"lunch_available"`
	DinnerAvailable *bool     `gorm:"not null;default:true;comment:是否供应晚餐" json:"dinner_available"`
	SupperAvailable bool      `gorm:"not null;default:false;comment:是否供应夜宵" json:"supper_available"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// 旧记录的 PeriodStart 允许为空，同一用户的新记录按餐次起始时间去重。
type MealDraw struct {
	ID          uint      `gorm:"primaryKey"`
	UserID      uint      `gorm:"type:int unsigned;not null;index:idx_meal_history;uniqueIndex:uk_user_meal_period;index:idx_meal_daily_users,priority:2"`
	PeriodStart *int64    `gorm:"uniqueIndex:uk_user_meal_period;comment:北京时间餐次起点的Unix秒数"`
	MealID      uint      `gorm:"not null"`
	CreatedAt   time.Time `gorm:"index:idx_meal_daily_users,priority:1"`
}

// 同一个用户重复抽到同一道菜时共享一票。
type MealVote struct {
	MealID    uint `gorm:"primaryKey;autoIncrement:false"`
	UserID    uint `gorm:"type:int unsigned;primaryKey;autoIncrement:false"`
	Rating    int8 `gorm:"not null;index:idx_meal_vote_rating;comment:1好吃 -1不好吃"`
	UpdatedAt time.Time
}
