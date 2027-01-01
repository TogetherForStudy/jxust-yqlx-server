package response

import (
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
)

// QuestionProjectResponse 项目响应
type QuestionProjectResponse struct {
	ID            uint      `json:"id"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	Version       int       `json:"version"`
	Sort          int       `json:"sort"`
	IsActive      bool      `json:"is_active"`
	QuestionCount int64     `json:"question_count"` // 题目总数
	UserCount     int64     `json:"user_count"`     // 使用过该项目的用户数
	UsageCount    int64     `json:"usage_count"`    // 项目内题目总刷题次数（学习+练习）
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// QuestionListResponse 题目列表响应（只返回ID数组）
type QuestionListResponse struct {
	QuestionIDs []uint `json:"question_ids"` // 题目ID数组（顺序或乱序）
}

// QuestionResponse 题目响应（包含完整信息）
type QuestionResponse struct {
	ID            uint               `json:"id"`
	ProjectID     uint               `json:"project_id"`
	ParentID      *uint              `json:"parent_id,omitempty"` // 父题目ID
	Type          int8               `json:"type"`                // 0=父题，1=选择题，2=简答题，3=判断题，4=多选题
	Title         string             `json:"title"`
	Options       []string           `json:"options,omitempty"` // 选择题选项
	Answer        string             `json:"answer"`            // 正确答案
	Content       *QuestionContent   `json:"content,omitempty"`
	Sort          int                `json:"sort"`                    // 排序
	StudyCount    int                `json:"study_count"`             // 学习次数
	PracticeCount int                `json:"practice_count"`          // 做题次数
	SubQuestions  []QuestionResponse `json:"sub_questions,omitempty"` // 子题（题目分组）
}

// QuestionContent 缺省的字段使用题目原文。选项按从 0 开始的下标索引。
type QuestionContent struct {
	Version  int                        `json:"version"`
	Title    []QuestionBlock            `json:"title,omitempty"`
	Answer   []QuestionBlock            `json:"answer,omitempty"`
	Options  map[string][]QuestionBlock `json:"options,omitempty"`
	Formulas map[string]QuestionFormula `json:"formulas,omitempty"`
}

type QuestionBlock struct {
	Type    string            `json:"type"`
	Runs    []QuestionRun     `json:"runs,omitempty"`
	Quote   bool              `json:"quote,omitempty"`
	Prefix  string            `json:"prefix,omitempty"`
	Indent  int               `json:"indent,omitempty"`
	Level   int               `json:"level,omitempty"`
	Code    string            `json:"code,omitempty"`
	Rows    [][][]QuestionRun `json:"rows,omitempty"`
	Align   []string          `json:"align,omitempty"`
	Src     string            `json:"src,omitempty"`
	Preview string            `json:"preview,omitempty"`
	Alt     string            `json:"alt,omitempty"`
	Width   int               `json:"width,omitempty"`
	Height  int               `json:"height,omitempty"`
}

type QuestionRun struct {
	Text  string `json:"text,omitempty"`
	Style string `json:"style,omitempty"`
	Math  string `json:"math,omitempty"`
	Blank int    `json:"blank,omitempty"`
}

type QuestionFormula struct {
	TeX    string  `json:"tex"`
	SVG    string  `json:"svg"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Depth  float64 `json:"depth"`
}

type AdminQuestionProjectResponse struct {
	ID            uint      `json:"id"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	Version       int       `json:"version"`
	Sort          int       `json:"sort"`
	IsActive      bool      `json:"is_active"`
	QuestionCount int64     `json:"question_count"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type AdminQuestionResponse struct {
	ID           uint                    `json:"id"`
	ProjectID    uint                    `json:"project_id"`
	ParentID     *uint                   `json:"parent_id,omitempty"`
	Type         int8                    `json:"type"`
	Title        string                  `json:"title"`
	Options      []string                `json:"options,omitempty"`
	Answer       string                  `json:"answer"`
	Content      *QuestionContent        `json:"content,omitempty"`
	Sort         int                     `json:"sort"`
	IsActive     bool                    `json:"is_active"`
	CreatedAt    time.Time               `json:"created_at"`
	UpdatedAt    time.Time               `json:"updated_at"`
	SubQuestions []AdminQuestionResponse `json:"sub_questions,omitempty"`
}

// ToQuestionProjectResponse 转换为项目响应
func ToQuestionProjectResponse(project *models.QuestionProject, questionCount int64, userCount, usageCount int64) QuestionProjectResponse {
	return QuestionProjectResponse{
		ID:            project.ID,
		Name:          project.Name,
		Description:   project.Description,
		Version:       project.Version,
		Sort:          project.Sort,
		IsActive:      project.IsActive,
		QuestionCount: questionCount,
		UserCount:     userCount,
		UsageCount:    usageCount,
		CreatedAt:     project.CreatedAt,
		UpdatedAt:     project.UpdatedAt,
	}
}
