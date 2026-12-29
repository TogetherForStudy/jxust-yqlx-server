package services

import (
	"context"
	"fmt"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"

	json "github.com/bytedance/sonic"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type CourseTableService struct {
	db    *gorm.DB
	cache cache.Cache
}

func NewCourseTableService(db *gorm.DB, ca cache.Cache) *CourseTableService {
	return &CourseTableService{
		db:    db,
		cache: ca,
	}
}

// GetUserCourseTable 获取用户课程表 (保持向后兼容)
func (s *CourseTableService) GetUserCourseTable(ctx context.Context, userID uint, semester string) (*response.CourseTableResponse, error) {
	return s.GetUserCourseTableWithVersion(ctx, userID, semester, nil)
}

// GetUserCourseTableWithVersion 获取用户课程表（带版本检测）
func (s *CourseTableService) GetUserCourseTableWithVersion(ctx context.Context, userID uint, semester string, clientLastModified *int64) (*response.CourseTableResponse, error) {
	// 按原先的主键顺序优先选个人课表，仅在无个人记录时关联班级课表。
	// 时间列为本地 DATETIME，使用与 DSN loc=Local 相同的时区比较，避免依赖 MySQL 的会话时区。
	var clientVersion string
	if clientLastModified != nil {
		clientVersion = time.Unix(*clientLastModified, 0).Format(time.DateTime)
	}
	var row struct {
		UserClassID string
		ClassID     string
		PersonalID  uint
		DefaultID   uint
		UpdatedAt   time.Time
		CourseData  datatypes.JSON
	}
	err := s.db.WithContext(ctx).Model(&models.User{}).
		Select(`users.class_id AS user_class_id, p.id AS personal_id, c.id AS default_id,
			COALESCE(p.class_id, c.class_id) AS class_id,
			COALESCE(p.updated_at, c.updated_at) AS updated_at,
			CASE WHEN CAST(COALESCE(p.updated_at, c.updated_at) AS CHAR) = ? THEN NULL
				WHEN p.id IS NOT NULL THEN p.schedule ELSE c.course_data END AS course_data`, clientVersion).
		Joins(`LEFT JOIN schedule_users p ON p.user_id = users.id AND p.class_id = users.class_id
			AND p.semester = ? AND p.deleted_at IS NULL`, semester).
		Joins(`LEFT JOIN course_tables c ON p.id IS NULL AND c.class_id = users.class_id
			AND c.semester = ?`, semester).
		Where("users.id = ?", userID).
		Order("p.id, c.id").Take(&row).Error
	if err == gorm.ErrRecordNotFound {
		return nil, apperr.New(constant.CommonUserNotFound)
	}
	if err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询用户课程表失败: %w", err))
	}
	if row.UserClassID == "" {
		return nil, apperr.New(constant.CourseTableClassNotSet)
	}
	if row.PersonalID == 0 && row.DefaultID == 0 {
		return nil, apperr.New(constant.CourseTableScheduleNotFound)
	}

	// 重置个人课表后班级课表的时间戳可能更早，只有版本相等时才能复用缓存。
	latestModified := row.UpdatedAt.Unix()
	result := &response.CourseTableResponse{
		ClassID:             row.ClassID,
		Semester:            semester,
		LastModified:        latestModified,
		HasChanges:          clientLastModified == nil || *clientLastModified != latestModified,
		HasPersonalSchedule: row.PersonalID != 0,
	}
	if result.HasChanges {
		result.CourseData = row.CourseData
	}
	return result, nil
}

// EditUserCourseCell 编辑用户课程表的单个格子（1-35）
func (s *CourseTableService) EditUserCourseCell(ctx context.Context, userID uint, semester string, index string, value datatypes.JSON) error {
	// 获取用户信息
	var user models.User
	if err := s.db.WithContext(ctx).Where("id = ?", userID).First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return apperr.New(constant.CommonUserNotFound)
		}
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询用户信息失败: %w", err))
	}
	if user.ClassID == "" {
		return apperr.New(constant.CourseTableClassNotSet)
	}

	// 查询或初始化个人课表
	var userSchedule models.ScheduleUser
	if err := s.db.WithContext(ctx).Where("user_id = ? AND class_id = ? AND semester = ?", userID, user.ClassID, semester).First(&userSchedule).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			// 首次编辑：以默认班级课表为基底
			var courseTable models.CourseTable
			if e := s.db.WithContext(ctx).Where("class_id = ? AND semester = ?", user.ClassID, semester).First(&courseTable).Error; e != nil {
				if e == gorm.ErrRecordNotFound {
					return apperr.New(constant.CourseTableScheduleNotFound)
				}
				return apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询课程表失败: %w", e))
			}

			var scheduleMap map[string]any
			if e := json.Unmarshal(courseTable.CourseData, &scheduleMap); e != nil {
				return apperr.Wrap(constant.CommonInternal, fmt.Errorf("解析课程表失败: %w", e))
			}
			var cellValue any
			if e := json.Unmarshal(value, &cellValue); e != nil {
				return apperr.Wrap(constant.CommonInternal, fmt.Errorf("解析提交的格子数据失败: %w", e))
			}
			scheduleMap[index] = cellValue

			bytesData, e := json.Marshal(scheduleMap)
			if e != nil {
				return apperr.Wrap(constant.CommonInternal, fmt.Errorf("序列化课程表失败: %w", e))
			}
			newSchedule := models.ScheduleUser{
				UserID:   userID,
				ClassID:  user.ClassID,
				Semester: semester,
				Schedule: datatypes.JSON(bytesData),
			}
			if e := s.db.WithContext(ctx).Create(&newSchedule).Error; e != nil {
				return apperr.Wrap(constant.CommonInternal, fmt.Errorf("创建用户个性课表失败: %w", e))
			}
			return nil
		}
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询用户个性课表失败: %w", err))
	}

	// 已存在个人课表，更新指定格子
	var scheduleMap map[string]any
	if e := json.Unmarshal(userSchedule.Schedule, &scheduleMap); e != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("解析用户个性课表失败: %w", e))
	}
	var cellValue any
	if e := json.Unmarshal(value, &cellValue); e != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("解析提交的格子数据失败: %w", e))
	}
	scheduleMap[index] = cellValue

	bytesData, e := json.Marshal(scheduleMap)
	if e != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("序列化课程表失败: %w", e))
	}
	if e := s.db.WithContext(ctx).Model(&models.ScheduleUser{}).
		Where("user_id = ? AND class_id = ? AND semester = ?", userID, user.ClassID, semester).
		Updates(map[string]any{"schedule": datatypes.JSON(bytesData), "class_id": user.ClassID}).Error; e != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("更新用户个性课表失败: %w", e))
	}
	return nil
}

// SearchClasses 模糊搜索班级
func (s *CourseTableService) SearchClasses(ctx context.Context, keyword string, page, size int) (*response.SearchClassResponse, error) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 10
	}

	offset := (page - 1) * size

	// 查询总数
	var total int64
	if err := s.db.WithContext(ctx).Model(&models.CourseTable{}).
		Where("class_id LIKE ?", "%"+keyword+"%").
		Distinct("class_id").
		Count(&total).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询班级总数失败: %w", err))
	}

	// 查询班级列表（去重）
	var courseTables []models.CourseTable
	if err := s.db.WithContext(ctx).Select("DISTINCT class_id").
		Where("class_id LIKE ?", "%"+keyword+"%").
		Order("class_id ASC").
		Offset(offset).
		Limit(size).
		Find(&courseTables).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询班级列表失败: %w", err))
	}

	// 转换为响应格式
	var classList []response.ClassInfo
	for _, ct := range courseTables {
		classList = append(classList, response.ClassInfo{
			ClassID:  ct.ClassID,
			Semester: ct.Semester,
		})
	}

	return &response.SearchClassResponse{
		List:  classList,
		Total: total,
		Page:  page,
		Size:  size,
	}, nil
}

func (s *CourseTableService) CanBindUnlimited(ctx context.Context) bool {
	return utils.IsAdmin(ctx) || utils.HasPermission(ctx, constant.PermissionCourseTableClassUpdateAll)
}

// UpdateUserClass 更新用户班级（普通用户2次绑定限制）
func (s *CourseTableService) UpdateUserClass(ctx context.Context, userID uint, classID string) (err error) {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 获取用户信息
		var user models.User
		if e := tx.Where("id = ?", userID).First(&user).Error; e != nil {
			if e == gorm.ErrRecordNotFound {
				return apperr.New(constant.CommonUserNotFound)
			}
			return apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询用户信息失败: %w", e))
		}

		// 查询绑定记录（仅用于读取 bind_count，未找到视为0）
		var br models.BindRecord
		var hasRecord bool
		if e := tx.Where("user_id = ?", userID).First(&br).Error; e != nil {
			if e == gorm.ErrRecordNotFound {
				hasRecord = false
			} else {
				return apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询绑定记录失败: %w", e))
			}
		} else {
			hasRecord = true
		}

		// 普通权限用户限制2次绑定（基于 bind_count）
		if !s.CanBindUnlimited(ctx) {
			bindCount := 0
			if hasRecord {
				bindCount = br.BindCount
			}
			if bindCount >= constant.CourseTableBindLimit {
				if user.ClassID != classID {
					s.recordCourseTableBindLimitTrigger(ctx, userID)
				}
				account := user.StudentID
				if account == "" {
					account = fmt.Sprintf("%d", userID)
				}
				err := apperr.New(constant.CourseTableBindLimitReached)
				err.Message = fmt.Sprintf("账号（%s）被限制仅能绑定2次，请将账号发送给客服申请重置绑定次数", account)
				return err
			}
		}

		// 检查班级存在
		var exists int64
		if e := tx.Model(&models.CourseTable{}).Where("class_id = ?", classID).Count(&exists).Error; e != nil {
			return apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询班级信息失败: %w", e))
		}
		if exists == 0 {
			return apperr.New(constant.CourseTableClassNotFound)
		}

		// 如果班级未变化，不增加绑定次数
		if user.ClassID == classID {
			return nil
		}

		// 更新用户班级
		if e := tx.Model(&models.User{}).Where("id = ?", userID).Update("class_id", classID).Error; e != nil {
			return apperr.Wrap(constant.CommonInternal, fmt.Errorf("更新用户班级失败: %w", e))
		}

		// 成功绑定：创建或更新绑定记录（仅变更 bind_count）
		if hasRecord {
			if e := tx.Model(&models.BindRecord{}).
				Where("user_id = ?", userID).
				Updates(map[string]any{
					"bind_count": gorm.Expr("bind_count + 1"),
				}).Error; e != nil {
				return apperr.Wrap(constant.CommonInternal, fmt.Errorf("更新绑定次数失败: %w", e))
			}
		} else {
			newRecord := models.BindRecord{
				UserID:    userID,
				BindCount: 1,
			}
			if e := tx.Create(&newRecord).Error; e != nil {
				return apperr.Wrap(constant.CommonInternal, fmt.Errorf("创建绑定记录失败: %w", e))
			}
		}

		return nil
	})
}

// GetUserBindCount 获取当前用户的课表绑定次数
func (s *CourseTableService) GetUserBindCount(ctx context.Context, userID uint) (int, error) {
	var br models.BindRecord
	if err := s.db.WithContext(ctx).Where("user_id = ?", userID).First(&br).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return 0, nil
		}
		return 0, apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询绑定记录失败: %w", err))
	}
	return br.BindCount, nil
}

// ResetUserSchedule 重置用户个人课表（删除个人编辑的数据条目）
func (s *CourseTableService) ResetUserSchedule(ctx context.Context, userID uint, semester string) error {
	var user models.User
	if err := s.db.WithContext(ctx).Where("id = ?", userID).First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return apperr.New(constant.CommonUserNotFound)
		}
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询用户信息失败: %w", err))
	}
	if user.ClassID == "" {
		return apperr.New(constant.CourseTableClassNotSet)
	}

	result := s.db.WithContext(ctx).
		Where("user_id = ? AND class_id = ? AND semester = ?", userID, user.ClassID, semester).
		Delete(&models.ScheduleUser{})
	if result.Error != nil {
		return apperr.Wrap(constant.CommonInternal, fmt.Errorf("重置个人课表失败: %w", result.Error))
	}
	if result.RowsAffected == 0 {
		return apperr.New(constant.CourseTablePersonalScheduleNotFound)
	}
	return nil
}

// ResetUserBindCountToOne 将指定用户的绑定次数置为1（管理员操作）
func (s *CourseTableService) ResetUserBindCountToOne(ctx context.Context, targetUserID uint) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var br models.BindRecord
		if err := tx.Where("user_id = ?", targetUserID).First(&br).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return apperr.Wrap(constant.CommonInternal, fmt.Errorf("查询绑定记录失败: %w", err))
			}
		}
		if err := tx.Model(&models.BindRecord{}).
			Where("user_id = ?", targetUserID).
			Update("bind_count", 1).Error; err != nil {
			return apperr.Wrap(constant.CommonInternal, fmt.Errorf("更新绑定次数失败: %w", err))
		}
		return nil
	})
}
