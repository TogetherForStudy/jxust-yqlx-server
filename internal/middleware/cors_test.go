package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TogetherForStudy/jxust-yqlx-server/internal/config"
)

func TestAdminLoopbackOriginByRunningLevel(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8080/", nil)
	req.Header.Set("Origin", "http://localhost:5180")
	for _, tc := range []struct {
		level string
		allow bool
	}{
		{"debug", true},
		{"test", true},
		{"release", false},
		{" RELEASE ", false},
	} {
		cfg := &config.Config{Runtime: config.Runtime{RunningLevel: tc.level}}
		if got := allowedAdminOrigin(req, cfg); got != tc.allow {
			t.Errorf("running level %q: loopback origin allowed = %v, want %v", tc.level, got, tc.allow)
		}
	}
}
