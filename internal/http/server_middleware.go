package httpserver

import (
	"net/http"
	"strings"

	"github.com/eternasuno/lantern/internal/domain"
)

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")

	if isExternalAPIPath(r.URL.Path) {
		w.Header().Set("Cache-Control", apiCacheControl)

		if s.authorizeExternal(w, r) {
			s.serveExternal(w, r)
		}

		return
	}

	if isAPIPath(r.URL.Path) {
		w.Header().Set("Cache-Control", apiCacheControl)

		if isStateChanging(r.Method) && !s.originAllowed(r) {
			writeError(w, domain.NewError(domain.ErrForbidden, nil))

			return
		}

		if !isPublicAPIRoute(r.Method, r.URL.Path) && !s.hasValidSession(r) {
			writeError(w, domain.NewError(domain.ErrUnauthorized, nil))

			return
		}
	}

	s.mux.ServeHTTP(w, r)
}

func isAPIPath(requestPath string) bool {
	return requestPath == "/api" || strings.HasPrefix(requestPath, "/api/")
}

func isStateChanging(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func isPublicAPIRoute(method string, requestPath string) bool {
	if method == http.MethodGet && requestPath == "/api/auth/session" {
		return true
	}

	return method == http.MethodPost && (requestPath == "/api/auth/login" || requestPath == "/api/auth/logout")
}
