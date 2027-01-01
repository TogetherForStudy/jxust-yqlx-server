package services

import (
	"slices"
	"testing"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
	"github.com/gin-gonic/gin/binding"
	"gorm.io/datatypes"
)

func TestAdminParentQuestionBinding(t *testing.T) {
	var req request.AdminCreateQuestionRequest
	if err := binding.JSON.BindBody([]byte(`{"project_id":72,"title":"材料"}`), &req); err == nil {
		t.Fatal("missing type should be rejected")
	}
	if err := binding.JSON.BindBody([]byte(`{"project_id":72,"type":0,"title":"材料"}`), &req); err != nil {
		t.Fatal(err)
	}
	parent := models.Question{ProjectID: req.ProjectID, Type: models.QuestionType(*req.Type), Title: req.Title}
	if err := validateAdminQuestionModel(&parent); err != nil {
		t.Fatal(err)
	}
	parent.ParentID = &req.ProjectID
	if err := validateAdminQuestionModel(&parent); err == nil {
		t.Fatal("nested parent should be rejected")
	}
}

func TestAdminQuestionTypes(t *testing.T) {
	for _, kind := range []models.QuestionType{models.QuestionTypeChoice, models.QuestionTypeMultiple} {
		options := []string{"A. 第一行\n   **说明文字**", "B. 第二项", "C. 第三项"}
		raw, err := normalizeQuestionOptions(kind, options)
		if err != nil {
			t.Fatal(err)
		}
		q := models.Question{ProjectID: 72, Type: kind, Title: "多选", Options: raw, Answer: "AC"}
		if err := validateAdminQuestionModel(&q); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(toQuestionResponse(&q).Options, options) || !slices.Equal(toAdminQuestionResponse(q, false, true).Options, options) {
			t.Fatalf("type %d lost multiline options", kind)
		}
		if _, err := normalizeQuestionOptions(kind, nil); err == nil {
			t.Fatalf("type %d requires options", kind)
		}
	}
	for input, want := range map[string]string{"对": "正确", "A": "正确", "是": "正确", "false": "错误", "B": "错误", "错": "错误"} {
		answer, err := normalizeQuestionAnswer(models.QuestionTypeJudgment, input)
		if err != nil || answer != want {
			t.Fatalf("judgment %q: got %q, %v", input, answer, err)
		}
		q := models.Question{ProjectID: 72, Type: models.QuestionTypeJudgment, Title: "判断", Answer: answer}
		if err := validateAdminQuestionModel(&q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := normalizeQuestionAnswer(models.QuestionTypeJudgment, "AB"); err == nil {
		t.Fatal("invalid judgment should be rejected")
	}
}

func TestToAdminQuestionResponseContent(t *testing.T) {
	parentContent := datatypes.JSON(`{"version":1,"title":[{"type":"paragraph","runs":[{"text":"Material "},{"blank":1}]}]}`)
	childContent := datatypes.JSON(`{"version":1,"title":[{"type":"paragraph","runs":[{"math":"m0"}]}],"formulas":{"m0":{"tex":"x^2","svg":"<svg/>","width":1.2,"height":1.0,"depth":0.1}}}`)
	unknownVersion := datatypes.JSON(`{"version":99,"title":[{"type":"paragraph","runs":[{"text":"future"}]}]}`)

	parentID := uint(10)
	parent := models.Question{
		ID:        parentID,
		ProjectID: 72,
		Type:      0,
		Title:     "Material [blank:1]",
		Content:   parentContent,
		SubQuestions: []models.Question{
			{
				ID:        11,
				ProjectID: 72,
				ParentID:  &parentID,
				Type:      models.QuestionTypeChoice,
				Title:     "$x^2$",
				Options:   datatypes.JSON(`["A. 1","B. 2"]`),
				Answer:    "A",
				Content:   childContent,
			},
			{
				ID:        12,
				ProjectID: 72,
				ParentID:  &parentID,
				Type:      models.QuestionTypeEssay,
				Title:     "future",
				Answer:    "ans",
				Content:   unknownVersion,
			},
		},
	}

	withoutContent := toAdminQuestionResponse(parent, true, false)
	if withoutContent.Content != nil {
		t.Fatalf("expected parent content omitted when includeContent=false")
	}
	if len(withoutContent.SubQuestions) != 2 || withoutContent.SubQuestions[0].Content != nil {
		t.Fatalf("expected child content omitted when includeContent=false")
	}

	withContent := toAdminQuestionResponse(parent, true, true)
	if withContent.Content == nil || len(withContent.Content.Title) != 1 || withContent.Content.Title[0].Runs[1].Blank != 1 {
		t.Fatalf("unexpected parent content: %+v", withContent.Content)
	}
	if len(withContent.SubQuestions) != 2 {
		t.Fatalf("expected 2 sub questions, got %d", len(withContent.SubQuestions))
	}
	if withContent.SubQuestions[0].Content == nil || withContent.SubQuestions[0].Content.Formulas["m0"].TeX != "x^2" {
		t.Fatalf("unexpected child[0] content: %+v", withContent.SubQuestions[0].Content)
	}
	if withContent.SubQuestions[1].Content != nil {
		t.Fatalf("expected unsupported content version to be ignored, got %+v", withContent.SubQuestions[1].Content)
	}
}
