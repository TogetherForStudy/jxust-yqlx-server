package middleware

import (
	"bytes"
	"compress/gzip"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestResponseCompression(t *testing.T) {
	payload := strings.Repeat("x", 4096)
	router := gin.New()
	router.Use(ResponseCompression())
	router.GET("/api/v0/questions/:id", func(c *gin.Context) {
		if c.Param("id") == "missing" {
			c.JSON(http.StatusNotFound, gin.H{"error": "missing"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"svg": payload})
	})
	router.POST("/api/v0/admin/records", func(c *gin.Context) {
		c.JSON(http.StatusCreated, gin.H{"id": 1})
	})
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	for _, tc := range []struct {
		method, path, accept string
		status               int
		compressed           bool
		body                 string
	}{
		{"GET", "/api/v0/questions/1", "", 200, false, `{"svg":"` + payload + `"}`},
		{"GET", "/api/v0/questions/1", "br, gzip;q=0", 200, false, `{"svg":"` + payload + `"}`},
		{"GET", "/api/v0/questions/1", "br, gzip", 200, true, `{"svg":"` + payload + `"}`},
		{"GET", "/api/v0/questions/missing", "gzip", 404, false, `{"error":"missing"}`},
		{"POST", "/api/v0/admin/records", "gzip", 201, false, `{"id":1}`},
		{"GET", "/health", "gzip", 200, false, `{"status":"ok"}`},
	} {
		t.Run(tc.path+"/"+tc.accept, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, nil)
			r.Header.Set("Accept-Encoding", tc.accept)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			h := w.Result().Header
			if w.Code != tc.status || !slices.Contains(h.Values("Vary"), "Accept-Encoding") || (h.Get("Content-Encoding") == "gzip") != tc.compressed {
				t.Fatalf("unexpected status or headers: %d %v", w.Code, h)
			}
			var body io.Reader = w.Body
			if tc.compressed {
				if w.Body.Len() >= len(tc.body) {
					t.Fatal("gzip did not reduce the response size")
				}
				reader, err := gzip.NewReader(body)
				if err != nil {
					t.Fatal(err)
				}
				defer reader.Close()
				body = reader
			}
			if got, err := io.ReadAll(body); err != nil || string(got) != tc.body {
				t.Fatalf("unexpected response %q, err=%v", got, err)
			}
		})
	}
}

func TestCompressionFallsBackWhenGzipExpands(t *testing.T) {
	data := make([]byte, 4096)
	_, _ = rand.NewChaCha8([32]byte{}).Read(data)
	router := gin.New()
	router.Use(ResponseCompression())
	router.GET("/api/text", func(c *gin.Context) {
		c.Header("Content-Length", "4096")
		c.Header("Accept-Ranges", "bytes")
		c.Data(http.StatusOK, "text/plain", data)
	})
	r := httptest.NewRequest(http.MethodGet, "/api/text", nil)
	r.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	h := w.Result().Header
	if !bytes.Equal(w.Body.Bytes(), data) || h.Get("Content-Encoding") != "" || h.Get("Content-Length") != "4096" || h.Get("Accept-Ranges") != "bytes" {
		t.Fatalf("expected original body and headers, got %d bytes, %v", w.Body.Len(), h)
	}
}

func TestCompressionPreservesStreaming(t *testing.T) {
	w := httptest.NewRecorder()
	router := gin.New()
	router.Use(ResponseCompression())
	router.POST("/api/v0/chat/conversation", func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		c.Writer.Flush()
		if !w.Flushed {
			t.Fatal("first SSE flush delayed")
		}
		c.Writer.WriteString("data: ok\n\n")
		c.Writer.Flush()
	})
	r := httptest.NewRequest(http.MethodPost, "/api/v0/chat/conversation", nil)
	r.Header.Set("Accept-Encoding", "gzip")
	router.ServeHTTP(w, r)
	if w.Body.String() != "data: ok\n\n" || w.Header().Get("Content-Encoding") != "" {
		t.Fatal("SSE stream changed")
	}
}

func TestCompressionPreservesFilesAndRanges(t *testing.T) {
	payload := strings.Repeat("data", 1024)
	for _, header := range []http.Header{
		{"Content-Disposition": {"attachment; filename=report.json"}},
		{"Content-Range": {"bytes 0-4095/8192"}},
		{"Content-Encoding": {"br"}},
	} {
		router := gin.New()
		router.Use(ResponseCompression())
		router.GET("/api/v0/file", func(c *gin.Context) {
			for key := range header {
				c.Header(key, header.Get(key))
			}
			c.Data(http.StatusOK, "application/json", []byte(payload))
		})
		r := httptest.NewRequest(http.MethodGet, "/api/v0/file", nil)
		r.Header.Set("Accept-Encoding", "gzip")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Body.String() != payload || w.Header().Get("Content-Encoding") != header.Get("Content-Encoding") {
			t.Fatalf("unexpected compression for %v", header)
		}
	}
}
