package response

import (
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/models"
)

type MealDrawStatus struct {
	*models.Meal
	Period         string    `json:"period"`
	RefreshAfterMS int64     `json:"refresh_after_ms"`
	NextDrawAt     time.Time `json:"next_draw_at"`
}

type MealHistoryItem struct {
	ID        uint      `json:"id"`
	MealID    uint      `json:"meal_id"`
	Campus    string    `json:"campus"`
	Name      string    `json:"name"`
	Location  string    `json:"location"`
	Tip       string    `json:"tip"`
	CreatedAt time.Time `json:"created_at"`
	Rating    int8      `json:"rating"`
}

type AdminMeal struct {
	models.Meal
	Likes    int64 `json:"likes"`
	Dislikes int64 `json:"dislikes"`
}
