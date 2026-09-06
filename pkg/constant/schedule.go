package constant

const (
	ScheduleMaxWeek = 20
	ScheduleMaxSlot = 35

	// ScheduleListDefaultPageSize / ScheduleListMaxPageSize 用于老师课表、蹭课课表这类
	// 需要一次拉回整张表的查询。全局分页上限仍是 100，这里单独放宽。
	ScheduleListDefaultPageSize = 100
	ScheduleListMaxPageSize     = 500

	// ConfigKeySemesters 学期日历，存在 system_configs，与小程序学期选择同源。
	ConfigKeySemesters = "semesters"
)

const (
	RoomKindLecture int8 = 1 // 教室
	RoomKindLab     int8 = 2 // 实验室
	RoomKindSports  int8 = 3 // 体育场地
	RoomKindOther   int8 = 4 // 其他
)

const (
	CampusHongqi       = "红旗校区"
	CampusSanjiangWest = "三江西园"
	CampusSanjiangEast = "三江东园"
	CampusNanchang     = "南昌校区"
	CampusXinfeng      = "产业学院（信丰）"
	CampusPending      = "待确认"
)

func RoomKindName(kind int8) string {
	switch kind {
	case RoomKindLecture:
		return "教室"
	case RoomKindLab:
		return "实验室"
	case RoomKindSports:
		return "体育场地"
	default:
		return "其他"
	}
}

func WeekdayName(weekday int) string {
	names := []string{"", "周一", "周二", "周三", "周四", "周五", "周六", "周日"}
	if weekday < 1 || weekday >= len(names) {
		return ""
	}
	return names[weekday]
}

func PeriodName(period int) string {
	names := []string{"", "第1节", "第2节", "第3节", "第4节", "第5节"}
	if period < 1 || period >= len(names) {
		return ""
	}
	return names[period]
}

func SlotToWeekdayPeriod(slot int) (weekday, period int) {
	if slot < 1 || slot > ScheduleMaxSlot {
		return 0, 0
	}
	return (slot-1)/5 + 1, (slot-1)%5 + 1
}
