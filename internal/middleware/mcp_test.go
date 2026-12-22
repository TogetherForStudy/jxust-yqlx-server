package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"

	"github.com/gin-gonic/gin"
)

func TestNormalizeRequestHost(t *testing.T) {
	cases := map[string]string{
		"":                  "",
		"MCP.ntrun.com":     "mcp.ntrun.com",
		"mcp.ntrun.com:443": "mcp.ntrun.com",
		"mcp.ntrun.com.":    "mcp.ntrun.com",
		"127.0.0.1:8085":    "127.0.0.1",
		"[::1]:8085":        "::1",
	}
	for in, want := range cases {
		if got := NormalizeRequestHost(in); got != want {
			t.Fatalf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestIsMCPProtocolPath(t *testing.T) {
	if !IsMCPProtocolPath("/api/mcp") || !IsMCPProtocolPath("/api/mcp/") {
		t.Fatal("expected mcp paths")
	}
	if IsMCPProtocolPath("/api/v0/mcp/tokens") || IsMCPProtocolPath("/health") {
		t.Fatal("did not expect non-protocol paths")
	}
}

func TestMCPHostGuard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{MCPHost: "mcp.ntrun.com"}
	r := gin.New()
	r.Use(MCPHostGuard(cfg))
	r.Any("/api/mcp", func(c *gin.Context) { c.String(http.StatusOK, "mcp") })
	r.GET("/health", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	r.GET("/api/v0/user/profile", func(c *gin.Context) { c.String(http.StatusOK, "api") })

	assertStatus := func(host, path string, want int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = host
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d body=%s", host, path, w.Code, want, w.Body.String())
		}
	}

	assertStatus("mcp.ntrun.com", "/api/mcp", http.StatusOK)
	assertStatus("mcp.ntrun.com", "/health", http.StatusOK)
	assertStatus("mcp.ntrun.com", "/api/v0/user/profile", http.StatusNotFound)
	assertStatus("wx.ntrun.com", "/api/mcp", http.StatusNotFound)
	assertStatus("wx.ntrun.com", "/api/v0/user/profile", http.StatusOK)
}

func TestMCPHostGuardDisabled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(MCPHostGuard(&config.Config{}))
	r.Any("/api/mcp", func(c *gin.Context) { c.String(http.StatusOK, "mcp") })

	req := httptest.NewRequest(http.MethodGet, "/api/mcp", nil)
	req.Host = "localhost:8085"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("dev mode should keep mcp on api host, got %d", w.Code)
	}
}
