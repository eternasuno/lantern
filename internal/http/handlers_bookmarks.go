package httpserver

import (
	"net/http"

	"github.com/eternasuno/lantern/internal/domain"
)

func (s *server) handleBookmarkExport(w http.ResponseWriter, r *http.Request) {
	pages, err := s.cfg.SavedPages.ListBookmarks(r.Context())
	if err != nil {
		writeError(w, err)

		return
	}

	payload := domain.ExportBookmarks(pages)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="saved-pages.html"`)
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	w.WriteHeader(http.StatusOK)

	_, _ = w.Write(payload)
}
