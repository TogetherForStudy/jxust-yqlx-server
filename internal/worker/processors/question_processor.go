package processors

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/worker"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"

	json "github.com/bytedance/sonic"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// QuestionTask represents a question-related async task.
type QuestionTask struct {
	Type       string    `json:"type"`
	UserID     uint      `json:"user_id"`
	QuestionID uint      `json:"question_id,omitempty"`
	ProjectID  uint      `json:"project_id,omitempty"`
	Time       time.Time `json:"time"`
	RetryCount int       `json:"retry_count,omitempty"`
}

// Ensure QuestionTask implements worker.Task interface
var _ worker.Task = (*QuestionTask)(nil)

// GetType returns the task type identifier.
func (t *QuestionTask) GetType() string {
	return t.Type
}

// Marshal serializes the task to JSON.
func (t *QuestionTask) Marshal() ([]byte, error) {
	return json.Marshal(t)
}

// GetRetryCount returns the current retry count.
func (t *QuestionTask) GetRetryCount() int {
	return t.RetryCount
}

// IncrementRetry increments the retry counter.
func (t *QuestionTask) IncrementRetry() {
	t.RetryCount++
}

// GetTimestamp returns when the task was created.
func (t *QuestionTask) GetTimestamp() time.Time {
	return t.Time
}

// QuestionTaskProcessor processes question-related tasks.
type QuestionTaskProcessor struct {
	db *gorm.DB
}

// Ensure QuestionTaskProcessor implements worker.TaskProcessor interface
var _ worker.TaskProcessor = (*QuestionTaskProcessor)(nil)

// NewQuestionTaskProcessor creates a new question task processor.
func NewQuestionTaskProcessor(db *gorm.DB) *QuestionTaskProcessor {
	return &QuestionTaskProcessor{
		db: db,
	}
}

// Unmarshal deserializes task data from JSON.
func (p *QuestionTaskProcessor) Unmarshal(data []byte) (worker.Task, error) {
	var task QuestionTask
	if err := json.Unmarshal(data, &task); err != nil {
		return nil, err
	}
	return &task, nil
}

// GetSupportedTypes returns the list of task types this processor handles.
func (p *QuestionTaskProcessor) GetSupportedTypes() []string {
	return []string{constant.TaskTypeStudy, constant.TaskTypePractice, constant.TaskTypeUsage}
}

func (p *QuestionTaskProcessor) ProcessTask(ctx context.Context, task worker.Task) error {
	qt, ok := task.(*QuestionTask)
	if !ok {
		return fmt.Errorf("invalid task type: expected *QuestionTask")
	}
	if err := saveUsage(p.db.WithContext(ctx), []*QuestionTask{qt}); err != nil {
		return err
	}
	logUsage(ctx, qt)
	return nil
}

func (p *QuestionTaskProcessor) ProcessBatch(ctx context.Context, batch *worker.Batch) error {
	tasks := make([]*QuestionTask, 0, len(batch.Data))
	for _, raw := range batch.Data {
		var task QuestionTask
		if err := json.UnmarshalString(raw, &task); err != nil || !task.valid() {
			// 单条损坏的旧消息不能阻塞后续整条队列。
			logger.ErrorCtx(ctx, map[string]any{
				"action": "unmarshal_task_failed", "task_data": raw, "batch_id": batch.ID,
			})
			continue
		}
		tasks = append(tasks, &task)
	}

	// 只有一个待确认批次。限制单次事务的等待时间，超时后由 Worker 重试原批次。
	ctx, cancel := context.WithTimeout(ctx, constant.QuestionSyncTimeout)
	defer cancel()
	committed := false
	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 串行化多个实例的消费。提交后、Redis 确认前退出时，重放只需确认。
		checkpoint := models.QuestionSyncCheckpoint{ID: 1}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).FirstOrCreate(&checkpoint).Error; err != nil {
			return err
		}
		if checkpoint.BatchID == batch.ID {
			return nil
		}
		current, err := batch.Current(ctx)
		if err != nil || !current {
			return err
		}
		if err := saveUsage(tx, tasks); err != nil {
			return err
		}
		if err := tx.Model(&checkpoint).Update("batch_id", batch.ID).Error; err != nil {
			return err
		}
		committed = true
		return nil
	})
	if err != nil || !committed {
		return err
	}
	for _, task := range tasks {
		logUsage(ctx, task)
	}
	return nil
}

func (t *QuestionTask) valid() bool {
	// 老队列可能包含超出 MySQL INT UNSIGNED / DATETIME 范围的输入。
	if t.UserID == 0 || t.UserID > math.MaxUint32 || t.Time.Year() < 1000 || t.Time.Year() > 9999 {
		return false
	}
	switch t.Type {
	case constant.TaskTypeStudy, constant.TaskTypePractice:
		return t.QuestionID != 0 && t.QuestionID <= math.MaxUint32
	case constant.TaskTypeUsage:
		return t.ProjectID != 0 && t.ProjectID <= math.MaxUint32
	default:
		return false
	}
}

// 两张表已有 (user_id, question_id) 和 (user_id, project_id) 唯一索引。
// 同一批内相同用户和题目的多次操作由 MySQL 逐行累加，乱序重试也保留最新时间。
func saveUsage(tx *gorm.DB, tasks []*QuestionTask) error {
	questions := make([]models.UserQuestionUsage, 0, len(tasks))
	var projects []models.UserProjectUsage
	for _, task := range tasks {
		switch task.Type {
		case constant.TaskTypeStudy, constant.TaskTypePractice:
			q := models.UserQuestionUsage{
				UserID: task.UserID, QuestionID: task.QuestionID,
				CreatedAt: task.Time, UpdatedAt: task.Time,
			}
			if task.Type == constant.TaskTypeStudy {
				q.StudyCount, q.LastStudiedAt = 1, &task.Time
			} else {
				q.PracticeCount, q.LastPracticedAt = 1, &task.Time
			}
			questions = append(questions, q)
		case constant.TaskTypeUsage:
			projects = append(projects, models.UserProjectUsage{
				UserID: task.UserID, ProjectID: task.ProjectID, UsageCount: 1,
				LastUsedAt: task.Time, CreatedAt: task.Time, UpdatedAt: task.Time,
			})
		default:
			return fmt.Errorf("unknown task type: %s", task.Type)
		}
	}

	if len(questions) != 0 {
		updates := clause.Assignments(map[string]any{
			"study_count":       gorm.Expr("COALESCE(study_count, 0) + VALUES(study_count)"),
			"practice_count":    gorm.Expr("COALESCE(practice_count, 0) + VALUES(practice_count)"),
			"last_studied_at":   latestTime("last_studied_at"),
			"last_practiced_at": latestTime("last_practiced_at"),
			"updated_at":        latestTime("updated_at"),
		})
		if err := tx.Clauses(clause.OnConflict{DoUpdates: updates}).Create(&questions).Error; err != nil {
			return err
		}
	}
	if len(projects) != 0 {
		updates := clause.Assignments(map[string]any{
			"usage_count":  gorm.Expr("COALESCE(usage_count, 0) + VALUES(usage_count)"),
			"last_used_at": latestTime("last_used_at"),
			"updated_at":   latestTime("updated_at"),
		})
		return tx.Clauses(clause.OnConflict{DoUpdates: updates}).Create(&projects).Error
	}
	return nil
}

// GREATEST 遇到任一 NULL 时返回 NULL，例如仅学习过的题首次练习。
func latestTime(column string) clause.Expr {
	return gorm.Expr(fmt.Sprintf("COALESCE(GREATEST(%[1]s, VALUES(%[1]s)), %[1]s, VALUES(%[1]s))", column))
}

// 保留现有日志分析依赖的逐题事件，省去重复的 task_processed_successfully 日志。
func logUsage(ctx context.Context, task *QuestionTask) {
	fields := map[string]any{
		"action":  "synced_" + task.Type + "_to_db",
		"user_id": task.UserID,
	}
	if task.Type == constant.TaskTypeUsage {
		fields["project_id"] = task.ProjectID
	} else {
		fields["question_id"] = task.QuestionID
	}
	logger.InfoCtx(ctx, fields)
}
