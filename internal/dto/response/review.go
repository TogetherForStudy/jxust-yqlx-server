package response

import "github.com/TogetherForStudy/jxust-yqlx-server/internal/models"

type TeacherReviewPage struct {
	Data        []models.TeacherReview `json:"data"`
	Total       int64                  `json:"total"`
	Recommended int64                  `json:"recommended"`
	Page        int                    `json:"page"`
	Size        int                    `json:"size"`
}
