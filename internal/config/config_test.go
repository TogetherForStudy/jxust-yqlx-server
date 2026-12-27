package config

import (
	"slices"
	"strings"
	"testing"
)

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
