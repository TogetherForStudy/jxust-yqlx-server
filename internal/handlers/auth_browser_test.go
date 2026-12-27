package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/dto/response"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/middleware"
	"github.com/TogetherForStudy/jxust-yqlx-server/internal/services"
	"github.com/TogetherForStudy/jxust-yqlx-server/pkg/constant"
	"github.com/gin-gonic/gin"
)

func TestBrowserSession(t *testing.T) {
	origin := "https://admin.example.test"
	cfg := &config.Config{Runtime: config.Runtime{GinMode: gin.ReleaseMode}, AdminOrigins: []string{origin}}
	expires := time.Now().Add(time.Hour).Unix()
	r := gin.New()
	r.Use(middleware.CORS(cfg))
	browser := r.Group(constant.AdminBrowserAuthPath, middleware.NoStore(), middleware.AdminBrowserAuth(cfg))
	browser.POST("/login", func(c *gin.Context) {
		browserLoginResponse(c, &response.WechatLoginResponse{
			Token: "test-access", RefreshToken: "test-refresh", RefreshTokenExpiresAt: expires,
		})
	})
	browser.POST("/refresh", NewAuthHandler(services.NewAuthService(nil, cfg, nil, nil)).BrowserRefresh)
	browser.POST("/logout", func(c *gin.Context) { setBrowserRefreshCookie(c, "", 0) })

	request := func(method, path, source, header string, cookie *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "https://api.example.test"+path, nil)
		req.Header.Set("Origin", source)
		req.Header.Set("X-Requested-With", header)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	login := constant.AdminBrowserAuthPath + "/login"
	for _, untrusted := range []string{"", "null", origin + ".other.test", "http://localhost:5180"} {
		for _, method := range []string{http.MethodPost, http.MethodOptions} {
			w := request(method, login, untrusted, "XMLHttpRequest", nil)
			if w.Header().Get("Access-Control-Allow-Credentials") != "" || w.Header().Get("Set-Cookie") != "" ||
				(method == http.MethodPost && w.Code != http.StatusForbidden) {
				t.Fatalf("accepted untrusted origin %q for %s", untrusted, method)
			}
		}
	}
	if request(http.MethodPost, login, origin, "", nil).Code != http.StatusForbidden {
		t.Fatal("accepted a simple request without the custom header")
	}
	if w := request(http.MethodOptions, "/api/v0/user/profile", origin, "", nil); w.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Fatal("granted credentialed CORS to business endpoints")
	}
	w := request(http.MethodPost, login, origin, "XMLHttpRequest", nil)
	if w.Code != http.StatusOK || w.Header().Get("Access-Control-Allow-Origin") != origin || w.Header().Get("Access-Control-Allow-Credentials") != "true" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("unexpected browser response headers")
	}
	body := w.Body.String()
	if strings.Contains(body, "test-refresh") || strings.Contains(body, "refresh_token") || !strings.Contains(body, "test-access") {
		t.Fatal("unexpected credentials in browser response")
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("expected one refresh cookie")
	}
	cookie := cookies[0]
	if cookie.Name != constant.AdminRefreshCookie || cookie.Value != "test-refresh" || cookie.Domain != "" || cookie.Path != constant.AdminBrowserAuthPath ||
		!cookie.HttpOnly || !cookie.Secure || !cookie.Partitioned || cookie.SameSite != http.SameSiteNoneMode || cookie.Expires.Unix() != expires {
		t.Fatal("unexpected cookie attributes")
	}
	refresh := constant.AdminBrowserAuthPath + "/refresh"
	if request(http.MethodPost, refresh, origin, "XMLHttpRequest", nil).Code != http.StatusUnauthorized {
		t.Fatal("accepted missing cookie")
	}
	w = request(http.MethodPost, refresh, origin, "XMLHttpRequest", cookie)
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Set-Cookie") != "" {
		t.Fatal("cache outage must preserve the cookie")
	}
	w = request(http.MethodPost, constant.AdminBrowserAuthPath+"/logout", origin, "XMLHttpRequest", cookie)
	deleted := w.Result().Cookies()
	if len(deleted) != 1 || deleted[0].MaxAge >= 0 || deleted[0].Name != cookie.Name || deleted[0].Path != cookie.Path || !deleted[0].Partitioned {
		t.Fatal("logout failed to clear the same cookie")
	}
}
