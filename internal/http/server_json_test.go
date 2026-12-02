package httpserver

import (
	"net/http"
	"strings"
	"testing"
)

func TestHTTPJSONRejectsTrailingTokens(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	cases := []struct {
		name, target, body string
		want               int
	}{
		{"feed trailing JSON", "/api/feeds/preview", `{"url":"https://feeds.example.com/rss"}{"url":"https://evil.example.com/rss"}`, http.StatusBadRequest},
		{"read trailing token", "/api/saved-pages/read", `{"ids":[]} trailing`, http.StatusBadRequest},
		{"feed trailing whitespace", "/api/feeds/preview", `{"url":"https://feeds.example.com/rss"}` + "\n", http.StatusOK},
		{"login trailing JSON", "/api/auth/login", `{"password":"` + testPassword + `"}{"password":"extra"}`, http.StatusBadRequest},
		{"login oversized", "/api/auth/login", `{"password":"` + strings.Repeat("a", maxLoginBodyBytes) + `"}`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := h.do(h.rawRequest(http.MethodPost, tc.target, tc.body))
			if tc.want == http.StatusBadRequest {
				requireAPIError(t, recorder, tc.want, "RequestFailed")
			} else {
				requireStatus(t, recorder, tc.want)
			}
		})
	}
}
