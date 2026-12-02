package httpserver

import (
	"context"
	"net/http"

	"github.com/eternasuno/lantern/internal/domain"
)

type feedUnreadCountJSON struct {
	FeedID string `json:"feedId"`
	Count  int    `json:"count"`
}

type unreadCountsResponse struct {
	Items    []feedUnreadCountJSON `json:"items"`
	Boundary string                `json:"boundary"`
}

func (s *server) handleFeedUnreadCounts(w http.ResponseWriter, r *http.Request) {
	boundary := domain.NewID()
	counts, err := s.cfg.FeedItems.UnreadCounts(r.Context(), boundary)
	if err != nil {
		writeError(w, err)

		return
	}

	converted := mapSlice(counts, func(count domain.FeedUnreadCount) feedUnreadCountJSON {
		return feedUnreadCountJSON{FeedID: count.FeedID, Count: count.Count}
	})

	writeJSON(w, http.StatusOK, unreadCountsResponse{Items: converted, Boundary: boundary})
}

func handleMarkScopeRead(repo domain.FeedItemRepository, markRead func(domain.FeedItemRepository, context.Context, string, string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		before, err := decodeReadAllBefore(w, r)
		if err != nil {
			writeError(w, err)

			return
		}

		if err := markRead(repo, r.Context(), r.PathValue("id"), before); err != nil {
			writeError(w, err)

			return
		}

		writeNoContent(w)
	}
}
