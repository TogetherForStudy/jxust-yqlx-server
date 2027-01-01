package request

type LogRange struct {
	Start string `form:"start" binding:"required,datetime=2006-01-02"`
	End   string `form:"end" binding:"required,datetime=2006-01-02"`
}

type LogIssues struct {
	LogRange
	Keyword string `form:"q" json:"q" binding:"max=120"`
	Action  string `form:"action" json:"action" binding:"omitempty,oneof=slow_request http_error_response panic_recovered mcp_slow auth_admin_login_limited"`
	Page    int    `form:"page,default=1" json:"page" binding:"min=1"`
	Size    int    `form:"size,default=20" json:"size" binding:"min=1,max=50"`
}

type LogDownload struct {
	LogRange
	Kind string `form:"kind" binding:"required,oneof=summary full"`
}

type LogTrail struct {
	Start  string `json:"start" binding:"required,datetime=2006-01-02"`
	End    string `json:"end" binding:"required,datetime=2006-01-02"`
	UserID uint   `json:"user_id" binding:"required,max=4294967295"`
	Page   int    `json:"page" binding:"required,min=1,max=10000000"`
}
