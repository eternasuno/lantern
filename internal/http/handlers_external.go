package httpserver

import (
	"net/http"
	"strings"
	"unicode"

	"github.com/eternasuno/lantern/internal/domain"
)

const maxExternalBodyBytes = 4 << 10

func isExternalAPIPath(path string) bool {
	return path == "/external/api" || strings.HasPrefix(path, "/external/api/")
}

func bearerToken(header string) (string, bool) {
	scheme, token, _ := strings.Cut(header, " ")
	if !strings.EqualFold(scheme, "Bearer") || token == "" || strings.ContainsFunc(token, unicode.IsSpace) {
		return "", false
	}

	return token, true
}

func (s *server) authorizeExternal(w http.ResponseWriter, r *http.Request) bool {
	token, ok := bearerToken(r.Header.Get("Authorization"))
	if !ok {
		writeError(w, domain.NewError(domain.ErrUnauthorized, nil))

		return false
	}

	exists, err := s.cfg.APITokens.ExistsByHash(r.Context(), domain.HashAPITokenSecret(token))
	if err != nil {
		writeError(w, err)

		return false
	}

	if !exists {
		writeError(w, domain.NewError(domain.ErrUnauthorized, nil))

		return false
	}

	return true
}

// serveExternal dispatches authenticated external requests itself so that
// noncanonical paths never reach the shared mux's redirects or SPA fallback.
func (s *server) serveExternal(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost && r.URL.EscapedPath() == "/external/api/saved-pages" {
		s.handleExternalSavedPageCreate(w, r)

		return
	}

	s.handleAPINotFound(w, r)
}

func (s *server) handleExternalSavedPageCreate(w http.ResponseWriter, r *http.Request) {
	var req urlRequest
	if err := decodeJSONWithLimit(w, r, maxExternalBodyBytes, &req); err != nil {
		writeError(w, err)

		return
	}

	s.respondSavedPageCreate(w, r, req.URL)
}
