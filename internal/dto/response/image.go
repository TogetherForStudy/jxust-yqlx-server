package response

import "time"

type ImageResponse struct {
	ID           uint      `json:"id"`
	Filename     string    `json:"filename"`
	OriginalName string    `json:"original_name"`
	Path         string    `json:"path"`
	URL          string    `json:"url"`
	SignedURL    string    `json:"signed_url"`
	MimeType     string    `json:"mime_type"`
	Size         int64     `json:"size"`
	Note         string    `json:"note"`
	UploaderID   uint      `json:"uploader_id"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type SignImageResponse struct {
	Sign      string `json:"sign"`
	ExpireAt  int64  `json:"expire_at"`
	SignedURL string `json:"signed_url"`
}
