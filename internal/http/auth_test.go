package httpserver

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestNewServerValidatesConfig(t *testing.T) {
	t.Parallel()

	clock := func() time.Time { return time.Date(2026, 3, 15, 8, 0, 0, 0, time.UTC) }
	for _, rawAppURL := range []string{testAppURL, "HTTP://EXAMPLE.COM", "HtTpS://lantern.example.com:8443"} {
		if _, err := NewServer(Config{
			AppURL:        rawAppURL,
			SessionSecret: []byte(testSessionSecret),
			Now:           clock,
		}); err != nil {
			t.Fatalf("expected valid config for %q: %v", rawAppURL, err)
		}
	}

	if _, err := NewServer(Config{AppURL: "://bad", SessionSecret: []byte(testSessionSecret), Now: clock}); err == nil {
		t.Fatal("expected error for invalid app url")
	}

	if _, err := NewServer(Config{AppURL: "/relative", SessionSecret: []byte(testSessionSecret), Now: clock}); err == nil {
		t.Fatal("expected error for app url without host")
	}

	invalidAppURLs := []string{
		"",
		"   ",
		"ftp://lantern.example.com",
		"ws://lantern.example.com",
		"javascript://lantern.example.com",
		"mailto:user@lantern.example.com",
		"https://:443",
		"https://lantern.example.com:",
		"https://user:topsecret@lantern.example.com",
	}

	for _, rawAppURL := range invalidAppURLs {
		_, err := NewServer(Config{
			AppURL:        rawAppURL,
			SessionSecret: []byte(testSessionSecret),
			Now:           clock,
		})
		if err == nil {
			t.Fatalf("NewServer(%q) succeeded, want error", rawAppURL)
		}

		if strings.Contains(err.Error(), "topsecret") {
			t.Fatalf("NewServer(%q) leaked credential in error: %v", rawAppURL, err)
		}
	}
}

func TestLoginSessionLifecycle(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	recorder := h.raw(http.MethodGet, "/api/auth/session", nil)
	requireStatus(t, recorder, http.StatusOK)

	var session sessionResponse
	decodeBody(t, recorder, &session)
	if session.Authenticated {
		t.Fatal("fresh client must not be authenticated")
	}

	recorder = h.raw(http.MethodPost, "/api/auth/login", map[string]any{"password": "wrong"})
	requireAPIError(t, recorder, http.StatusUnauthorized, "InvalidCredentials")

	recorder = h.raw(http.MethodPost, "/api/auth/login", map[string]any{"password": ""})
	requireAPIError(t, recorder, http.StatusUnauthorized, "InvalidCredentials")

	recorder = h.raw(http.MethodPost, "/api/auth/login", map[string]any{"password": testPassword})
	requireStatus(t, recorder, http.StatusNoContent)
	if recorder.Body.Len() != 0 {
		t.Fatalf("login 204 must have an empty body, got %q", recorder.Body.String())
	}

	cookie := findCookie(t, recorder, sessionCookieName)
	if cookie.Value == "" {
		t.Fatal("session cookie value is empty")
	}

	if !cookie.HttpOnly {
		t.Fatal("session cookie must be HttpOnly")
	}

	if !cookie.Secure {
		t.Fatal("session cookie must be Secure for an https APP_URL")
	}

	if cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("session cookie SameSite = %v", cookie.SameSite)
	}

	if cookie.Path != "/" {
		t.Fatalf("session cookie path = %q", cookie.Path)
	}

	if cookie.MaxAge != 30*24*3600 {
		t.Fatalf("session cookie maxAge = %d", cookie.MaxAge)
	}

	if !strings.Contains(cookie.Value, ".") {
		t.Fatalf("session cookie is not signed: %q", cookie.Value)
	}

	recorder = h.authed(http.MethodGet, "/api/auth/session", nil)
	requireStatus(t, recorder, http.StatusOK)
	decodeBody(t, recorder, &session)
	if !session.Authenticated {
		t.Fatal("expected an authenticated session")
	}

	// A tampered expiry must fail the HMAC check.
	tampered := *cookie
	tampered.Value = "9999999999." + strings.SplitN(cookie.Value, ".", 2)[1]
	req := h.newRequest(http.MethodGet, "/api/auth/session", nil)
	req.AddCookie(&tampered)
	recorder = h.do(req)
	requireStatus(t, recorder, http.StatusOK)
	decodeBody(t, recorder, &session)
	if session.Authenticated {
		t.Fatal("tampered session cookie must not authenticate")
	}

	// Signatures are verified with hmac.Equal, so a forged signature fails.
	forged := *cookie
	forged.Value = strings.SplitN(cookie.Value, ".", 2)[0] + "." + strings.Repeat("00", 32)
	req = h.newRequest(http.MethodGet, "/api/auth/session", nil)
	req.AddCookie(&forged)
	recorder = h.do(req)
	requireStatus(t, recorder, http.StatusOK)
	decodeBody(t, recorder, &session)
	if session.Authenticated {
		t.Fatal("forged session signature must not authenticate")
	}

	// The signed expiry must be enforced against the injected clock.
	h.clock.Advance(31 * 24 * time.Hour)
	req = h.newRequest(http.MethodGet, "/api/auth/session", nil)
	req.AddCookie(cookie)
	recorder = h.do(req)
	requireStatus(t, recorder, http.StatusOK)
	decodeBody(t, recorder, &session)
	if session.Authenticated {
		t.Fatal("expired session cookie must not authenticate")
	}
}

func TestLogoutClearsSessionCookie(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	cookie := h.sessionCookie()

	req := h.newRequest(http.MethodPost, "/api/auth/logout", nil)
	req.AddCookie(cookie)
	recorder := h.do(req)
	requireStatus(t, recorder, http.StatusNoContent)

	cleared := findCookie(t, recorder, sessionCookieName)
	if cleared.Value != "" || cleared.MaxAge >= 0 {
		t.Fatalf("logout cookie = %q maxAge %d", cleared.Value, cleared.MaxAge)
	}
}

func TestValidateAppPasswordMatchesLoginBodyBudget(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		unit string
	}{
		{name: "plain", unit: "a"},
		{name: "quote", unit: `"`},
		{name: "backslash", unit: `\`},
		{name: "tab", unit: "\t"},
		{name: "html", unit: "<"},
		{name: "control", unit: "\x01"},
		{name: "latin", unit: "é"},
		{name: "cjk", unit: "日"},
		{name: "emoji", unit: "😀"},
		{name: "line separator", unit: "\u2028"},
		{name: "paragraph separator", unit: "\u2029"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			password := passwordFillingLoginBudget(t, tt.unit)
			body := encodeLoginRequest(t, password)

			if len(body) != maxLoginBodyBytes {
				t.Fatalf("fixture login body = %d bytes, want exactly %d", len(body), maxLoginBodyBytes)
			}

			if err := ValidateAppPassword(password); err != nil {
				t.Fatalf("ValidateAppPassword() at the budget error = %v, want nil", err)
			}

			h := newHarnessWith(t, func(cfg *Config) { cfg.AppPassword = password })
			requireStatus(t, h.do(unauthenticatedLoginRequest(body)), http.StatusNoContent)

			over := password + "a"

			err := ValidateAppPassword(over)
			if err == nil {
				t.Fatal("ValidateAppPassword() one byte over the budget error = nil, want an error")
			}

			if strings.Contains(err.Error(), over) {
				t.Fatalf("ValidateAppPassword() error leaked the password: %v", err)
			}

			requireAPIError(t, h.do(unauthenticatedLoginRequest(encodeLoginRequest(t, over))), http.StatusBadRequest, "RequestFailed")
		})
	}
}

func TestValidateAppPasswordRejectsUnrepresentableValues(t *testing.T) {
	t.Parallel()

	for _, password := range []string{"", "\xff", "a\nb", "a\rb"} {
		if err := ValidateAppPassword(password); err == nil {
			t.Fatal("ValidateAppPassword() accepted an unauthenticatable password")
		}
	}
}
