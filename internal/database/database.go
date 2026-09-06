package database

import (
	"fmt"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func NewDatabase(cfg *config.Config) (*gorm.DB, error) {

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		cfg.DBUsername,
		cfg.DBPassword,
		cfg.DBHost,
		cfg.DBPort,
		cfg.DBName,
	)

	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: logger.NewLog(),
		NowFunc: func() time.Time {
			return time.Now().Local()
		},
	})

	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	// 设置连接池
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to configure database: %w", err)
	}

	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(100)
	sqlDB.SetConnMaxLifetime(time.Hour)

	return db, nil
}

func AutoMigrate(db *gorm.DB) error {
	if err := db.AutoMigrate(
		&models.User{},
		&models.Role{},
		&models.Permission{},
		&models.UserRole{},
		&models.RolePermission{},
		&models.TeacherReview{},
		&models.CourseTable{},
		&models.ScheduleUser{},
		&models.Classroom{},
		&models.ClassroomSemester{},
		&models.ScheduleOffering{},
		&models.FailRate{},
		&models.Hero{},
		&models.SystemConfig{},
		&models.Image{},
		&models.Organization{},
		&models.BindRecord{},
		&models.GPABackup{},
		&models.S3Resource{},
		&models.S3Data{},
		&models.StudyTask{},
		&models.Countdown{},
		&models.UserContribution{},
		&models.PointsTransaction{},
		&models.Notification{},
		&models.NotificationApproval{},
		&models.NotificationCategory{},
		&models.Feature{},
		&models.MaterialCategory{},
		&models.Material{},
		&models.MaterialDesc{},
		&models.MaterialLog{},
		&models.QuestionProject{},
		&models.Question{},
		&models.UserProjectUsage{},
		&models.UserQuestionUsage{},
		&models.UserActivity{},
		&models.Dictionary{},
		&models.Conversation{},
		&models.ConversationMessage{},
	); err != nil {
		return err
	}
	for _, name := range []string{"academic_semesters", "schedule_offering_teachers"} {
		if db.Migrator().HasTable(name) {
			if err := db.Migrator().DropTable(name); err != nil {
				return err
			}
		}
	}
	return nil
}
