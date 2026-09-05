package request

type EmptyClassroomRequest struct {
	Semester string `form:"semester" binding:"required" json:"semester"`
	Week     int    `form:"week" json:"week"`
	Slot     int    `form:"slot" json:"slot" binding:"required,min=1,max=35"`
	Campus   string `form:"campus" json:"campus"`
	Building string `form:"building" json:"building"`
}

type TeacherLocationRequest struct {
	Semester string `form:"semester" binding:"required" json:"semester"`
	Teacher  string `form:"teacher" binding:"required" json:"teacher"`
	Week     int    `form:"week" json:"week"`
	Slot     int    `form:"slot" json:"slot"`
	Page     int    `form:"page" json:"page"`
	Size     int    `form:"size" json:"size"`
}

type AuditCourseRequest struct {
	Semester string `form:"semester" binding:"required" json:"semester"`
	Keyword  string `form:"keyword" binding:"required" json:"keyword"`
	Week     int    `form:"week" json:"week"`
	Slot     int    `form:"slot" json:"slot"`
	Campus   string `form:"campus" json:"campus"`
	Building string `form:"building" json:"building"`
	Page     int    `form:"page" json:"page"`
	Size     int    `form:"size" json:"size"`
}

type ScheduleSuggestRequest struct {
	Semester string `form:"semester" binding:"required" json:"semester"`
	Keyword  string `form:"keyword" binding:"required" json:"keyword"`
	Size     int    `form:"size" json:"size"`
}

type ScheduleMetaRequest struct {
	Semester string `form:"semester" json:"semester"`
}
