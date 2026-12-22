package handlers

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/request"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/handlers/helper"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/logger"

	"github.com/gin-gonic/gin"
)

type ImageHandler struct {
	service *services.ImageService
}

func NewImageHandler(service *services.ImageService) *ImageHandler {
	return &ImageHandler{service: service}
}

func (h *ImageHandler) Sign(c *gin.Context) {
	var req request.SignImageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	out, err := h.service.Sign(req.URI, req.ExpireSeconds)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, out)
}

func (h *ImageHandler) Upload(c *gin.Context) {
	// multipart 头开销，限制略大于文件上限
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.service.MaxBytes()+256<<10)
	file, err := c.FormFile("file")
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			helper.HandleErrCode(c, constant.StoreImageTooLarge)
			return
		}
		logger.ErrorGin(c, map[string]any{
			"action":  "upload_image",
			"message": "读取上传图片失败",
			"error":   err.Error(),
		})
		helper.HandleErrCode(c, constant.StoreFileUploadFailed)
		return
	}
	if file.Size > 0 && file.Size > h.service.MaxBytes() {
		helper.HandleErrCode(c, constant.StoreImageTooLarge)
		return
	}

	src, err := file.Open()
	if err != nil {
		logger.ErrorGin(c, map[string]any{
			"action":    "upload_image",
			"message":   "打开上传图片失败",
			"error":     err.Error(),
			"file_name": file.Filename,
		})
		helper.HandleErrCode(c, constant.StoreFileOpenFailed)
		return
	}
	defer src.Close()

	out, err := h.service.Save(c.Request.Context(), src, file.Filename, c.PostForm("note"), helper.GetUserID(c))
	if err != nil {
		logger.ErrorGin(c, map[string]any{
			"action":    "upload_image",
			"message":   "保存图片失败",
			"error":     err.Error(),
			"file_name": file.Filename,
		})
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, out)
}

func (h *ImageHandler) List(c *gin.Context) {
	var req request.ListImagesRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.Size <= 0 {
		req.Size = 20
	}
	items, total, err := h.service.List(c.Request.Context(), req.Query, req.Page, req.Size)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.PageSuccessResponse(c, items, total, req.Page, req.Size)
}

func (h *ImageHandler) Get(c *gin.Context) {
	id, ok := parseImageID(c)
	if !ok {
		return
	}
	item, err := h.service.Get(c.Request.Context(), id)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, item)
}

func (h *ImageHandler) Update(c *gin.Context) {
	id, ok := parseImageID(c)
	if !ok {
		return
	}
	var req request.UpdateImageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return
	}
	item, err := h.service.Update(c.Request.Context(), id, req.Note, req.OriginalName)
	if err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, item)
}

func (h *ImageHandler) Delete(c *gin.Context) {
	id, ok := parseImageID(c)
	if !ok {
		return
	}
	if err := h.service.Delete(c.Request.Context(), id); err != nil {
		helper.HandleError(c, err)
		return
	}
	helper.SuccessResponse(c, "删除成功")
}

func parseImageID(c *gin.Context) (uint, bool) {
	id64, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id64 == 0 {
		helper.HandleErrCode(c, constant.CommonBadRequest)
		return 0, false
	}
	return uint(id64), true
}

// Serve 在 OpenResty 尚未切 /images/ 时由 API 进程兜底出图，不影响 /api 路由。
func (h *ImageHandler) Serve(c *gin.Context) {
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		helper.HandleErrCode(c, constant.CommonMethodNotAllowed)
		return
	}
	rel := strings.TrimPrefix(c.Param("filepath"), "/")
	if !validImageRelPath(rel) {
		helper.HandleErrCode(c, constant.CommonNotFound)
		return
	}
	if h.service.SignRequired() {
		uri := constant.DefaultImageURLPath + "/" + rel
		if err := h.service.VerifySign(uri, c.Query(constant.ImageSignQueryKey)); err != nil {
			helper.HandleError(c, err)
			return
		}
	} else if !h.service.AllowUnsignedServe() {
		helper.HandleErrCode(c, constant.ImageSignSecretMissing)
		return
	}
	full := filepath.Join(h.service.Dir(), filepath.FromSlash(rel))
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		helper.HandleErrCode(c, constant.CommonNotFound)
		return
	}
	c.Header("Cache-Control", "public, max-age=2592000, immutable")
	c.Header("X-Content-Type-Options", "nosniff")
	c.File(full)
}

func validImageRelPath(rel string) bool {
	if rel == "" || strings.Contains(rel, "\\") {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." || strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}
