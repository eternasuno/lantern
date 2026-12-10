package httpserver

import (
	"context"
	"net/http"

	"github.com/eternasuno/lantern/internal/domain"
)

func (s *server) handleFeedItemExtract(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	item, err := s.loadFeedItemWithURL(ctx, r.PathValue("id"))
	if err != nil {
		writeError(w, err)

		return
	}

	if item.ExtractedContent == nil {
		item, err = s.extractFeedItem(ctx, item)
		if err != nil {
			writeError(w, err)

			return
		}
	}

	converted := toFeedItemJSON(*item)

	writeJSON(w, http.StatusOK, itemResponse[feedItemJSON]{Item: &converted})
}

func (s *server) loadFeedItemWithURL(ctx context.Context, id string) (*domain.FeedItem, error) {
	item, err := s.cfg.FeedItems.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if item == nil {
		return nil, domain.NewError(domain.ErrFeedItemNotFound, nil)
	}

	if item.URL == nil {
		return nil, domain.NewError(domain.ErrFeedItemUrlMissing, nil)
	}

	return item, nil
}

func (s *server) extractFeedItem(ctx context.Context, item *domain.FeedItem) (*domain.FeedItem, error) {
	article, err := s.extractWebpage(ctx, *item.URL)
	if err != nil {
		return nil, err
	}

	return s.cfg.FeedItems.SaveExtractedContentIfEmpty(ctx, item.ID, *item.URL, article.Content)
}
