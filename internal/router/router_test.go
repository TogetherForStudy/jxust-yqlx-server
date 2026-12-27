package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestTrustedProxyClientIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name    string
		proxies []string
		want    string
	}{
		{"direct", nil, "192.0.2.1"},
		{"other proxy", []string{"192.0.2.2"}, "192.0.2.1"},
		{"trusted network", []string{"192.0.2.0/24"}, "198.51.100.2"},
		{"trusted chain", []string{"192.0.2.1", "198.51.100.2"}, "203.0.113.3"},
		{"invalid list", []string{"192.0.2.1", "invalid"}, "192.0.2.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			configureTrustedProxies(r, tc.proxies)
			r.GET("/", func(c *gin.Context) {
				if got := c.ClientIP(); got != tc.want {
					t.Errorf("ClientIP = %q, want %q", got, tc.want)
				}
			})
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = "192.0.2.1:1234"
			req.Header.Set("X-Forwarded-For", "203.0.113.3, 198.51.100.2")
			r.ServeHTTP(httptest.NewRecorder(), req)
		})
	}
}
