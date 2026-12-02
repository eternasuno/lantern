package httpserver

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestFeedItemBatchRequestOrderAndMissingIDs(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	feed := h.seedFeed("Go Blog", "https://feeds.example.com/rss", nil)
	first := h.seedItem(feed.ID, "https://user:secret@example.com/first", func(item *domain.FeedItem) { item.Read = true })
	second := h.seedItem(feed.ID, "https://example.com/second", nil)

	recorder := h.authed(http.MethodGet, "/api/feed-items?ids="+first.ID+","+domain.NewID()+","+second.ID, nil)
	requireStatus(t, recorder, http.StatusOK)
	var batch listResponse[feedItemJSON]
	decodeBody(t, recorder, &batch)
	if len(batch.Items) != 2 || batch.Items[0].ID != first.ID || batch.Items[1].ID != second.ID {
		t.Fatalf("batch = %s, want first and second in request order", recorder.Body.String())
	}

	if batch.Items[0].URL != "https://example.com/first" || batch.Items[0].FeedID != feed.ID || !batch.Items[0].Read {
		t.Fatalf("first item fields = %+v", batch.Items[0])
	}
}

func TestFeedItemRepositoryErrorsAreSanitized(t *testing.T) {
	t.Parallel()

	h := newHarnessWith(t, func(cfg *Config) {
		cfg.FeedItems = &failingFeedItemRepo{
			FeedItemRepository: cfg.FeedItems,
			err:                domain.NewError(domain.ErrFeedItemRepositoryError, errors.New("sqlite: disk I/O error at /data/lantern.db")),
		}
	})

	for _, target := range []string{"/api/feed-items/order", "/api/feed-items?ids=" + domain.NewID()} {
		recorder := h.authed(http.MethodGet, target, nil)
		requireAPIError(t, recorder, http.StatusInternalServerError, "FeedItemRepositoryError")
		if strings.TrimSpace(recorder.Body.String()) != `{"error":"FeedItemRepositoryError"}` {
			t.Fatalf("unexpected error payload: %s", recorder.Body.String())
		}
	}
}
