package request

type DrawMealRequest struct {
	Campus     string `json:"campus" binding:"required,oneof=三江东园 三江西园 红旗校区 南昌校区"`
	PreviousID uint   `json:"previous_id"`
}

type RateMealRequest struct {
	Rating *int8 `json:"rating" binding:"required,oneof=-1 0 1"`
}

type MealAvailability struct {
	LunchAvailable  *bool `json:"lunch_available,omitempty" form:"lunch_available"`
	DinnerAvailable *bool `json:"dinner_available,omitempty" form:"dinner_available"`
	SupperAvailable *bool `json:"supper_available,omitempty" form:"supper_available"`
}

type CreateMealRequest struct {
	Campus   string `json:"campus" binding:"required,oneof=三江东园 三江西园 红旗校区 南昌校区"`
	Name     string `json:"name" binding:"required,max=64"`
	Location string `json:"location" binding:"max=100"`
	Tip      string `json:"tip"`
	MealAvailability
}

type UpdateMealRequest struct {
	Campus   string  `json:"campus" binding:"required,oneof=三江东园 三江西园 红旗校区 南昌校区"`
	Name     string  `json:"name" binding:"required,max=64"`
	Location string  `json:"location" binding:"max=100"`
	Tip      *string `json:"tip,omitempty"`
	MealAvailability
}

type SetMealStatusRequest struct {
	Enabled *bool `json:"enabled,omitempty"`
	MealAvailability
}

type MealPageRequest struct {
	Page int `form:"page,default=1" binding:"min=1,max=10000000"`
	Size int `form:"size,default=20" binding:"min=1,max=100"`
}

type ListMealsRequest struct {
	MealPageRequest
	Campus  string `form:"campus" binding:"omitempty,oneof=三江东园 三江西园 红旗校区 南昌校区"`
	Query   string `form:"q" binding:"max=100"`
	Enabled *bool  `form:"enabled"`
	MealAvailability
}
