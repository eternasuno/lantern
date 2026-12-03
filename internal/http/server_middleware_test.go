package httpserver

import (
	"net/http"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestCSRFOriginAndReferer(t *testing.T) {
	t.Parallel()

	httpOrigin := domain.Origin{Scheme: "http", Host: "lantern.example.com", Port: "80"}
	cases := []struct {
		name, method, target, origin, referer, errorCode string
		appOrigin                                        domain.Origin
		origins, referers                                []string
		body                                             any
		authenticated                                    bool
		want                                             int
	}{
		{name: "matching origin", origin: testAppURL, want: http.StatusNoContent},
		{name: "default https port", origin: testAppURL + ":443", want: http.StatusNoContent},
		{name: "referer fallback", referer: testAppURL + "/login?next=%2Flater", want: http.StatusNoContent},
		{name: "missing headers", want: http.StatusForbidden},
		{name: "null origin", origin: "null", want: http.StatusForbidden},
		{name: "scheme mismatch", origin: "http://lantern.example.com", want: http.StatusForbidden},
		{name: "host mismatch", origin: "https://evil.example.com", want: http.StatusForbidden},
		{name: "port mismatch", origin: "https://lantern.example.com:8443", want: http.StatusForbidden},
		{name: "malformed origin", origin: "https://[::1", want: http.StatusForbidden},
		{name: "origin wins over referer", origin: "https://evil.example.com", referer: testAppURL + "/", want: http.StatusForbidden},
		{name: "origin with path", origin: testAppURL + "/app", want: http.StatusForbidden},
		{name: "origin with query", origin: testAppURL + "?next=%2F", want: http.StatusForbidden},
		{name: "origin with fragment", origin: testAppURL + "#frag", want: http.StatusForbidden},
		{name: "origin with credentials", origin: "https://alice:secret@lantern.example.com", want: http.StatusForbidden},
		{name: "duplicate origin headers", origins: []string{testAppURL, testAppURL}, want: http.StatusForbidden},
		{name: "empty origin does not fall back to referer", origins: []string{""}, referer: testAppURL + "/login", want: http.StatusForbidden},
		{name: "referer with credentials", referer: "https://alice:secret@lantern.example.com/login", want: http.StatusForbidden},
		{name: "data origin", origin: "data:text/html,hi"},
		{name: "about blank origin", origin: "about:blank"},
		{name: "blob origin", origin: "blob:https://lantern.example.com/123"},
		{name: "origin trailing query", origin: testAppURL + "?"},
		{name: "origin trailing fragment", origin: testAppURL + "#"},
		{name: "origin trailing colon", origin: testAppURL + ":"},
		{name: "about blank referer", referer: "about:blank"},
		{name: "data referer", referer: "data:text/html,hi"},
		{name: "null referer", referer: "null"},
		{name: "referer trailing colon", referer: testAppURL + ":/login"},
		{name: "duplicate referer", referers: []string{testAppURL + "/login", testAppURL + "/later"}},
		{name: "http explicit port", appOrigin: httpOrigin, origin: "http://lantern.example.com:80", want: http.StatusNoContent},
		{name: "http implicit port", appOrigin: httpOrigin, origin: "http://lantern.example.com", want: http.StatusNoContent},
		{name: "https against http", appOrigin: httpOrigin, origin: "https://lantern.example.com:443", want: http.StatusForbidden},
		{name: "saved pages before auth", method: http.MethodPost, target: "/api/saved-pages", body: map[string]any{"url": "https://example.com/post"}, want: http.StatusForbidden},
		{name: "saved pages evil origin", method: http.MethodPost, target: "/api/saved-pages", body: map[string]any{"url": "https://example.com/post"}, authenticated: true, origin: "https://evil.example.com", want: http.StatusForbidden},
		{name: "logout missing origin", method: http.MethodPost, target: "/api/auth/logout", want: http.StatusForbidden},
		{name: "browserless missing origin", method: http.MethodPut, target: "/api/settings/services/browserless", body: map[string]any{"url": "https://browserless.example.com"}, authenticated: true, want: http.StatusForbidden},
		{name: "browserless evil origin", method: http.MethodPut, target: "/api/settings/services/browserless", body: map[string]any{"url": "https://browserless.example.com"}, authenticated: true, origin: "https://evil.example.com", want: http.StatusForbidden},
		{name: "browserless delete missing origin", method: http.MethodDelete, target: "/api/settings/services/browserless", authenticated: true, want: http.StatusForbidden},
		{name: "browserless token delete evil origin", method: http.MethodDelete, target: "/api/settings/services/browserless/token", authenticated: true, origin: "https://evil.example.com", want: http.StatusForbidden},
		{name: "get skips csrf", method: http.MethodGet, target: "/api/saved-pages", want: http.StatusUnauthorized, errorCode: "Unauthorized"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarnessWith(t, func(cfg *Config) {
				if tc.appOrigin.Scheme != "" {
					cfg.AppOrigin = tc.appOrigin
				}
			})
			method, target, body := tc.method, tc.target, tc.body
			if method == "" {
				method, target, body = http.MethodPost, "/api/auth/login", map[string]any{"password": testPassword}
			}
			req := h.newRequest(method, target, body)
			req.Header.Del("Origin")
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.referer != "" {
				req.Header.Set("Referer", tc.referer)
			}
			for _, value := range tc.origins {
				req.Header.Add("Origin", value)
			}
			for _, value := range tc.referers {
				req.Header.Add("Referer", value)
			}
			if tc.authenticated {
				req.AddCookie(h.sessionCookie())
			}
			want := tc.want
			if want == 0 {
				want = http.StatusForbidden
			}
			recorder := h.do(req)
			switch {
			case want == http.StatusForbidden:
				requireAPIError(t, recorder, want, "Forbidden")
			case tc.errorCode != "":
				requireAPIError(t, recorder, want, tc.errorCode)
			default:
				requireStatus(t, recorder, want)
			}
		})
	}
}

func TestMissingSessionRejectsAPIRoutes(t *testing.T) {
	t.Parallel()

	requests := []struct {
		method string
		target string
	}{
		{method: http.MethodGet, target: "/api/saved-pages"},
		{method: http.MethodGet, target: "/api/feeds"},
		{method: http.MethodGet, target: "/api/folders"},
		{method: http.MethodGet, target: "/api/feed-items"},
		{method: http.MethodGet, target: "/api/settings"},
		{method: http.MethodPut, target: "/api/settings/retention"},
		{method: http.MethodPut, target: "/api/settings/services/browserless"},
		{method: http.MethodDelete, target: "/api/settings/services/browserless"},
		{method: http.MethodDelete, target: "/api/settings/services/browserless/token"},
		{method: http.MethodPut, target: "/api/settings/services/smtp"},
		{method: http.MethodDelete, target: "/api/settings/services/smtp"},
		{method: http.MethodDelete, target: "/api/settings/services/smtp/password"},
		{method: http.MethodPut, target: "/api/settings/kindle"},
		{method: http.MethodGet, target: "/api/opml"},
		{method: http.MethodPost, target: "/api/kindle/send"},
		{method: http.MethodPost, target: "/api/saved-pages/read-all"},
		{method: http.MethodDelete, target: "/api/saved-pages/abc"},
	}

	for _, request := range requests {
		t.Run(request.method+" "+request.target, func(t *testing.T) {
			h := newHarness(t)
			requireAPIError(t, h.raw(request.method, request.target, nil), http.StatusUnauthorized, "Unauthorized")
		})
	}
}
