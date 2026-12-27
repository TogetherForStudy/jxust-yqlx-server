package handlers

import "github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"

type ListHeroesParams struct{}

type NotificationsParams struct {
	Action     string `json:"action" jsonschema:"操作类型: list/get/categories"`
	ID         uint   `json:"id,omitempty" jsonschema:"通知ID，action=get 时必填"`
	Page       int    `json:"page,omitempty" jsonschema:"页码，默认1"`
	Size       int    `json:"size,omitempty" jsonschema:"每页数量，默认20"`
	Keyword    string `json:"keyword,omitempty" jsonschema:"关键词"`
	Categories []int  `json:"categories,omitempty" jsonschema:"分类ID过滤"`
}

type UserProfileParams struct {
	Action   string `json:"action" jsonschema:"操作类型: get/update/loginDays/features"`
	Nickname string `json:"nickname,omitempty"`
	RealName string `json:"real_name,omitempty"`
	College  string `json:"college,omitempty"`
	Major    string `json:"major,omitempty"`
	ClassID  string `json:"class_id,omitempty"`
}

type TeacherReviewParams struct {
	Action      string `json:"action" jsonschema:"操作类型: create/get/mine"`
	TeacherName string `json:"teacher_name" jsonschema:"教师姓名"`
	Campus      string `json:"campus,omitempty"`
	CourseName  string `json:"course_name,omitempty"`
	Content     string `json:"content,omitempty"`
	Attitude    uint8  `json:"attitude,omitempty" jsonschema:"1好 2一般 3差"`
	Page        int    `json:"page,omitempty"`
	Size        int    `json:"size,omitempty"`
}

type GetCourseTableParams struct {
	Semester string `json:"semester" jsonschema:"学期，如2024-2025-1"`
}

type EditCourseCellParams struct {
	Semester string `json:"semester"`
	Index    string `json:"index" jsonschema:"格子索引 1-35"`
	Value    any    `json:"value" jsonschema:"description=格子课程内容或详情"`
}

type CourseTableParams struct {
	Action   string `json:"action" jsonschema:"get/edit/search/bindCount/updateClass/reset"`
	Semester string `json:"semester,omitempty"`
	Index    string `json:"index,omitempty"`
	Value    any    `json:"value,omitempty" jsonschema:"description=格子课程内容或详情"`
	Keyword  string `json:"keyword,omitempty" jsonschema:"搜索班级关键字"`
	ClassID  string `json:"class_id,omitempty"`
	Page     int    `json:"page,omitempty"`
	Size     int    `json:"size,omitempty"`
}

type QueryFailRateParams struct {
	Keyword string `json:"keyword,omitempty"`
	Page    int    `json:"page,omitempty"`
	Size    int    `json:"size,omitempty"`
}

type CountdownParams struct {
	Action      string `json:"action" jsonschema:"create/list/get/update/delete"`
	ID          uint   `json:"id,omitempty"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	TargetDate  string `json:"target_date,omitempty" jsonschema:"YYYY-MM-DD"`
}

type MealParams struct {
	Action     string `json:"action" jsonschema:"操作类型: current/draw/history/rate"`
	Campus     string `json:"campus,omitempty" jsonschema:"校区: 三江东园/三江西园/红旗校区/南昌校区，action=draw 时必填"`
	PreviousID uint   `json:"previous_id,omitempty" jsonschema:"上一次抽到的菜品ID，action=draw 时可选，用于避免连续重复"`
	ID         uint   `json:"id,omitempty" jsonschema:"抽签记录ID，action=rate 时必填"`
	Rating     *int8  `json:"rating,omitempty" jsonschema:"评分: 1好吃 -1不好吃 0取消，action=rate 时必填"`
	Page       int    `json:"page,omitempty"`
	Size       int    `json:"size,omitempty"`
}

type StudyTaskParams struct {
	Action      string `json:"action" jsonschema:"create/list/get/update/delete/stats/completed"`
	ID          uint   `json:"id,omitempty"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	DueDate     string `json:"due_date,omitempty"`
	Priority    *uint8 `json:"priority,omitempty" jsonschema:"1高 2中 3低"`
	Status      *uint8 `json:"status,omitempty" jsonschema:"1待完成 2已完成"`
	Page        int    `json:"page,omitempty"`
	Size        int    `json:"size,omitempty"`
}

type EmptyClassroomsParams struct {
	Semester string `json:"semester" jsonschema:"学期，如2026-2027-1"`
	Week     int    `json:"week,omitempty"`
	Slot     int    `json:"slot" jsonschema:"节次格子 1-35"`
	Campus   string `json:"campus,omitempty"`
	Building string `json:"building,omitempty"`
}

type TeacherLocationsParams struct {
	Semester string `json:"semester"`
	Teacher  string `json:"teacher" jsonschema:"教师姓名"`
	Week     int    `json:"week,omitempty"`
	Slot     int    `json:"slot,omitempty"`
	Page     int    `json:"page,omitempty"`
	Size     int    `json:"size,omitempty"`
}

type AuditCoursesParams struct {
	Semester string `json:"semester"`
	Keyword  string `json:"keyword" jsonschema:"课程名关键词"`
	Week     int    `json:"week,omitempty"`
	Slot     int    `json:"slot,omitempty"`
	Campus   string `json:"campus,omitempty"`
	Building string `json:"building,omitempty"`
	Page     int    `json:"page,omitempty"`
	Size     int    `json:"size,omitempty"`
}

type ScheduleSuggestParams struct {
	Semester string `json:"semester"`
	Keyword  string `json:"keyword"`
	Size     int    `json:"size,omitempty"`
}

type ScheduleMetaParams struct {
	Semester string `json:"semester,omitempty"`
}

type MaterialsParams struct {
	Action     string `json:"action" jsonschema:"list/top/hotWords/search/detail/rate/categories"`
	MD5        string `json:"md5,omitempty"`
	Keywords   string `json:"keywords,omitempty"`
	CategoryID *uint  `json:"category_id,omitempty"`
	ParentID   *uint  `json:"parent_id,omitempty"`
	SortBy     string `json:"sort_by,omitempty" jsonschema:"hotness 或 time"`
	Page       int    `json:"page,omitempty"`
	PageSize   int    `json:"page_size,omitempty"`
	Limit      int    `json:"limit,omitempty"`
	Type       int    `json:"type,omitempty" jsonschema:"热度类型 0全部 7近7天"`
	Rating     int    `json:"rating,omitempty" jsonschema:"1-5"`
}

type OrganizationsParams struct {
	Action           string `json:"action" jsonschema:"list 或 get"`
	ID               uint   `json:"id,omitempty"`
	Query            string `json:"query,omitempty"`
	OrganizationType string `json:"organization_type,omitempty"`
	Affiliation      string `json:"affiliation,omitempty"`
	Campus           string `json:"campus,omitempty"`
	Page             int    `json:"page,omitempty"`
	PageSize         int    `json:"page_size,omitempty"`
}

type DictionaryWordParams struct{}

type PointsParams struct {
	Action string  `json:"action" jsonschema:"get/transactions/stats"`
	Page   int     `json:"page,omitempty"`
	Size   int     `json:"size,omitempty"`
	Type   *uint8  `json:"type,omitempty" jsonschema:"1获得 2消耗"`
	Source *string `json:"source,omitempty"`
}

type GPABackupParams struct {
	Action string `json:"action" jsonschema:"list/get/create/delete"`
	ID     uint   `json:"id,omitempty"`
	Title  string `json:"title,omitempty"`
	Data   any    `json:"data,omitempty" jsonschema:"绩点原始 JSON"`
}

type SystemConfigParams struct {
	Key string `json:"key" jsonschema:"公开配置键"`
}

type AdminReviewsParams struct {
	Action      string `json:"action" jsonschema:"list/approve/reject/delete"`
	ID          uint   `json:"id,omitempty"`
	TeacherName string `json:"teacher_name,omitempty"`
	Status      *uint8 `json:"status,omitempty"`
	AdminNote   string `json:"admin_note,omitempty"`
	Page        int    `json:"page,omitempty"`
	Size        int    `json:"size,omitempty"`
}

type AdminCourseTablesParams struct {
	Action     string `json:"action" jsonschema:"list/get/create/update/delete/resetBindCount"`
	ID         uint   `json:"id,omitempty"`
	ClassID    string `json:"class_id,omitempty"`
	Semester   string `json:"semester,omitempty"`
	Keyword    string `json:"keyword,omitempty"`
	CourseData any    `json:"course_data,omitempty" jsonschema:"description=课程表完整数据JSON"`
	UserID     uint   `json:"user_id,omitempty" jsonschema:"resetBindCount 目标用户"`
	Page       int    `json:"page,omitempty"`
	PageSize   int    `json:"page_size,omitempty"`
}

type AdminHeroesParams struct {
	Action string `json:"action" jsonschema:"create/update/delete/search"`
	ID     uint   `json:"id,omitempty"`
	Name   string `json:"name,omitempty"`
	Sort   *int   `json:"sort,omitempty"`
	IsShow *bool  `json:"is_show,omitempty"`
	Query  string `json:"query,omitempty"`
	Page   int    `json:"page,omitempty"`
	Size   int    `json:"size,omitempty"`
}

type AdminConfigParams struct {
	Action      string  `json:"action" jsonschema:"get/create/update/delete/search"`
	Key         string  `json:"key,omitempty"`
	Value       string  `json:"value,omitempty"`
	ValueType   string  `json:"value_type,omitempty"`
	Description *string `json:"description,omitempty"`
	Query       string  `json:"query,omitempty"`
	Page        int     `json:"page,omitempty"`
	Size        int     `json:"size,omitempty"`
}

type AdminFailRatesParams struct {
	Action     string   `json:"action" jsonschema:"list/get/create/update/delete"`
	ID         uint     `json:"id,omitempty"`
	Keyword    string   `json:"keyword,omitempty"`
	CourseName string   `json:"course_name,omitempty"`
	Department string   `json:"department,omitempty"`
	Semester   string   `json:"semester,omitempty"`
	FailRate   *float64 `json:"failrate,omitempty"`
	Page       int      `json:"page,omitempty"`
	PageSize   int      `json:"page_size,omitempty"`
}

type AdminNotificationsParams struct {
	Action      string                              `json:"action" jsonschema:"list/get/create/update/delete/publish/publishAdmin/approve/schedule/pin/unpin/stats"`
	ID          uint                                `json:"id,omitempty"`
	Title       string                              `json:"title,omitempty"`
	Content     string                              `json:"content,omitempty"`
	Categories  []int                               `json:"categories,omitempty"`
	Keyword     string                              `json:"keyword,omitempty"`
	Status      *uint8                              `json:"status,omitempty"`
	Note        string                              `json:"note,omitempty"`
	Approve     int8                                `json:"approve_status,omitempty" jsonschema:"审核 1同意 2拒绝"`
	Description string                              `json:"description,omitempty"`
	TimeSlots   []request.ConvertToScheduleTimeSlot `json:"time_slots,omitempty"`
	Page        int                                 `json:"page,omitempty"`
	Size        int                                 `json:"size,omitempty"`
}

type AdminNotificationCategoriesParams struct {
	Action   string `json:"action" jsonschema:"create/update"`
	ID       uint8  `json:"id,omitempty"`
	Name     string `json:"name,omitempty"`
	Sort     *int   `json:"sort,omitempty"`
	IsActive *bool  `json:"is_active,omitempty"`
}

type AdminQuestionProjectsParams struct {
	Action      string `json:"action" jsonschema:"list/get/create/update/delete"`
	ID          uint   `json:"id,omitempty"`
	Keyword     string `json:"keyword,omitempty"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Version     *int   `json:"version,omitempty"`
	Sort        *int   `json:"sort,omitempty"`
	IsActive    *bool  `json:"is_active,omitempty"`
	Page        int    `json:"page,omitempty"`
	PageSize    int    `json:"page_size,omitempty"`
}

type AdminQuestionsParams struct {
	Action    string   `json:"action" jsonschema:"list/get/create/update/delete"`
	ID        uint     `json:"id,omitempty"`
	ProjectID uint     `json:"project_id,omitempty"`
	ParentID  *uint    `json:"parent_id,omitempty"`
	Type      *int8    `json:"type,omitempty"`
	Title     string   `json:"title,omitempty"`
	Options   []string `json:"options,omitempty"`
	Answer    string   `json:"answer,omitempty"`
	Sort      *int     `json:"sort,omitempty"`
	IsActive  *bool    `json:"is_active,omitempty"`
	Keyword   string   `json:"keyword,omitempty"`
	Page      int      `json:"page,omitempty"`
	PageSize  int      `json:"page_size,omitempty"`
}

type AdminMealsParams struct {
	Action          string `json:"action" jsonschema:"list/create/setStatus"`
	ID              uint   `json:"id,omitempty" jsonschema:"菜品ID，action=setStatus 时必填"`
	Campus          string `json:"campus,omitempty" jsonschema:"校区: 三江东园/三江西园/红旗校区/南昌校区，action=list 可筛选，action=create 必填"`
	Name            string `json:"name,omitempty" jsonschema:"菜品名称，action=create 必填"`
	Location        string `json:"location,omitempty" jsonschema:"档口/位置，action=create 可选"`
	Tip             string `json:"tip,omitempty" jsonschema:"同学建议，action=create 可选"`
	Query           string `json:"query,omitempty" jsonschema:"名称或位置关键词，action=list 可选"`
	Enabled         *bool  `json:"enabled,omitempty" jsonschema:"上架状态，list 可筛选，setStatus 可更新"`
	LunchAvailable  *bool  `json:"lunch_available,omitempty" jsonschema:"是否供应午餐，list 可筛选，create 默认开启，setStatus 可更新"`
	DinnerAvailable *bool  `json:"dinner_available,omitempty" jsonschema:"是否供应晚餐，list 可筛选，create 默认开启，setStatus 可更新"`
	SupperAvailable *bool  `json:"supper_available,omitempty" jsonschema:"是否供应夜宵，list 可筛选，create 默认关闭，setStatus 可更新"`
	Page            int    `json:"page,omitempty"`
	PageSize        int    `json:"page_size,omitempty"`
}

type AdminStatsParams struct {
	Action   string `json:"action" jsonschema:"online/countdowns/studyTasks/gpaBackups/meals"`
	Page     int    `json:"page,omitempty"`
	PageSize int    `json:"page_size,omitempty"`
}

type AdminFeaturesParams struct {
	Action      string `json:"action" jsonschema:"list/get/create/update/delete/whitelist/grant/revoke/grantRole/revokeRole"`
	Key         string `json:"key,omitempty"`
	FeatureName string `json:"feature_name,omitempty"`
	Description string `json:"description,omitempty"`
	IsEnabled   *bool  `json:"is_enabled,omitempty"`
	UserID      uint   `json:"user_id,omitempty"`
	UserIDs     []uint `json:"user_ids,omitempty"`
	RoleID      uint   `json:"role_id,omitempty"`
}

type AdminOrganizationsParams struct {
	Action           string `json:"action" jsonschema:"list/get/create/update/delete"`
	ID               uint   `json:"id,omitempty"`
	Query            string `json:"query,omitempty"`
	Name             string `json:"name,omitempty"`
	OrganizationType string `json:"organization_type,omitempty"`
	Affiliation      string `json:"affiliation,omitempty"`
	Campus           string `json:"campus,omitempty"`
	Introduction     string `json:"introduction,omitempty"`
	Contact          string `json:"contact,omitempty"`
	Page             int    `json:"page,omitempty"`
	PageSize         int    `json:"page_size,omitempty"`
}

type AdminUsersParams struct {
	Action          string `json:"action" jsonschema:"detail/features/kick/ban/unban/setLogin/logoutSession"`
	UserID          uint   `json:"user_id"`
	SID             string `json:"sid,omitempty"`
	Phone           string `json:"phone,omitempty"`
	Password        string `json:"password,omitempty"`
	DurationSeconds int64  `json:"duration_seconds,omitempty"`
	Reason          string `json:"reason,omitempty"`
}

type AdminRBACParams struct {
	Action        string `json:"action" jsonschema:"listRoles/listPermissions/listRolesWithPermissions/createRole/updateRole/createPermission/updateRolePermissions/updateUserRoles/getUserPermissions"`
	ID            uint   `json:"id,omitempty"`
	UserID        uint   `json:"user_id,omitempty"`
	RoleTag       string `json:"role_tag,omitempty"`
	Name          string `json:"name,omitempty"`
	Description   string `json:"description,omitempty"`
	PermissionTag string `json:"permission_tag,omitempty"`
	PermissionIDs []uint `json:"permission_ids,omitempty"`
	RoleIDs       []uint `json:"role_ids,omitempty"`
}

type AdminMaterialsParams struct {
	Action        string  `json:"action" jsonschema:"delete/updateDesc"`
	MD5           string  `json:"md5"`
	Tags          *string `json:"tags,omitempty"`
	Description   *string `json:"description,omitempty"`
	ExternalLink  *string `json:"external_link,omitempty"`
	IsRecommended *bool   `json:"is_recommended,omitempty"`
}

type AdminPointsParams struct {
	Action      string `json:"action" jsonschema:"grant"`
	UserID      uint   `json:"user_id"`
	Points      int    `json:"points"`
	Description string `json:"description"`
}

type AdminContributionsParams struct {
	Action     string  `json:"action" jsonschema:"review/stats"`
	ID         uint    `json:"id,omitempty"`
	Status     uint8   `json:"status,omitempty" jsonschema:"2采纳 3拒绝"`
	ReviewNote *string `json:"review_note,omitempty"`
	Points     *uint   `json:"points,omitempty"`
	Title      *string `json:"title,omitempty"`
	Content    *string `json:"content,omitempty"`
	Categories *[]int  `json:"categories,omitempty"`
}

type AdminImagesParams struct {
	Action       string  `json:"action" jsonschema:"list/get/update/delete/uploadFromBase64"`
	ID           uint    `json:"id,omitempty"`
	Query        string  `json:"query,omitempty"`
	Note         *string `json:"note,omitempty"`
	OriginalName *string `json:"original_name,omitempty"`
	FileName     string  `json:"file_name,omitempty" jsonschema:"上传时使用的原始文件名，如 notice.jpg"`
	Base64       string  `json:"base64,omitempty" jsonschema:"图片内容的 base64（不含 data: 前缀）"`
	Page         int     `json:"page,omitempty"`
	Size         int     `json:"size,omitempty"`
}

type AdminStoreParams struct {
	Action     string `json:"action" jsonschema:"list/delete/expired"`
	ResourceID string `json:"resource_id,omitempty"`
}
