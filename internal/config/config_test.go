package config

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestRuntimeMode(t *testing.T) {
	for _, tc := range []struct {
		level, legacy, want string
	}{
		{"", "", "debug"},
		{"debug", "", "debug"},
		{"test", "debug", "test"},
		{" RELEASE ", "debug", "release"},
		{"info", "", "debug"},
		{"warning", "test", "test"},
		{"error", "release", "release"},
		{"debug", " Release ", "release"},
	} {
		r := Runtime{RunningLevel: tc.level, GinMode: tc.legacy}
		if got := r.Mode(); got != tc.want || r.IsRelease() != (tc.want == "release") {
			t.Errorf("running_level=%q gin_mode=%q: mode=%q, want %q", tc.level, tc.legacy, got, tc.want)
		}
	}
}

func TestRuntimeSources(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("ENV_RUNNING_LEVEL", " RELEASE ")
	t.Setenv("GIN_MODE", "debug")
	check := func(want string) {
		t.Helper()
		var runtime Runtime
		var cfg Config
		if err := load(&runtime); err != nil {
			t.Fatal(err)
		}
		if err := load(&cfg); err != nil {
			t.Fatal(err)
		}
		if runtime != cfg.Runtime || runtime.Level() != want || cfg.Mode() != want {
			t.Fatalf("standalone=%+v embedded=%+v, want %q", runtime, cfg.Runtime, want)
		}
	}
	check("release")
	if err := os.WriteFile(configFileName, []byte("running_level: test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	check("test")
}

func TestNormalizeTrustedProxies(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  []string
	}{
		{"127.0.0.1,", []string{"127.0.0.1"}},
		{" 127.0.0.1, ,::1, 192.0.2.0/24 ", []string{"127.0.0.1", "::1", "192.0.2.0/24"}},
		{" , ,", nil},
		{"127.0.0.1, invalid, ", []string{"127.0.0.1", "invalid"}},
	} {
		got := normalizeTrustedProxies(strings.Split(tc.input, ","))
		if !slices.Equal(got, tc.want) {
			t.Errorf("normalizeTrustedProxies(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestNormalizeAdminOrigins(t *testing.T) {
	got := normalizeAdminOrigins([]string{
		" https://admin.example.test/ ", "https://second.example.test:8443/",
		"", "https://", "http://admin.example.test", "https://*.example.test",
		"https://user@example.test", "https://example.test/path", "https://example.test?key",
		"https://example.test#fragment", "https://example.test:65536", "https://:443",
	})
	want := []string{"https://admin.example.test", "https://second.example.test:8443"}
	if !slices.Equal(got, want) {
		t.Fatalf("admin origins = %v, want %v", got, want)
	}
}
