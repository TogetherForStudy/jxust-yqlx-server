package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/scheduleindex"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"

	"gorm.io/gorm"
)

type ScheduleIndexService struct {
	db *gorm.DB
}

func NewScheduleIndexService(db *gorm.DB) *ScheduleIndexService {
	return &ScheduleIndexService{db: db}
}

func (s *ScheduleIndexService) EmptyClassrooms(ctx context.Context, req request.EmptyClassroomRequest) (*response.EmptyClassroomResponse, error) {
	semester := strings.TrimSpace(req.Semester)
	if err := s.ensureIndex(ctx, semester); err != nil {
		return nil, err
	}
	week, err := s.resolveWeek(ctx, semester, req.Week)
	if err != nil {
		return nil, err
	}
	if req.Slot < 1 || req.Slot > constant.ScheduleMaxSlot {
		return nil, apperr.New(constant.ScheduleIndexSlotInvalid)
	}
	mask := scheduleindex.WeekBit(week)
	weekday, period := constant.SlotToWeekdayPeriod(req.Slot)

	query := s.db.WithContext(ctx).Model(&models.Classroom{}).
		Select("classrooms.*").
		Joins("INNER JOIN classroom_semesters ON classroom_semesters.classroom_id = classrooms.id AND classroom_semesters.semester = ?", semester).
		Where("classrooms.is_queryable = ?", true)

	if campus := strings.TrimSpace(req.Campus); campus != "" {
		query = query.Where("classrooms.campus = ?", campus)
	}
	if building := strings.TrimSpace(req.Building); building != "" {
		query = query.Where("classrooms.building = ?", building)
	}

	var rooms []models.Classroom
	if err := query.Order("classrooms.campus ASC, classrooms.building ASC, classrooms.name ASC").Find(&rooms).Error; err != nil {
		return nil, apperr.Wrap(constant.ScheduleIndexQueryFailed, err)
	}

	roomIDs := make([]uint, 0, len(rooms))
	for _, room := range rooms {
		roomIDs = append(roomIDs, room.ID)
	}

	offeringsByRoom := map[uint][]response.OfferingItem{}
	if len(roomIDs) > 0 {
		var rows []offeringRow
		if err := s.offeringQuery(ctx, semester).
			Where("schedule_offerings.classroom_id IN ?", roomIDs).
			Where("schedule_offerings.slot = ?", req.Slot).
			Where("(schedule_offerings.week_mask & ?) <> 0", mask).
			Order("schedule_offerings.course_name_norm ASC, schedule_offerings.id ASC").
			Scan(&rows).Error; err != nil {
			return nil, apperr.Wrap(constant.ScheduleIndexQueryFailed, err)
		}
		for _, row := range rows {
			if row.ClassroomID == nil {
				continue
			}
			offeringsByRoom[*row.ClassroomID] = append(offeringsByRoom[*row.ClassroomID], toOfferingItem(row))
		}
	}

	list := make([]response.ClassroomItem, 0, len(rooms))
	emptyCount := 0
	for _, room := range rooms {
		item := toClassroomItem(room)
		item.Offerings = offeringsByRoom[room.ID]
		item.IsEmpty = len(item.Offerings) == 0
		if item.IsEmpty {
			emptyCount++
		}
		list = append(list, item)
	}

	return &response.EmptyClassroomResponse{
		Semester:      semester,
		Week:          week,
		Slot:          req.Slot,
		Weekday:       weekday,
		WeekdayName:   constant.WeekdayName(weekday),
		Period:        period,
		PeriodName:    constant.PeriodName(period),
		Campus:        strings.TrimSpace(req.Campus),
		Building:      strings.TrimSpace(req.Building),
		Total:         emptyCount,
		OccupiedCount: len(rooms) - emptyCount,
		List:          list,
	}, nil
}

func (s *ScheduleIndexService) TeacherLocations(ctx context.Context, req request.TeacherLocationRequest) (*response.TeacherLocationResponse, error) {
	semester := strings.TrimSpace(req.Semester)
	teacher := strings.TrimSpace(req.Teacher)
	if err := s.ensureIndex(ctx, semester); err != nil {
		return nil, err
	}
	week, err := s.optionalWeek(ctx, semester, req.Week)
	if err != nil {
		return nil, err
	}
	if req.Slot != 0 && (req.Slot < 1 || req.Slot > constant.ScheduleMaxSlot) {
		return nil, apperr.New(constant.ScheduleIndexSlotInvalid)
	}

	query := s.offeringQuery(ctx, semester).
		Where("JSON_CONTAINS(schedule_offerings.teachers, JSON_QUOTE(?))", teacher)
	query = applyOfferingTimeFilter(query, week, req.Slot)

	pagination := utils.GetPaginationWithLimit(
		req.Page,
		req.Size,
		constant.ScheduleListDefaultPageSize,
		constant.ScheduleListMaxPageSize,
	)
	items, total, err := s.pageOfferings(query, pagination)
	if err != nil {
		return nil, err
	}

	return &response.TeacherLocationResponse{
		Semester: semester,
		Teacher:  teacher,
		Week:     week,
		Slot:     req.Slot,
		Total:    total,
		Page:     pagination.Page,
		Size:     pagination.Size,
		List:     items,
	}, nil
}

func (s *ScheduleIndexService) AuditCourses(ctx context.Context, req request.AuditCourseRequest) (*response.AuditCourseResponse, error) {
	semester := strings.TrimSpace(req.Semester)
	keyword := strings.TrimSpace(req.Keyword)
	if err := s.ensureIndex(ctx, semester); err != nil {
		return nil, err
	}
	week, err := s.optionalWeek(ctx, semester, req.Week)
	if err != nil {
		return nil, err
	}
	if req.Slot != 0 && (req.Slot < 1 || req.Slot > constant.ScheduleMaxSlot) {
		return nil, apperr.New(constant.ScheduleIndexSlotInvalid)
	}

	like := "%" + keyword + "%"
	query := s.offeringQuery(ctx, semester).
		Where("schedule_offerings.course_name_norm LIKE ? OR schedule_offerings.course_name LIKE ?", like, like)
	query = applyOfferingTimeFilter(query, week, req.Slot)
	if campus := strings.TrimSpace(req.Campus); campus != "" {
		query = query.Where("classrooms.campus = ?", campus)
	}
	if building := strings.TrimSpace(req.Building); building != "" {
		query = query.Where("classrooms.building = ?", building)
	}

	pagination := utils.GetPaginationWithLimit(
		req.Page,
		req.Size,
		constant.ScheduleListDefaultPageSize,
		constant.ScheduleListMaxPageSize,
	)
	items, total, err := s.pageOfferings(query, pagination)
	if err != nil {
		return nil, err
	}

	return &response.AuditCourseResponse{
		Semester: semester,
		Keyword:  keyword,
		Week:     week,
		Slot:     req.Slot,
		Total:    total,
		Page:     pagination.Page,
		Size:     pagination.Size,
		List:     items,
	}, nil
}

func (s *ScheduleIndexService) SuggestTeachers(ctx context.Context, req request.ScheduleSuggestRequest) (*response.SuggestResponse, error) {
	semester := strings.TrimSpace(req.Semester)
	keyword := strings.TrimSpace(req.Keyword)
	if err := s.ensureIndex(ctx, semester); err != nil {
		return nil, err
	}
	limit := req.Size
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	var names []string
	if err := s.db.WithContext(ctx).Raw(`
		SELECT DISTINCT jt.name
		FROM schedule_offerings,
		     JSON_TABLE(IFNULL(teachers, JSON_ARRAY()), '$[*]' COLUMNS(name VARCHAR(50) PATH '$')) AS jt
		WHERE schedule_offerings.semester = ?
		  AND jt.name LIKE ?
		ORDER BY jt.name
		LIMIT ?`, semester, "%"+keyword+"%", limit).Scan(&names).Error; err != nil {
		return nil, apperr.Wrap(constant.ScheduleIndexQueryFailed, err)
	}
	if names == nil {
		names = []string{}
	}
	return &response.SuggestResponse{List: names}, nil
}

func (s *ScheduleIndexService) SuggestCourses(ctx context.Context, req request.ScheduleSuggestRequest) (*response.SuggestResponse, error) {
	semester := strings.TrimSpace(req.Semester)
	keyword := strings.TrimSpace(req.Keyword)
	if err := s.ensureIndex(ctx, semester); err != nil {
		return nil, err
	}
	limit := req.Size
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	var names []string
	like := "%" + keyword + "%"
	if err := s.db.WithContext(ctx).
		Model(&models.ScheduleOffering{}).
		Where("semester = ?", semester).
		Where("course_name_norm LIKE ? OR course_name LIKE ?", like, like).
		Distinct("course_name_norm").
		Order("course_name_norm ASC").
		Limit(limit).
		Pluck("course_name_norm", &names).Error; err != nil {
		return nil, apperr.Wrap(constant.ScheduleIndexQueryFailed, err)
	}
	if names == nil {
		names = []string{}
	}
	return &response.SuggestResponse{List: names}, nil
}

func (s *ScheduleIndexService) Meta(ctx context.Context, semester string) (*response.ScheduleMetaResponse, error) {
	cfg, err := s.loadSemestersConfig(ctx)
	if err != nil {
		return nil, err
	}
	semester = strings.TrimSpace(semester)
	if semester == "" {
		semester = cfg.Current
	}
	if semester == "" {
		return nil, apperr.New(constant.CommonBadRequest)
	}

	resp := &response.ScheduleMetaResponse{
		Semester:  semester,
		WeekCount: constant.ScheduleMaxWeek,
		Campuses:  []response.CampusBuildings{},
	}
	if entry, ok := cfg.Find(semester); ok {
		if entry.Weeks > 0 {
			resp.WeekCount = entry.Weeks
		}
		resp.IsCurrent = cfg.Current == semester
		resp.StartDate = entry.StartDate
		start, parseErr := entry.StartTime()
		if parseErr != nil {
			return nil, apperr.Wrap(constant.CommonInternal, parseErr)
		}
		resp.CurrentWeek = scheduleindex.CurrentWeek(start, entry.Weeks, time.Now())
	}

	if err := s.db.WithContext(ctx).
		Table("classroom_semesters").
		Joins("INNER JOIN classrooms ON classrooms.id = classroom_semesters.classroom_id").
		Where("classroom_semesters.semester = ?", semester).
		Count(&resp.ClassroomCount).Error; err != nil {
		return nil, apperr.Wrap(constant.ScheduleIndexQueryFailed, err)
	}
	if err := s.db.WithContext(ctx).
		Table("classroom_semesters").
		Joins("INNER JOIN classrooms ON classrooms.id = classroom_semesters.classroom_id").
		Where("classroom_semesters.semester = ? AND classrooms.is_queryable = ?", semester, true).
		Count(&resp.QueryableCount).Error; err != nil {
		return nil, apperr.Wrap(constant.ScheduleIndexQueryFailed, err)
	}
	if err := s.db.WithContext(ctx).
		Model(&models.ScheduleOffering{}).
		Where("semester = ?", semester).
		Count(&resp.OfferingCount).Error; err != nil {
		return nil, apperr.Wrap(constant.ScheduleIndexQueryFailed, err)
	}

	type pair struct {
		Campus   string
		Building string
	}
	var pairs []pair
	if err := s.db.WithContext(ctx).
		Table("classrooms").
		Select("classrooms.campus, classrooms.building").
		Joins("INNER JOIN classroom_semesters ON classroom_semesters.classroom_id = classrooms.id AND classroom_semesters.semester = ?", semester).
		Where("classrooms.is_queryable = ?", true).
		Group("classrooms.campus, classrooms.building").
		Order("classrooms.campus ASC, classrooms.building ASC").
		Scan(&pairs).Error; err != nil {
		return nil, apperr.Wrap(constant.ScheduleIndexQueryFailed, err)
	}

	grouped := make([]response.CampusBuildings, 0)
	index := map[string]int{}
	for _, item := range pairs {
		if pos, ok := index[item.Campus]; ok {
			grouped[pos].Buildings = append(grouped[pos].Buildings, item.Building)
			continue
		}
		index[item.Campus] = len(grouped)
		grouped = append(grouped, response.CampusBuildings{
			Campus:    item.Campus,
			Buildings: []string{item.Building},
		})
	}
	resp.Campuses = grouped
	return resp, nil
}

func (s *ScheduleIndexService) ensureIndex(ctx context.Context, semester string) error {
	var count int64
	if err := s.db.WithContext(ctx).
		Model(&models.ClassroomSemester{}).
		Where("semester = ?", semester).
		Count(&count).Error; err != nil {
		return apperr.Wrap(constant.ScheduleIndexQueryFailed, err)
	}
	if count == 0 {
		return apperr.New(constant.ScheduleIndexNotBuilt)
	}
	return nil
}

func (s *ScheduleIndexService) resolveWeek(ctx context.Context, semester string, week int) (int, error) {
	if week != 0 {
		if week < 1 || week > constant.ScheduleMaxWeek {
			return 0, apperr.New(constant.ScheduleIndexWeekInvalid)
		}
		return week, nil
	}
	current, err := s.currentWeek(ctx, semester)
	if err != nil {
		return 0, err
	}
	if current == 0 {
		return 0, apperr.New(constant.ScheduleIndexWeekRequired)
	}
	return current, nil
}

func (s *ScheduleIndexService) optionalWeek(ctx context.Context, semester string, week int) (int, error) {
	if week == 0 {
		return 0, nil
	}
	if week < 1 || week > constant.ScheduleMaxWeek {
		return 0, apperr.New(constant.ScheduleIndexWeekInvalid)
	}
	_ = semester
	_ = ctx
	return week, nil
}

func (s *ScheduleIndexService) currentWeek(ctx context.Context, semester string) (int, error) {
	cfg, err := s.loadSemestersConfig(ctx)
	if err != nil {
		return 0, err
	}
	entry, ok := cfg.Find(semester)
	if !ok {
		return 0, nil
	}
	start, parseErr := entry.StartTime()
	if parseErr != nil {
		return 0, apperr.Wrap(constant.CommonInternal, parseErr)
	}
	return scheduleindex.CurrentWeek(start, entry.Weeks, time.Now()), nil
}

func (s *ScheduleIndexService) loadSemestersConfig(ctx context.Context) (scheduleindex.SemestersConfig, error) {
	var cfg models.SystemConfig
	if err := s.db.WithContext(ctx).Where("`key` = ?", constant.ConfigKeySemesters).First(&cfg).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return scheduleindex.SemestersConfig{}, nil
		}
		return scheduleindex.SemestersConfig{}, apperr.Wrap(constant.ScheduleIndexQueryFailed, err)
	}
	parsed, err := scheduleindex.ParseSemestersConfig(cfg.Value)
	if err != nil {
		return scheduleindex.SemestersConfig{}, apperr.Wrap(constant.CommonInternal, fmt.Errorf("解析 semesters 配置失败: %w", err))
	}
	return parsed, nil
}

func (s *ScheduleIndexService) offeringQuery(ctx context.Context, semester string) *gorm.DB {
	return s.db.WithContext(ctx).
		Model(&models.ScheduleOffering{}).
		Select("schedule_offerings.*, classrooms.campus AS campus, classrooms.building AS building").
		Joins("LEFT JOIN classrooms ON classrooms.id = schedule_offerings.classroom_id").
		Where("schedule_offerings.semester = ?", semester)
}

func applyOfferingTimeFilter(query *gorm.DB, week, slot int) *gorm.DB {
	if week > 0 {
		query = query.Where("(schedule_offerings.week_mask & ?) <> 0", scheduleindex.WeekBit(week))
	}
	if slot > 0 {
		query = query.Where("schedule_offerings.slot = ?", slot)
	}
	return query
}

type offeringRow struct {
	models.ScheduleOffering
	Campus   string
	Building string
}

func (s *ScheduleIndexService) pageOfferings(query *gorm.DB, pagination *utils.Pagination) ([]response.OfferingItem, int64, error) {
	var total int64
	if err := query.Session(&gorm.Session{}).Select("schedule_offerings.id").Count(&total).Error; err != nil {
		return nil, 0, apperr.Wrap(constant.ScheduleIndexQueryFailed, err)
	}

	var rows []offeringRow
	if err := query.Session(&gorm.Session{}).
		Order("schedule_offerings.slot ASC, schedule_offerings.course_name_norm ASC, schedule_offerings.id ASC").
		Offset(pagination.Offset).
		Limit(pagination.Size).
		Scan(&rows).Error; err != nil {
		return nil, 0, apperr.Wrap(constant.ScheduleIndexQueryFailed, err)
	}

	items := make([]response.OfferingItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, toOfferingItem(row))
	}
	return items, total, nil
}

func toClassroomItem(room models.Classroom) response.ClassroomItem {
	return response.ClassroomItem{
		ID:           room.ID,
		Name:         room.Name,
		Campus:       room.Campus,
		Building:     room.Building,
		RoomKind:     room.RoomKind,
		RoomKindName: constant.RoomKindName(room.RoomKind),
		IsQueryable:  room.IsQueryable,
	}
}

func toOfferingItem(row offeringRow) response.OfferingItem {
	teachers := []string{}
	if len(row.Teachers) > 0 {
		_ = json.Unmarshal(row.Teachers, &teachers)
	}
	if len(teachers) == 0 {
		teachers = scheduleindex.SplitTeachers(row.TeacherText)
	}
	classNames := []string{}
	if len(row.ClassNames) > 0 {
		_ = json.Unmarshal(row.ClassNames, &classNames)
		if classNames == nil {
			classNames = []string{}
		}
	}
	return response.OfferingItem{
		ID:             row.ID,
		Semester:       row.Semester,
		Slot:           int(row.Slot),
		Weekday:        int(row.Weekday),
		WeekdayName:    constant.WeekdayName(int(row.Weekday)),
		Period:         int(row.Period),
		PeriodName:     constant.PeriodName(int(row.Period)),
		WeekText:       row.WeekText,
		CourseName:     row.CourseName,
		CourseNameNorm: row.CourseNameNorm,
		JwxtP:          row.JwxtP,
		ClassroomName:  row.ClassroomName,
		Campus:         row.Campus,
		Building:       row.Building,
		TeacherText:    row.TeacherText,
		Teachers:       teachers,
		ClassNames:     classNames,
	}
}
