package httpserver

import (
	"net/http"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestRenameFeedAndSavedPage(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	feed := h.seedFeed("Go Blog", "https://feeds.example.com/rss", nil)
	page := h.seedSavedPage("https://example.com/article", false)

	for _, path := range []string{"/api/feeds/" + feed.ID + "/title", "/api/saved-pages/" + page.ID + "/title"} {
		requireStatus(t, h.authed(http.MethodPut, path, map[string]any{"title": "  My Title  "}), http.StatusNoContent)

		for _, body := range []map[string]any{{"title": "   "}, {}} {
			requireAPIError(t, h.authed(http.MethodPut, path, body), http.StatusBadRequest, "InvalidTitle")
		}
	}

	h.succeedRefresh(feed.ID, domain.FeedSyncMeta{}, h.clock.Now())

	if got := h.feedByID(feed.ID).Title; got != "My Title" {
		t.Fatalf("feed title after a refresh = %q, want My Title", got)
	}

	if got := h.savedByID(page.ID).Title; got != "My Title" {
		t.Fatalf("saved page title = %q, want My Title", got)
	}
}
