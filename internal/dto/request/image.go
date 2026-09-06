package request

type SignImageRequest struct {
	URI           string `json:"uri" binding:"required"`
	ExpireSeconds int64  `json:"expire_seconds"`
}

type ListImagesRequest struct {
	Query string `form:"q"`
	Page  int    `form:"page,default=1"`
	Size  int    `form:"size,default=20"`
}

type UpdateImageRequest struct {
	Note         *string `json:"note"`
	OriginalName *string `json:"original_name"`
}
