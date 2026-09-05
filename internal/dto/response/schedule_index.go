package response

type ClassroomItem struct {
	ID           uint           `json:"id"`
	Name         string         `json:"name"`
	Campus       string         `json:"campus"`
	Building     string         `json:"building"`
	RoomKind     int8           `json:"room_kind"`
	RoomKindName string         `json:"room_kind_name"`
	IsQueryable  bool           `json:"is_queryable"`
	IsEmpty      bool           `json:"is_empty"`
	Offerings    []OfferingItem `json:"offerings,omitempty"`
}

type EmptyClassroomResponse struct {
	Semester      string          `json:"semester"`
	Week          int             `json:"week"`
	Slot          int             `json:"slot"`
	Weekday       int             `json:"weekday"`
	WeekdayName   string          `json:"weekday_name"`
	Period        int             `json:"period"`
	PeriodName    string          `json:"period_name"`
	Campus        string          `json:"campus,omitempty"`
	Building      string          `json:"building,omitempty"`
	Total         int             `json:"total"`
	OccupiedCount int             `json:"occupied_count"`
	List          []ClassroomItem `json:"list"`
}

type OfferingItem struct {
	ID             uint     `json:"id"`
	Semester       string   `json:"semester"`
	Slot           int      `json:"slot"`
	Weekday        int      `json:"weekday"`
	WeekdayName    string   `json:"weekday_name"`
	Period         int      `json:"period"`
	PeriodName     string   `json:"period_name"`
	WeekText       string   `json:"week_text"`
	CourseName     string   `json:"course_name"`
	CourseNameNorm string   `json:"course_name_norm"`
	JwxtP          bool     `json:"jwxt_p"`
	ClassroomName  string   `json:"classroom_name"`
	Campus         string   `json:"campus,omitempty"`
	Building       string   `json:"building,omitempty"`
	TeacherText    string   `json:"teacher_text"`
	Teachers       []string `json:"teachers,omitempty"`
	ClassNames     []string `json:"class_names"`
}

type TeacherLocationResponse struct {
	Semester string         `json:"semester"`
	Teacher  string         `json:"teacher"`
	Week     int            `json:"week,omitempty"`
	Slot     int            `json:"slot,omitempty"`
	Total    int64          `json:"total"`
	Page     int            `json:"page"`
	Size     int            `json:"size"`
	List     []OfferingItem `json:"list"`
}

type AuditCourseResponse struct {
	Semester string         `json:"semester"`
	Keyword  string         `json:"keyword"`
	Week     int            `json:"week,omitempty"`
	Slot     int            `json:"slot,omitempty"`
	Total    int64          `json:"total"`
	Page     int            `json:"page"`
	Size     int            `json:"size"`
	List     []OfferingItem `json:"list"`
}

type SuggestResponse struct {
	List []string `json:"list"`
}

type CampusBuildings struct {
	Campus    string   `json:"campus"`
	Buildings []string `json:"buildings"`
}

type ScheduleMetaResponse struct {
	Semester       string            `json:"semester"`
	StartDate      string            `json:"start_date,omitempty"`
	WeekCount      int               `json:"week_count"`
	IsCurrent      bool              `json:"is_current"`
	CurrentWeek    int               `json:"current_week"`
	ClassroomCount int64             `json:"classroom_count"`
	QueryableCount int64             `json:"queryable_count"`
	OfferingCount  int64             `json:"offering_count"`
	Campuses       []CampusBuildings `json:"campuses"`
}
