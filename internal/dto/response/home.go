package response

import (
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
)

// 未请求或失败的分组省略，成功但没有数据的列表返回 []。
type HomeOverview struct {
	Notifications *[]HomeNotification         `json:"notifications,omitempty"`
	Tasks         *HomeTasks                  `json:"tasks,omitempty"`
	Countdowns    *[]CountdownResponse        `json:"countdowns,omitempty"`
	Meal          *MealDrawStatus             `json:"meal,omitempty"`
	Errors        map[string]constant.ResCode `json:"errors,omitempty"`
}

type HomeNotification struct {
	ID          uint          `json:"id"`
	Title       string        `json:"title"`
	IsPinned    bool          `json:"is_pinned"`
	HasSchedule bool          `json:"has_schedule"`
	Deadline    *HomeDeadline `json:"deadline,omitempty" gorm:"serializer:json"`
	PublishedAt time.Time     `json:"published_at"`
	ViewCount   uint          `json:"view_count"`
}

// HomeDeadline 仅用于只有一个时间段的通知。
type HomeDeadline struct {
	EndDate  string `json:"end_date"`
	EndTime  string `json:"end_time"`
	IsAllDay bool   `json:"is_all_day"`
}

type HomeTasks struct {
	Pending []StudyTaskResponse     `json:"pending"`
	Stats   *StudyTaskStatsResponse `json:"stats"`
}
