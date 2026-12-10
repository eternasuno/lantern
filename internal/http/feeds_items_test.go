package httpserver

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestFeedItemBatchRequestOrderAndMissingIDs(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	feed := h.seedFeed("Go Blog", "https://feeds.example.com/rss", nil)
	first := h.seedItem(feed.ID, "https://user:secret@example.com/first", func(item *domain.FeedItem) { item.Read = true })
	second := h.seedItem(feed.ID, "", nil)

	recorder := h.authed(http.MethodGet, "/api/feed-items?ids="+first.ID+","+domain.NewID()+","+second.ID, nil)
	requireStatus(t, recorder, http.StatusOK)
	var batch listResponse[feedItemJSON]
	decodeBody(t, recorder, &batch)
	if len(batch.Items) != 2 || batch.Items[0].ID != first.ID || batch.Items[1].ID != second.ID {
		t.Fatalf("batch = %s, want first and second in request order", recorder.Body.String())
	}

	if batch.Items[0].URL == nil || *batch.Items[0].URL != "https://example.com/first" || batch.Items[0].FeedID != feed.ID || !batch.Items[0].Read {
		t.Fatalf("first item fields = %+v", batch.Items[0])
	}

	var wire listResponse[map[string]json.RawMessage]
	decodeBody(t, recorder, &wire)
	if raw, exists := wire.Items[1]["url"]; exists {
		t.Fatalf("expected url to be omitted for linkless item, got %s", raw)
	}
}
