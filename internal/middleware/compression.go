package middleware

import (
	"bytes"
	"mime"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/klauspost/compress/gzhttp"
)

// ResponseCompression 使用 gzhttp 协商编码，只有完整 gzip 包比原文小时才发送。
func ResponseCompression() gin.HandlerFunc {
	wrap, err := gzhttp.NewWrapper(
		gzhttp.EnableZstd(false),
		gzhttp.CompressionLevel(1),
		gzhttp.ContentTypeFilter(gzhttp.CompressAllContentTypeFilter),
	)
	if err != nil {
		panic(err)
	}
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if !strings.HasPrefix(path, "/api/") && path != "/health" {
			c.Next()
			return
		}
		original := c.Writer
		defer func() { c.Writer = original }()
		plain := &compressionWriter{ResponseWriter: original}
		encoded := &encodedResponse{ResponseWriter: original}
		wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if _, ok := w.(*gzhttp.GzipResponseWriter); !ok {
				c.Next()
				return
			}
			c.Writer = plain
			c.Next()
			if plain.body.Len() > 0 {
				// 压缩会修改 Content-Length、Accept-Ranges 等头，选定编码后再提交。
				encoded.header = original.Header().Clone()
				_, _ = w.Write(plain.body.Bytes())
			}
		})).ServeHTTP(encoded, c.Request)
		if plain.body.Len() == 0 {
			return
		}
		body := plain.body.Bytes()
		if encoded.header.Get("Content-Encoding") == "gzip" && encoded.body.Len() < len(body) {
			original.Header().Set("Content-Encoding", "gzip")
			original.Header().Del("Content-Length")
			original.Header().Del("Accept-Ranges")
			body = encoded.body.Bytes()
		}
		_, _ = original.Write(body)
	}
}

type encodedResponse struct {
	http.ResponseWriter
	header http.Header
	body   bytes.Buffer
}

func (w *encodedResponse) Header() http.Header {
	if w.header != nil {
		return w.header
	}
	return w.ResponseWriter.Header()
}

func (w *encodedResponse) Write(data []byte) (int, error) {
	return w.body.Write(data)
}

type compressionWriter struct {
	gin.ResponseWriter
	body bytes.Buffer
}

func (w *compressionWriter) Write(data []byte) (int, error) {
	if w.body.Len() == 0 {
		// Gin 一次写入 JSON。小响应、附件和流式输出直接透传。
		h := w.Header()
		if w.Written() || len(data) < gzhttp.DefaultMinSize || h.Get("Content-Disposition") != "" ||
			h.Get("Content-Range") != "" || h.Get("Content-Encoding") != "" {
			return w.ResponseWriter.Write(data)
		}
		contentType := h.Get("Content-Type")
		if contentType == "" {
			contentType = http.DetectContentType(data)
			h.Set("Content-Type", contentType)
		}
		mediaType, _, _ := mime.ParseMediaType(contentType)
		if mediaType != "application/json" && mediaType != "application/problem+json" && mediaType != "text/plain" {
			return w.ResponseWriter.Write(data)
		}
	}
	return w.body.Write(data)
}

func (w *compressionWriter) WriteString(data string) (int, error) {
	return w.Write([]byte(data))
}

func (w *compressionWriter) WriteHeaderNow() {
	_, _ = w.body.WriteTo(w.ResponseWriter)
	w.ResponseWriter.WriteHeaderNow()
}

func (w *compressionWriter) Flush() {
	w.WriteHeaderNow()
	w.ResponseWriter.Flush()
}
