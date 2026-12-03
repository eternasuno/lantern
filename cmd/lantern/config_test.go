package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func getenvFrom(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	tests := []struct {
		name                        string
		env                         map[string]string
		password, port, dir, secret string
		origin                      domain.Origin
		private                     bool
	}{
		{name: "defaults", env: map[string]string{"APP_PASSWORD": "secret"}, password: "secret", origin: domain.Origin{Scheme: "http", Host: "localhost", Port: "8080"}, port: "8080", dir: ".data"},
		{name: "overrides", env: map[string]string{"APP_PASSWORD": "hunter2", "APP_URL": "https://lantern.example.com", "PORT": "9000", "DATA_DIR": "/var/lib/lantern", "SESSION_SECRET": "fixed-secret-0123456789abcdef01234", "ALLOW_PRIVATE_NETWORK": "TRUE"}, password: "hunter2", origin: domain.Origin{Scheme: "https", Host: "lantern.example.com", Port: "443"}, port: "9000", dir: "/var/lib/lantern", secret: "fixed-secret-0123456789abcdef01234", private: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := loadConfig(getenvFrom(tt.env))
			if err != nil {
				t.Fatalf("load config: %v", err)
			}
			if cfg.AppPassword != tt.password || cfg.AppOrigin != tt.origin || cfg.Port != tt.port || cfg.DataDir != tt.dir || cfg.AllowPrivateNetwork != tt.private {
				t.Fatalf("unexpected config: password, URL, port, directory or private network setting")
			}
			if tt.secret != "" {
				if string(cfg.SessionSecret) != tt.secret {
					t.Fatal("configured session secret changed")
				}
			} else {
				if len(cfg.SessionSecret) != 32 || bytes.Equal(cfg.SessionSecret, make([]byte, 32)) {
					t.Fatal("generated session secret must be 32 nonzero bytes")
				}
				second, err := loadConfig(getenvFrom(tt.env))
				if err != nil {
					t.Fatalf("load second config: %v", err)
				}
				if bytes.Equal(cfg.SessionSecret, second.SessionSecret) {
					t.Fatal("generated session secrets must differ between startups")
				}
			}
		})
	}
}

func TestParseAppOriginNormalizesURL(t *testing.T) {
	t.Parallel()

	cases := []struct {
		url  string
		want domain.Origin
	}{
		{url: "https://lantern.example.com", want: domain.Origin{Scheme: "https", Host: "lantern.example.com", Port: "443"}},
		{url: "HTTP://EXAMPLE.COM", want: domain.Origin{Scheme: "http", Host: "example.com", Port: "80"}},
		{url: "HtTpS://lantern.example.com:8443", want: domain.Origin{Scheme: "https", Host: "lantern.example.com", Port: "8443"}},
	}

	for _, tc := range cases {
		origin, err := parseAppOrigin(tc.url)
		if err != nil || origin != tc.want {
			t.Errorf("parseAppOrigin(%q) = (%+v, %v), want %+v", tc.url, origin, err, tc.want)
		}
	}
}

func TestParseAppOriginRejectsInvalidURLs(t *testing.T) {
	t.Parallel()

	invalidAppURLs := []string{
		"://bad",
		"/relative",
		"",
		"   ",
		"ftp://lantern.example.com",
		"ws://lantern.example.com",
		"javascript://lantern.example.com",
		"mailto:user@lantern.example.com",
		"https://:443",
		"https://lantern.example.com:",
		"https://user:topsecret@lantern.example.com",
		"https://user:topsecret@lantern.example.com:invalid",
	}

	for _, rawAppURL := range invalidAppURLs {
		_, err := parseAppOrigin(rawAppURL)
		if err == nil {
			t.Errorf("parseAppOrigin(%q) succeeded, want error", rawAppURL)

			continue
		}

		if strings.Contains(err.Error(), "topsecret") {
			t.Error("parseAppOrigin leaked a URL credential in the error")
		}
	}
}

func TestLoadConfigAllowPrivateNetworkValues(t *testing.T) {
	cases := map[string]bool{
		"true":  true,
		"True":  true,
		"1":     true,
		"false": false,
		"0":     false,
		"yes":   false,
		"":      false,
	}

	for value, want := range cases {
		t.Run(value, func(t *testing.T) {
			cfg, err := loadConfig(getenvFrom(map[string]string{
				"APP_PASSWORD":          "secret",
				"ALLOW_PRIVATE_NETWORK": value,
			}))
			if err != nil {
				t.Fatalf("load config: %v", err)
			}

			if cfg.AllowPrivateNetwork != want {
				t.Fatalf("allow private network = %v, want %v", cfg.AllowPrivateNetwork, want)
			}
		})
	}
}

func TestLoadConfigValidationErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  map[string]string
		leak string
	}{
		{name: "missing password", env: map[string]string{}},
		{name: "invalid password", env: map[string]string{"APP_PASSWORD": strings.Repeat("a", 5000)}, leak: strings.Repeat("a", 5000)},
		{name: "invalid app url", env: map[string]string{"APP_PASSWORD": "secret", "APP_URL": "https://user:topsecret@lantern.example.com"}, leak: "topsecret"},
		{name: "short session secret", env: map[string]string{"APP_PASSWORD": "secret", "SESSION_SECRET": "too-short-secret-value"}, leak: "too-short-secret-value"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := loadConfig(getenvFrom(tt.env))
			if err == nil {
				t.Fatalf("loadConfig(%s) succeeded, want error", tt.name)
			}

			if tt.leak != "" && strings.Contains(err.Error(), tt.leak) {
				t.Fatalf("error leaked secret/credential value: %v", err)
			}
		})
	}
}
