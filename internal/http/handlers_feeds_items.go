package httpserver

import (
	"context"
	"net/http"

	"github.com/eternasuno/lantern/internal/domain"
)

type feedItemJSON struct {
	ID               string  `json:"id"`
	FeedID           string  `json:"feedId"`
	URL              string  `json:"url"`
	Title            string  `json:"title"`
	Description      *string `json:"description,omitempty"`
	Content          *string `json:"content,omitempty"`
	ExtractedContent *string `json:"extractedContent,omitempty"`
	PublishedAt      *string `json:"publishedAt,omitempty"`
	Read             bool    `json:"read"`
}

func toFeedItemJSON(item domain.FeedItem) feedItemJSON {
	return feedItemJSON{
		ID:               item.ID,
		FeedID:           item.FeedID,
		URL:              item.URL.RedactedString(),
		Title:            item.Title,
		Description:      item.Description,
		Content:          item.Content,
		ExtractedContent: item.ExtractedContent,
		PublishedAt:      formatTimestampPtr(item.PublishedAt),
		Read:             item.Read,
	}
}

type feedItemGroupJSON struct {
	FeedID string   `json:"feedId"`
	IDs    []string `json:"ids"`
}

type feedItemSnapshotResponse struct {
	Boundary string              `json:"boundary"`
	Groups   []feedItemGroupJSON `json:"groups"`
}

func toFeedItemSnapshot(groups []domain.FeedItemGroup, boundary string) feedItemSnapshotResponse {
	return feedItemSnapshotResponse{
		Boundary: boundary,
		Groups: mapSlice(groups, func(group domain.FeedItemGroup) feedItemGroupJSON {
			ids := group.IDs
			if ids == nil {
				ids = []string{}
			}

			return feedItemGroupJSON{FeedID: group.FeedID, IDs: ids}
		}),
	}
}

func (s *server) handleFeedItemSnapshot(w http.ResponseWriter, r *http.Request) {
	params, order, err := parseFeedItemSnapshotQuery(r)
	if err != nil {
		writeError(w, err)

		return
	}

	feedID := r.PathValue("id")
	if order == "" {
		order, err = s.storedFeedOrder(r.Context(), feedID)
		if err != nil {
			writeError(w, err)

			return
		}
	}

	groups, err := s.cfg.FeedItems.SnapshotByFeed(r.Context(), feedID, order, params)
	if err != nil {
		writeError(w, err)

		return
	}

	writeJSON(w, http.StatusOK, toFeedItemSnapshot(groups, params.Boundary))
}

func parseFeedItemSnapshotQuery(r *http.Request) (domain.SnapshotParams, domain.SortOrder, error) {
	query, err := parseStrictQuery(r, "unread", "keep", "order")
	if err != nil {
		return domain.SnapshotParams{}, "", err
	}

	unread, keep, err := parseSnapshotFilter(query)
	if err != nil {
		return domain.SnapshotParams{}, "", err
	}

	order := domain.SortOrder(query.Get("order"))
	if query.Has("order") {
		if err := domain.ValidateSortOrder(order); err != nil {
			return domain.SnapshotParams{}, "", err
		}
	}

	// Mint the boundary before the caller looks up the feed's stored order.
	return domain.NewSnapshotParams(unread, keep), order, nil
}

// storedFeedOrder returns the feed's stored sort order, or newest when the feed is unknown.
func (s *server) storedFeedOrder(ctx context.Context, feedID string) (domain.SortOrder, error) {
	feed, err := s.cfg.Feeds.GetByID(ctx, feedID)
	if err != nil {
		return "", err
	}

	if feed == nil {
		return domain.SortOrderNewest, nil
	}

	if err := domain.ValidateSortOrder(feed.Order); err != nil {
		return "", err
	}

	return feed.Order, nil
}

func (s *server) handleAllFeedItemSnapshot(w http.ResponseWriter, r *http.Request) {
	params, err := parseSnapshotParams(r)
	if err != nil {
		writeError(w, err)

		return
	}

	groups, err := s.cfg.FeedItems.SnapshotAll(r.Context(), params)
	if err != nil {
		writeError(w, err)

		return
	}

	writeJSON(w, http.StatusOK, toFeedItemSnapshot(groups, params.Boundary))
}

func (s *server) handleFeedItemBatch(w http.ResponseWriter, r *http.Request) {
	ids, err := parseBatchIDs(r)
	if err != nil {
		writeError(w, err)

		return
	}

	items, err := s.cfg.FeedItems.GetByIDs(r.Context(), ids)
	if err != nil {
		writeError(w, err)

		return
	}

	writeJSON(w, http.StatusOK, listResponse[feedItemJSON]{Items: mapSlice(items, toFeedItemJSON)})
}

func (s *server) handleFeedItemGet(w http.ResponseWriter, r *http.Request) {
	item, err := s.cfg.FeedItems.GetByID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)

		return
	}

	writeJSON(w, http.StatusOK, itemResponse[feedItemJSON]{Item: toPtr(item, toFeedItemJSON)})
}
