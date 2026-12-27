package services

import (
	"context"
	"strings"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type MealService struct{ db *gorm.DB }

func NewMealService(db *gorm.DB) *MealService {
	return &MealService{db: db}
}

type mealPeriod struct {
	name  string
	start time.Time
	end   time.Time
}

func mealPeriodAt(now time.Time) mealPeriod {
	beijing := now.In(utils.GetChinaLocation())
	year, month, day := beijing.Date()
	if beijing.Hour() < constant.MealLunchHour {
		day--
	}
	lunch := time.Date(year, month, day, constant.MealLunchHour, 0, 0, 0, beijing.Location())
	dinner := time.Date(year, month, day, constant.MealDinnerHour, 0, 0, 0, beijing.Location())
	supper := time.Date(year, month, day, constant.MealSupperHour, 0, 0, 0, beijing.Location())
	switch {
	case now.Before(dinner):
		return mealPeriod{constant.MealLunch, lunch, dinner}
	case now.Before(supper):
		return mealPeriod{constant.MealDinner, dinner, supper}
	default:
		return mealPeriod{constant.MealSupper, supper, lunch.AddDate(0, 0, 1)}
	}
}

func (s *MealService) Current(ctx context.Context, userID uint) (*response.MealDrawStatus, error) {
	now := s.db.NowFunc()
	return s.statusForPeriod(ctx, userID, mealPeriodAt(now), now)
}

func (s *MealService) statusForPeriod(ctx context.Context, userID uint, period mealPeriod, now time.Time) (*response.MealDrawStatus, error) {
	status := &response.MealDrawStatus{
		Period:         period.name,
		RefreshAfterMS: period.end.Sub(now).Milliseconds(),
		NextDrawAt:     period.end,
	}
	var meal models.Meal
	result := s.db.WithContext(ctx).Table("meal_draws AS d").Select("m.*").
		Joins("JOIN meals AS m ON m.id = d.meal_id").
		Where("d.user_id = ?", userID).
		Where(`(d.period_start = ? OR
			(d.period_start IS NULL AND d.created_at >= ? AND d.created_at < ?))`,
			period.start.Unix(), period.start, period.end).
		Order("d.id DESC").Limit(1).Find(&meal)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected > 0 {
		status.Meal = &meal
	}
	return status, nil
}

func mealDrawQuery(tx *gorm.DB, userID uint, campus string, period mealPeriod, recent []uint) *gorm.DB {
	query := tx.Where("campus = ? AND enabled = ?", campus, true)
	switch period.name {
	case constant.MealLunch:
		query = query.Where("lunch_available = ?", true)
	case constant.MealDinner:
		query = query.Where("dinner_available = ?", true)
	case constant.MealSupper:
		query = query.Where("supper_available = ?", true)
	}

	// 从最近一次开始逐项避重。候选不足时先允许更早的菜品，再在同一优先级内避开本人差评。
	args := make([]any, 0, len(recent)+1)
	for _, id := range recent {
		args = append(args, id)
	}
	args = append(args, userID)
	order := strings.Repeat("(meals.id = ?) ASC, ", len(recent)) +
		"EXISTS (SELECT 1 FROM meal_votes v WHERE v.meal_id = meals.id AND v.user_id = ? AND v.rating = -1) ASC, RAND()"
	return query.Clauses(clause.OrderBy{Expression: gorm.Expr(order, args...)}, clause.Locking{Strength: "SHARE"})
}

func (s *MealService) Draw(ctx context.Context, userID uint, req request.DrawMealRequest) (*response.MealDrawStatus, error) {
	now := s.db.NowFunc()
	period := mealPeriodAt(now)
	status, err := s.statusForPeriod(ctx, userID, period, now)
	if err != nil || status.Meal != nil {
		return status, err
	}
	var meal models.Meal
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var recent []uint
		if err := tx.Model(&models.MealDraw{}).Where("user_id = ?", userID).
			Order("id DESC").Limit(constant.MealRecentDraws).Pluck("meal_id", &recent).Error; err != nil {
			return err
		}
		if req.PreviousID != 0 {
			recent = append([]uint{req.PreviousID}, recent...)
		}
		if err := mealDrawQuery(tx, userID, req.Campus, period, recent).Take(&meal).Error; err != nil {
			return err
		}
		start := period.start.Unix()
		draw := models.MealDraw{UserID: userID, MealID: meal.ID, PeriodStart: &start, CreatedAt: now}
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&draw)
		if result.RowsAffected == 1 {
			status.Meal = &meal
		}
		return result.Error
	})
	if err != nil {
		return nil, err
	}
	if status.Meal == nil {
		// 并发请求已占用本餐额度，返回胜出的那条记录。
		return s.statusForPeriod(ctx, userID, period, now)
	}
	return status, nil
}

func (s *MealService) History(ctx context.Context, userID uint, page *utils.Pagination) ([]response.MealHistoryItem, int64, error) {
	var total int64
	var rows []response.MealHistoryItem
	query := s.db.WithContext(ctx).Table("meal_draws AS d").Where("d.user_id = ?", userID)
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := query.Select("d.id, d.meal_id, d.created_at, m.campus, m.name, m.location, m.tip, COALESCE(v.rating, 0) AS rating").
		Joins("JOIN meals AS m ON m.id = d.meal_id").
		Joins("LEFT JOIN meal_votes AS v ON v.meal_id = d.meal_id AND v.user_id = d.user_id").
		Order("d.id DESC").Limit(page.Size).Offset(page.Offset).Find(&rows).Error
	return rows, total, err
}

func (s *MealService) Rate(ctx context.Context, userID, drawID uint, rating int8) error {
	db := s.db.WithContext(ctx)
	var draw models.MealDraw
	if err := db.Where("id = ? AND user_id = ?", drawID, userID).Take(&draw).Error; err != nil {
		return err
	}
	vote := models.MealVote{UserID: userID, MealID: draw.MealID, Rating: rating}
	if rating == 0 {
		return db.Delete(&vote).Error
	}
	return db.Clauses(clause.OnConflict{DoUpdates: clause.AssignmentColumns([]string{"rating", "updated_at"})}).Create(&vote).Error
}

// 只提交显式传入的餐段，保留其他开关，兼容只认识夜宵字段的客户端。
func availabilityFields(a request.MealAvailability) map[string]any {
	fields := make(map[string]any)
	if a.LunchAvailable != nil {
		fields["lunch_available"] = *a.LunchAvailable
	}
	if a.DinnerAvailable != nil {
		fields["dinner_available"] = *a.DinnerAvailable
	}
	if a.SupperAvailable != nil {
		fields["supper_available"] = *a.SupperAvailable
	}
	return fields
}

func (s *MealService) List(ctx context.Context, req request.ListMealsRequest) ([]response.AdminMeal, int64, error) {
	query := s.db.WithContext(ctx).Table("meals AS m")
	if req.Campus != "" {
		query = query.Where("m.campus = ?", req.Campus)
	}
	if req.Enabled != nil {
		query = query.Where("m.enabled = ?", *req.Enabled)
	}
	query = query.Where(availabilityFields(req.MealAvailability))
	if keyword := strings.TrimSpace(req.Query); keyword != "" {
		pattern := "%" + keyword + "%"
		query = query.Where("(m.name LIKE ? OR m.location LIKE ?)", pattern, pattern)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []response.AdminMeal
	page := utils.GetPagination(req.Page, req.Size)
	err := query.Select(`m.*,
		COUNT(CASE WHEN v.rating = 1 THEN 1 END) AS likes,
		COUNT(CASE WHEN v.rating = -1 THEN 1 END) AS dislikes`).
		Joins("LEFT JOIN meal_votes AS v ON v.meal_id = m.id").
		Group("m.id").Order("dislikes DESC, m.id DESC").Limit(page.Size).Offset(page.Offset).Find(&rows).Error
	return rows, total, err
}

func (s *MealService) Create(ctx context.Context, req request.CreateMealRequest) (*models.Meal, error) {
	meal := models.Meal{
		Campus:          req.Campus,
		Name:            strings.TrimSpace(req.Name),
		Location:        strings.TrimSpace(req.Location),
		Tip:             strings.TrimSpace(req.Tip),
		Enabled:         true,
		LunchAvailable:  req.LunchAvailable,
		DinnerAvailable: req.DinnerAvailable,
		SupperAvailable: req.SupperAvailable != nil && *req.SupperAvailable,
	}
	if meal.Name == "" || len(meal.Tip) > constant.MealTipMaxBytes {
		return nil, apperr.Validation()
	}
	result := s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&meal)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, apperr.New(constant.CommonConflict)
	}
	return &meal, nil
}

func (s *MealService) Update(ctx context.Context, id uint, req request.UpdateMealRequest) (*models.Meal, error) {
	name := strings.TrimSpace(req.Name)
	location := strings.TrimSpace(req.Location)
	if name == "" {
		return nil, apperr.Validation()
	}

	db := s.db.WithContext(ctx)
	var meal models.Meal
	if err := db.First(&meal, id).Error; err != nil {
		return nil, err
	}

	var conflictCount int64
	if err := db.Model(&models.Meal{}).
		Where("campus = ? AND name = ? AND location = ? AND id <> ?", req.Campus, name, location, id).
		Count(&conflictCount).Error; err != nil {
		return nil, err
	}
	if conflictCount > 0 {
		return nil, apperr.New(constant.CommonConflict)
	}

	updates := availabilityFields(req.MealAvailability)
	updates["campus"] = req.Campus
	updates["name"] = name
	updates["location"] = location
	if req.Tip != nil {
		meal.Tip = strings.TrimSpace(*req.Tip)
		if len(meal.Tip) > constant.MealTipMaxBytes {
			return nil, apperr.Validation()
		}
		updates["tip"] = meal.Tip
	}
	if err := db.Model(&meal).Updates(updates).Error; err != nil {
		return nil, err
	}
	return &meal, nil
}

func (s *MealService) SetStatus(ctx context.Context, id uint, req request.SetMealStatusRequest) error {
	updates := availabilityFields(req.MealAvailability)
	if req.Enabled != nil {
		updates["enabled"] = *req.Enabled
	}
	if len(updates) == 0 {
		return apperr.Validation()
	}
	db := s.db.WithContext(ctx)
	var meal models.Meal
	if err := db.First(&meal, id).Error; err != nil {
		return err
	}
	return db.Model(&meal).Updates(updates).Error
}
