package services

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/metrics"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/reports"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/scripts"
	"gorm.io/gorm"
)

type LogService struct {
	db   *gorm.DB
	dir  string
	busy sync.Mutex
}

func NewLogService(db *gorm.DB, dir string) *LogService {
	return &LogService{db: db, dir: dir}
}

type reportJob struct {
	Mode   string             `json:"mode"`
	Data   *reports.Business  `json:"data"`
	Filter *request.LogIssues `json:"filter,omitempty"`
}

func (s *LogService) Overview(ctx context.Context, dates request.LogRange) (*response.LogOverview, error) {
	var result response.LogOverview
	if err := s.preview(ctx, dates, reportJob{Mode: "overview"}, &result); err != nil {
		return nil, err
	}
	used, budget, err := metrics.DiskUsage(s.dir)
	result.ArchiveBytes, result.ArchiveBudget = used, budget
	return &result, err
}

func (s *LogService) Issues(ctx context.Context, req request.LogIssues) (*response.LogIssues, error) {
	var result response.LogIssues
	err := s.preview(ctx, req.LogRange, reportJob{Mode: "issues", Filter: &req}, &result)
	return &result, err
}

func (s *LogService) Trail(ctx context.Context, req request.LogTrail) (*response.LogTrail, error) {
	const size = 30
	start, end, err := reports.DateRange(req.Start, req.End)
	now := time.Now()
	if err != nil || end.After(now) || req.UserID == 0 || req.Page < 1 || req.Page > 10000000 {
		return nil, apperr.Validation()
	}
	if s.dir == "" {
		return nil, apperr.New(constant.CommonServiceUnavailable)
	}
	if !s.busy.TryLock() {
		return nil, apperr.New(constant.CommonConflict)
	}
	defer s.busy.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	today := now.In(start.Location())
	earliest := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, start.Location()).AddDate(0, 0, 1-metrics.TrailDays)
	if start.Before(earliest) {
		start = earliest
	}
	items, damaged, err := metrics.UserTrail(ctx, s.dir, req.UserID, start, end, (req.Page-1)*size, size+1)
	if err != nil {
		return nil, apperr.Wrap(constant.CommonServiceUnavailable, err)
	}
	return &response.LogTrail{Items: items[:min(size, len(items))], HasMore: len(items) > size, Damaged: damaged}, nil
}

func (s *LogService) preview(ctx context.Context, dates request.LogRange, job reportJob, result any) error {
	var output bytes.Buffer
	if err := s.run(ctx, dates, job, &output); err != nil {
		return err
	}
	return json.Unmarshal(output.Bytes(), result)
}

// 生成成功才发送附件头。临时文件只含压缩结果，连接断开或进程退出时自动释放。
func (s *LogService) Download(ctx context.Context, req request.LogDownload) (*os.File, int64, error) {
	if req.Kind != "summary" && req.Kind != "full" {
		return nil, 0, apperr.Validation()
	}
	f, err := os.CreateTemp("", "metrics-*.zip")
	if err != nil {
		return nil, 0, err
	}
	if err := os.Remove(f.Name()); err != nil {
		f.Close()
		os.Remove(f.Name())
		return nil, 0, err
	}
	out := &zipOutput{file: f, remaining: 128 << 20}
	if err := s.run(ctx, req.LogRange, reportJob{Mode: req.Kind}, out); err != nil {
		f.Close()
		return nil, 0, err
	}
	size, err := f.Seek(0, io.SeekCurrent)
	if err == nil {
		_, err = zip.NewReader(f, size)
	}
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		f.Close()
		return nil, 0, err
	}
	return f, size, nil
}

// Bound even a full-year report on a small shared volume.
type zipOutput struct {
	file      *os.File
	remaining int
}

func (w *zipOutput) Write(p []byte) (int, error) {
	if len(p) > w.remaining {
		return 0, errors.New("report exceeds 128 MiB")
	}
	n, err := w.file.Write(p)
	w.remaining -= n
	return n, err
}

func (s *LogService) run(ctx context.Context, dates request.LogRange, job reportJob, out io.Writer) error {
	_, end, err := reports.DateRange(dates.Start, dates.End)
	if err != nil || end.After(time.Now()) {
		return apperr.Validation()
	}
	if s.dir == "" {
		return apperr.New(constant.CommonServiceUnavailable)
	}
	if !s.busy.TryLock() {
		return apperr.New(constant.CommonConflict)
	}
	defer s.busy.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	// 异常样本按日期直接读取，无需查询数据库。
	job.Data = &reports.Business{From: dates.Start, Through: dates.End}
	if job.Mode != "issues" {
		job.Data, err = reports.ReadBusiness(ctx, s.db, dates.Start, dates.End, job.Mode != "full")
		if err != nil {
			return err
		}
	}
	job.Data.LogDir = s.dir
	input, err := json.Marshal(job)
	if err != nil {
		return err
	}
	// 脚本随主程序发布。检索词和数据只经过 stdin，不拼接到命令或脚本。
	args := []string{"python3", "-I", "-B", "-c", scripts.ExportMetrics, "--web"}
	if path, err := exec.LookPath("ionice"); err == nil {
		args = append([]string{path, "-c", "3"}, args...)
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Stdin, cmd.Stdout = bytes.NewReader(input), out
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 75 {
			return apperr.New(constant.CommonConflict)
		}
		return apperr.Wrap(constant.CommonServiceUnavailable, err)
	}
	return nil
}
