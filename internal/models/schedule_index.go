package models

import (
	"time"

	"gorm.io/datatypes"
)

// Classroom 教室主数据（按教室名全局 upsert）
type Classroom struct {
	ID          uint      `json:"id" gorm:"type:int unsigned;primaryKey;comment:教室ID"`
	Name        string    `json:"name" gorm:"type:varchar(64);not null;uniqueIndex:uk_classrooms_name;comment:教室名称"`
	Campus      string    `json:"campus" gorm:"type:varchar(32);not null;index:idx_classrooms_campus_building,priority:1;comment:校区"`
	Building    string    `json:"building" gorm:"type:varchar(64);not null;index:idx_classrooms_campus_building,priority:2;comment:楼栋"`
	RoomKind    int8      `json:"room_kind" gorm:"type:tinyint;not null;default:1;comment:类型：1教室 2实验室 3体育场地 4其他"`
	IsQueryable bool      `json:"is_queryable" gorm:"type:tinyint(1);not null;default:1;comment:是否纳入空教室查询"`
	CreatedAt   time.Time `json:"created_at" gorm:"type:datetime;comment:创建时间"`
	UpdatedAt   time.Time `json:"updated_at" gorm:"type:datetime;comment:更新时间"`
}

// ClassroomSemester 某学期参与空教室查询的教室全集
type ClassroomSemester struct {
	ID          uint      `json:"id" gorm:"type:int unsigned;primaryKey;comment:记录ID"`
	Semester    string    `json:"semester" gorm:"type:varchar(20);not null;uniqueIndex:uk_classroom_semesters,priority:1;index:idx_classroom_semesters_sem;comment:学期"`
	ClassroomID uint      `json:"classroom_id" gorm:"type:int unsigned;not null;uniqueIndex:uk_classroom_semesters,priority:2;comment:教室ID"`
	CreatedAt   time.Time `json:"created_at" gorm:"type:datetime;comment:创建时间"`
	UpdatedAt   time.Time `json:"updated_at" gorm:"type:datetime;comment:更新时间"`
}

// ScheduleOffering 合班去重后的开课事实
type ScheduleOffering struct {
	ID             uint           `json:"id" gorm:"type:int unsigned;primaryKey;comment:开课ID"`
	Semester       string         `json:"semester" gorm:"type:varchar(20);not null;uniqueIndex:uk_schedule_offerings,priority:1;index:idx_offerings_room_slot,priority:1;index:idx_offerings_course,priority:1;index:idx_offerings_slot,priority:1;comment:学期"`
	Slot           int8           `json:"slot" gorm:"type:tinyint;not null;uniqueIndex:uk_schedule_offerings,priority:2;index:idx_offerings_room_slot,priority:3;index:idx_offerings_slot,priority:2;comment:格子1-35"`
	Weekday        int8           `json:"weekday" gorm:"type:tinyint;not null;comment:星期1-7"`
	Period         int8           `json:"period" gorm:"type:tinyint;not null;comment:节次1-5"`
	WeekText       string         `json:"week_text" gorm:"type:varchar(64);not null;uniqueIndex:uk_schedule_offerings,priority:6;comment:周次原文"`
	WeekMask       uint32         `json:"week_mask" gorm:"type:int unsigned;not null;default:0;comment:周次位掩码，bit0=第1周"`
	CourseName     string         `json:"course_name" gorm:"type:varchar(150);not null;uniqueIndex:uk_schedule_offerings,priority:3;comment:课程名（含红色P）"`
	CourseNameNorm string         `json:"course_name_norm" gorm:"type:varchar(150);not null;index:idx_offerings_course,priority:2;comment:课程名（去P）"`
	JwxtP          bool           `json:"jwxt_p" gorm:"type:tinyint(1);not null;default:0;comment:教务红色P标记"`
	ClassroomID    *uint          `json:"classroom_id" gorm:"type:int unsigned;index:idx_offerings_room_slot,priority:2;comment:教室ID"`
	ClassroomName  string         `json:"classroom_name" gorm:"type:varchar(64);not null;default:'';uniqueIndex:uk_schedule_offerings,priority:5;comment:教室原文"`
	TeacherText    string         `json:"teacher_text" gorm:"type:varchar(255);not null;default:'';uniqueIndex:uk_schedule_offerings,priority:4;comment:教师原文"`
	Teachers       datatypes.JSON `json:"teachers" gorm:"type:json;not null;comment:拆分后的教师名列表"`
	ClassNames     datatypes.JSON `json:"class_names" gorm:"type:json;not null;comment:合班班级列表"`
	CreatedAt      time.Time      `json:"created_at" gorm:"type:datetime;comment:创建时间"`
	UpdatedAt      time.Time      `json:"updated_at" gorm:"type:datetime;comment:更新时间"`
}
