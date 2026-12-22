package request

type CreateMCPTokenRequest struct {
	Name string `json:"name" binding:"omitempty,max=32"`
}
