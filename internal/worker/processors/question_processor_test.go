package processors

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/metrics"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/worker"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// 使用已迁移的 MySQL 测试库（DSN 带 parseTime=true）。在同一连接的临时表内
// 验证事务、唯一索引和 MySQL 的 ON DUPLICATE KEY UPDATE 语义。
func TestQuestionBatchReplay(t *testing.T) {
	dsn := os.Getenv("GOJXUST_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set GOJXUST_TEST_MYSQL_DSN to run the MySQL integration test")
	}
	db, err := gorm.Open(mysql.Open(dsn))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	err = db.Connection(func(conn *gorm.DB) error {
		for _, table := range []string{"question_sync_checkpoints", "user_question_usages", "user_project_usages"} {
			// MySQL 不允许 CREATE ... LIKE 中两个表同名，先复制表结构。
			if err := conn.Exec("CREATE TEMPORARY TABLE source_" + table + " LIKE " + table).Error; err != nil {
				return err
			}
			if err := conn.Exec("CREATE TEMPORARY TABLE " + table + " LIKE source_" + table).Error; err != nil {
				return err
			}
		}
		testQuestionBatchReplay(t, conn.Session(&gorm.Session{NewDB: true}))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func testQuestionBatchReplay(t *testing.T, db *gorm.DB) {
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)
	older := now.Add(-time.Hour)
	batch := &worker.Batch{
		ID:      "first",
		Current: func(context.Context) (bool, error) { return true, nil },
	}
	for _, task := range []QuestionTask{
		{Type: constant.TaskTypeStudy, UserID: 1, QuestionID: 2, Time: now},
		{Type: constant.TaskTypeStudy, UserID: 1, QuestionID: 2, Time: older},
		{Type: constant.TaskTypePractice, UserID: 1, QuestionID: 2, Time: older},
		{Type: constant.TaskTypeUsage, UserID: 1, ProjectID: 3, Time: now},
	} {
		data, err := task.Marshal()
		if err != nil {
			t.Fatal(err)
		}
		batch.Data = append(batch.Data, string(data))
	}

	// 第一张表已写完，第二张表发生错误，重试后不能多计或漏计。
	injected := errors.New("project write failed")
	err := db.Callback().Create().Before("gorm:create").Register("test:fail_once", func(tx *gorm.DB) {
		if tx.Statement.Table == "user_project_usages" {
			tx.AddError(injected)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	metrics.Default.Take(time.Now().Add(time.Minute), nil)
	p := NewQuestionTaskProcessor(db)
	if err := p.ProcessBatch(ctx, batch); !errors.Is(err, injected) {
		t.Fatalf("expected rollback, got %v", err)
	}
	if err := db.Callback().Create().Remove("test:fail_once"); err != nil {
		t.Fatal(err)
	}

	// 重试成功、确认丢失重放、下一批到达、上一批迟到的消费者。
	second := &worker.Batch{ID: "second", Current: batch.Current, Data: batch.Data[2:]}
	for _, b := range []*worker.Batch{batch, batch, second} {
		if err := p.ProcessBatch(ctx, b); err != nil {
			t.Fatal(err)
		}
	}
	batch.Current = func(context.Context) (bool, error) { return false, nil }
	if err := p.ProcessBatch(ctx, batch); err != nil {
		t.Fatal(err)
	}

	var study, practice, visits int
	for _, m := range metrics.Default.Take(time.Now().Add(time.Minute), nil) {
		study += m.Study.Questions[2]
		practice += m.Practice.Questions[2]
		visits += m.Projects[3]
	}
	if study != 2 || practice != 2 || visits != 2 {
		t.Fatal("replayed metrics", study, practice, visits)
	}
	var q models.UserQuestionUsage
	if err := db.First(&q).Error; err != nil {
		t.Fatal(err)
	}
	if q.StudyCount != 2 || q.PracticeCount != 2 || q.LastStudiedAt == nil || !q.LastStudiedAt.Equal(now) ||
		q.LastPracticedAt == nil || !q.LastPracticedAt.Equal(older) || !q.UpdatedAt.Equal(now) {
		t.Fatalf("unexpected question usage: %+v", q)
	}
	var project models.UserProjectUsage
	if err := db.First(&project).Error; err != nil || project.UsageCount != 2 {
		t.Fatalf("unexpected project usage: %+v, err=%v", project, err)
	}
}
