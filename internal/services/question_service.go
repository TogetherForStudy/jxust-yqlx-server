package services

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/apperr"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/pkg/cache"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/worker/processors"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"

	json "github.com/bytedance/sonic"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"
)

type QuestionService struct {
	db             *gorm.DB
	featureService *FeatureService
	loads          singleflight.Group
}

func NewQuestionService(db *gorm.DB, featureService *FeatureService) *QuestionService {
	return &QuestionService{
		db:             db,
		featureService: featureService,
	}
}

// ===================== 项目查询 =====================

// GetProjectByID 根据ID获取项目
func (s *QuestionService) GetProjectByID(ctx context.Context, projectID uint) (*models.QuestionProject, error) {
	var project models.QuestionProject
	if err := s.db.WithContext(ctx).First(&project, projectID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperr.New(constant.CommonNotFound)
		}
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}
	return &project, nil
}

func (s *QuestionService) loadQuestionProjects(ctx context.Context) ([]response.QuestionProjectResponse, error) {
	var projects []models.QuestionProject
	if err := s.db.WithContext(ctx).Where("is_active = ?", true).
		Order("sort ASC, created_at DESC").Find(&projects).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("获取项目列表失败: %w", err))
	}

	var counts []struct {
		ProjectID uint
		Count     int64
	}
	if len(projects) > 0 {
		err := s.db.WithContext(ctx).Model(&models.Question{}).
			Select("project_id, COUNT(*) AS count").
			Where("project_id IN ? AND is_active = ? AND parent_id IS NULL", collectProjectIDs(projects), true).
			Group("project_id").Find(&counts).Error
		if err != nil {
			return nil, apperr.Wrap(constant.CommonInternal, err)
		}
	}
	byID := make(map[uint]int64, len(counts))
	for _, row := range counts {
		byID[row.ProjectID] = row.Count
	}
	result := make([]response.QuestionProjectResponse, 0, len(projects))
	for i := range projects {
		p := &projects[i]
		result = append(result, response.ToQuestionProjectResponse(p, byID[p.ID], 0, 0))
	}
	return result, nil
}

// GetProjects 仅共享项目元数据。灰度权限和 Redis 实时统计按请求读取。
func (s *QuestionService) GetProjects(ctx context.Context, userID uint) ([]response.QuestionProjectResponse, error) {
	projects, err := questionData(ctx, s, constant.QuestionProjectsKey, func() ([]response.QuestionProjectResponse, error) {
		return s.loadQuestionProjects(ctx)
	})
	if err != nil {
		return nil, err
	}

	var gray map[string]bool
	var features []string
	if s.featureService != nil {
		gray, err = s.featureService.GetEnabledProjectFeatures(ctx)
		if err != nil {
			return nil, err
		}
		if len(gray) > 0 {
			features, _ = s.featureService.GetUserFeatures(ctx, userID)
		}
	}
	result := make([]response.QuestionProjectResponse, 0, len(projects))
	for _, p := range projects {
		key := fmt.Sprintf("review.project.%d", p.ID)
		if gray[key] && !slices.Contains(features, key) {
			continue
		}
		result = append(result, p)
	}
	if len(result) == 0 || cache.GlobalCache == nil {
		return result, nil
	}

	pipe := cache.GlobalCache.Pipeline()
	users := make([]*redis.IntCmd, len(result))
	usage := make([]*redis.StringCmd, len(result))
	for i, p := range result {
		users[i] = pipe.SCard(ctx, fmt.Sprintf("project:users:%d", p.ID))
		usage[i] = pipe.Get(ctx, fmt.Sprintf("project:usage:%d", p.ID))
	}
	// 缺失的计数按 0 展示，避免逐项目回退到 MySQL。
	_, _ = pipe.Exec(ctx)
	for i := range result {
		result[i].UserCount = users[i].Val()
		result[i].UsageCount, _ = usage[i].Int64()
	}
	return result, nil
}

// GetQuestions 只缓存有序 ID，乱序请求在独立副本上洗牌。
func (s *QuestionService) GetQuestions(ctx context.Context, userID uint, req *request.GetQuestionRequest) (*response.QuestionListResponse, error) {
	key := fmt.Sprintf(constant.QuestionListKey, req.ProjectID)
	ids, err := questionData(ctx, s, key, func() ([]uint, error) {
		var ids []uint
		err := s.db.WithContext(ctx).Model(&models.Question{}).
			Where("project_id = ? AND is_active = ? AND parent_id IS NULL", req.ProjectID, true).
			Order("sort ASC, id ASC").Pluck("id", &ids).Error
		if err != nil {
			return nil, apperr.Wrap(constant.CommonInternal, fmt.Errorf("获取题目列表失败: %w", err))
		}
		return ids, nil
	})
	if err != nil {
		return nil, err
	}

	task := processors.QuestionTask{
		Type: constant.TaskTypeUsage, UserID: userID, ProjectID: req.ProjectID, Time: time.Now(),
	}
	if err := enqueueQuestionUsage(ctx, req.ProjectID, &task, ""); err != nil {
		return nil, err
	}
	if req.Random {
		ids = slices.Clone(ids)
		rand.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	}
	return &response.QuestionListResponse{QuestionIDs: ids}, nil
}

func decodeQuestionContent(raw []byte) *response.QuestionContent {
	if len(raw) == 0 {
		return nil
	}
	var content response.QuestionContent
	if json.Unmarshal(raw, &content) != nil || content.Version != constant.QuestionContentVersion {
		return nil
	}
	return &content
}

// 静态部分只在缓存未命中时构造。
func toQuestionResponse(question *models.Question) response.QuestionResponse {
	resp := response.QuestionResponse{
		ID:        question.ID,
		ProjectID: question.ProjectID,
		ParentID:  question.ParentID,
		Type:      int8(question.Type),
		Title:     question.Title,
		Answer:    question.Answer,
		Content:   decodeQuestionContent(question.Content),
		Sort:      question.Sort,
	}

	// 解析选项
	if question.Type.HasOptions() && question.Options != nil {
		var options []string
		err := json.Unmarshal(question.Options, &options)
		if err != nil {
			return resp
		}
		resp.Options = options
	}

	// 转换子题
	if len(question.SubQuestions) > 0 {
		for i := range question.SubQuestions {
			resp.SubQuestions = append(resp.SubQuestions, toQuestionResponse(&question.SubQuestions[i]))
		}
	}

	return resp
}

// GetQuestionByID 一次查询取回主、子题的个人统计，不将个人数据写入题目缓存。
func (s *QuestionService) GetQuestionByID(ctx context.Context, userID, questionID uint) (*response.QuestionResponse, error) {
	key := fmt.Sprintf(constant.QuestionDetailKey, questionID)
	question, err := questionData(ctx, s, key, func() (response.QuestionResponse, error) {
		var q models.Question
		// 材料中的填空编号按子题顺序引用，详情和缓存需要稳定的排序。
		err := s.db.WithContext(ctx).Preload("SubQuestions", func(tx *gorm.DB) *gorm.DB {
			return tx.Where("is_active = ?", true).Order("sort ASC, id ASC")
		}).First(&q, questionID).Error
		if err == gorm.ErrRecordNotFound {
			return response.QuestionResponse{}, apperr.New(constant.QuestionNotFound)
		}
		if err != nil {
			return response.QuestionResponse{}, apperr.Wrap(constant.CommonInternal, err)
		}
		if !q.IsActive {
			return response.QuestionResponse{}, apperr.New(constant.QuestionDisabled)
		}
		return toQuestionResponse(&q), nil
	})
	if err != nil {
		return nil, err
	}
	s.markProjectOnline(ctx, question.ProjectID, userID)

	question.SubQuestions = slices.Clone(question.SubQuestions)
	ids := make([]uint, 0, 1+len(question.SubQuestions))
	ids = append(ids, question.ID)
	targets := map[uint]*response.QuestionResponse{question.ID: &question}
	for i := range question.SubQuestions {
		sub := &question.SubQuestions[i]
		ids = append(ids, sub.ID)
		targets[sub.ID] = sub
	}
	var usages []models.UserQuestionUsage
	if err := s.db.WithContext(ctx).Select("question_id", "study_count", "practice_count").
		Where("user_id = ? AND question_id IN ?", userID, ids).Find(&usages).Error; err != nil {
		return nil, apperr.Wrap(constant.CommonInternal, err)
	}
	for _, usage := range usages {
		target := targets[usage.QuestionID]
		target.StudyCount = usage.StudyCount
		target.PracticeCount = usage.PracticeCount
	}
	return &question, nil
}

func (s *QuestionService) RecordStudy(ctx context.Context, userID uint, req *request.RecordStudyRequest, idempotencyKey string) (uint, error) {
	return s.recordQuestion(ctx, userID, req.QuestionID, constant.TaskTypeStudy, idempotencyKey)
}

func (s *QuestionService) SubmitPractice(ctx context.Context, userID uint, req *request.SubmitPracticeRequest, idempotencyKey string) (uint, error) {
	return s.recordQuestion(ctx, userID, req.QuestionID, constant.TaskTypePractice, idempotencyKey)
}

func (s *QuestionService) recordQuestion(ctx context.Context, userID, questionID uint, action, idempotencyKey string) (uint, error) {
	// 以服务端的归属为准，提交无需加载题干、选项和子题。
	key := fmt.Sprintf(constant.QuestionProjectIDKey, questionID)
	projectID, err := questionData(ctx, s, key, func() (uint, error) {
		var q models.Question
		err := s.db.WithContext(ctx).Select("project_id").Take(&q, questionID).Error
		if err == gorm.ErrRecordNotFound {
			return 0, apperr.New(constant.QuestionNotFound)
		}
		if err != nil {
			return 0, apperr.Wrap(constant.CommonInternal, err)
		}
		return q.ProjectID, nil
	})
	if err != nil {
		return 0, err
	}

	task := processors.QuestionTask{
		Type: action, UserID: userID, QuestionID: questionID, Time: time.Now(),
	}
	return projectID, enqueueQuestionUsage(ctx, projectID, &task, idempotencyKey)
}

// 本机只合并唤醒信号，任务始终由 Redis 保存，跨实例提交由轮询兜底。
var questionUsageReady = make(chan struct{}, 1)

func QuestionUsageReady() <-chan struct{} { return questionUsageReady }

// 先入队再更新展示统计。统计键异常时任务已经受理，避免客户端重试造成重复计数。
var pushQuestionUsage = redis.NewScript(`
if KEYS[4] and redis.call('EXISTS', KEYS[4]) == 1 then return 2 end
if redis.call('LLEN', KEYS[1]) >= tonumber(ARGV[1]) then return 0 end
redis.call('LPUSH', KEYS[1], ARGV[2])
if KEYS[4] then redis.call('SET', KEYS[4], '1', 'EX', ARGV[6]) end
local count
if ARGV[3] == 'usage' then
    count = redis.pcall('SADD', KEYS[2], ARGV[4])
else
    count = redis.pcall('INCR', KEYS[2])
end
local online = redis.pcall('ZADD', KEYS[3], ARGV[5], ARGV[4])
if type(count) == 'table' or type(online) == 'table' then return -1 end
return 1
`)

func enqueueQuestionUsage(ctx context.Context, projectID uint, task *processors.QuestionTask, idempotencyKey string) error {
	if cache.GlobalCache == nil {
		return apperr.New(constant.CommonServiceUnavailable)
	}
	data, err := task.Marshal()
	if err != nil {
		return apperr.Wrap(constant.CommonInternal, err)
	}
	countKey := fmt.Sprintf("project:usage:%d", projectID)
	if task.Type == constant.TaskTypeUsage {
		countKey = fmt.Sprintf("project:users:%d", projectID)
	}
	keys := []string{constant.QuestionUsageQueue, countKey, fmt.Sprintf("online:project:%d", projectID)}
	if idempotencyKey != "" {
		keys = append(keys, fmt.Sprintf(constant.QuestionUsageDedupKey, task.UserID, task.Type, task.QuestionID, idempotencyKey))
	}
	status, err := cache.GlobalCache.RunScript(ctx, pushQuestionUsage, keys,
		constant.QuestionQueueLimit, data, task.Type, task.UserID, task.Time.Unix(), int(constant.IdempotencyExpiration/time.Second)).Int()
	if err != nil {
		return apperr.Wrap(constant.CommonServiceUnavailable, err)
	}
	if status == 2 {
		return nil // 同一记录已经入队
	}
	if status == 0 {
		return apperr.Wrap(constant.CommonServiceUnavailable, fmt.Errorf("刷题队列已达上限 %d", constant.QuestionQueueLimit))
	}
	select {
	case questionUsageReady <- struct{}{}:
	default:
	}
	if status < 0 {
		logger.WarnCtx(ctx, map[string]any{"action": "project_stat_update_failed", "project_id": projectID})
	}
	return nil
}

func (s *QuestionService) markProjectOnline(ctx context.Context, projectID, userID uint) {
	if cache.GlobalCache == nil || projectID == 0 || userID == 0 {
		return
	}

	userIDStr := strconv.FormatUint(uint64(userID), 10)
	projectOnlineKey := fmt.Sprintf("online:project:%d", projectID)
	onlineNow := float64(time.Now().Unix())
	_ = cache.GlobalCache.ZAdd(ctx, projectOnlineKey, onlineNow, userIDStr)
}
