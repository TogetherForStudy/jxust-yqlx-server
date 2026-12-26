package constant

import "time"

const (
	HomeNotifications = "notifications"
	HomeTasks         = "tasks"
	HomeCountdowns    = "countdowns"
	HomeMeal          = "meal"

	HomeNotificationLimit = 6
	HomeTaskLimit         = 10
	HomeNotificationTTL   = 30 * time.Second
)
