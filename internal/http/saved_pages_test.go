package httpserver

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestSavedPageCreateAndDuplicate(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	published := time.Date(2024, time.May, 1, 12, 0, 0, 0, time.UTC)
	h.extractor.article = domain.ExtractedArticle{
		Title:       "Hello",
		Description: strPtr("desc"),
		Content:     "<p>hi</p>",
		PublishedAt: &published,
	}

	recorder := h.authed(http.MethodPost, "/api/saved-pages", map[string]any{"url": " https://example.com/post?utm_source=news&id=7 "})
	requireStatus(t, recorder, http.StatusCreated)

	var created itemResponse[savedPageJSON]
	decodeBody(t, recorder, &created)
	if created.Item == nil {
		t.Fatal("created response has no item")
	}

	if created.Item.URL != "https://example.com/post?id=7" {
		t.Fatalf("stored url = %q, want the submitted normalized url", created.Item.URL)
	}

	if created.Item.Title != "Hello" || created.Item.Content != "<p>hi</p>" {
		t.Fatalf("created item = %+v", created.Item)
	}

	if created.Item.Description == nil || *created.Item.Description != "desc" {
		t.Fatalf("created description = %v", created.Item.Description)
	}

	if created.Item.PublishedAt == nil || *created.Item.PublishedAt != "2024-05-01T12:00:00Z" {
		t.Fatalf("created publishedAt = %v", created.Item.PublishedAt)
	}

	if created.Item.Read {
		t.Fatal("a new saved page must be unread")
	}

	if h.extractor.calls != 1 {
		t.Fatalf("extract calls = %d", h.extractor.calls)
	}

	if h.extractor.lastURL != "https://example.com/post?id=7" {
		t.Fatalf("extracted url = %q", h.extractor.lastURL)
	}

	duplicate := h.authed(http.MethodPost, "/api/saved-pages", map[string]any{"url": "https://example.com/post?id=7&utm_campaign=again"})
	requireAPIError(t, duplicate, http.StatusConflict, "SavedPageAlreadyExists")

	var conflict errorResponse
	decodeBody(t, duplicate, &conflict)
	if conflict.URL != "https://example.com/post?id=7" || conflict.ID != created.Item.ID {
		t.Fatalf("conflict = %+v, want url=%q id=%q", conflict, "https://example.com/post?id=7", created.Item.ID)
	}

	if h.extractor.calls != 1 {
		t.Fatal("duplicate detection must run before fetching the webpage")
	}
}

func TestSavedPageCreateConflictAtInsertReturnsID(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.extractor.article = domain.ExtractedArticle{Title: "Hello", Content: "<p>hi</p>"}

	var competingID string
	h.extractor.beforeExtract = func(_ context.Context, target domain.NormalizedURL) error {
		competingID = h.seedSavedPage(target.Raw(), false).ID

		return nil
	}

	duplicate := h.authed(http.MethodPost, "/api/saved-pages", map[string]any{"url": "https://user:secret@example.com/race?utm_source=x"})
	requireAPIError(t, duplicate, http.StatusConflict, "SavedPageAlreadyExists")

	var conflict errorResponse
	decodeBody(t, duplicate, &conflict)
	if competingID == "" || conflict.ID != competingID {
		t.Fatalf("conflict id = %q, competing page id = %q", conflict.ID, competingID)
	}

	if conflict.URL != "https://example.com/race" || strings.Contains(duplicate.Body.String(), "secret") {
		t.Fatalf("conflict leaked or mismatched url: %s", duplicate.Body.String())
	}
}

func TestSavedPageLimitError(t *testing.T) {
	t.Parallel()

	h := newHarnessWith(t, func(cfg *Config) {
		cfg.SavedPages = &failingSavedPageRepo{
			SavedPageRepository: cfg.SavedPages,
			err:                 domain.NewError(domain.ErrSavedPageLimitExceeded, nil),
		}
	})
	h.extractor.article = domain.ExtractedArticle{Title: "Saved", Content: "<p>saved</p>"}
	feed := h.seedFeed("Feed", "https://feeds.example.com/rss", nil)
	item := h.seedItem(feed.ID, "https://example.com/item", func(item *domain.FeedItem) { item.Content = strPtr("<p>item</p>") })

	requireAPIError(t, h.authed(http.MethodPost, "/api/saved-pages", map[string]any{"url": "https://example.com/page"}), http.StatusBadRequest, "SavedPageLimitExceeded")
	requireAPIError(t, h.authed(http.MethodPost, "/api/feed-items/"+item.ID+"/save", nil), http.StatusBadRequest, "SavedPageLimitExceeded")
}

func TestSavedPageRedactsURLCredentials(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.extractor.article = domain.ExtractedArticle{Title: "Private", Content: "<p>private</p>"}

	recorder := h.authed(http.MethodPost, "/api/saved-pages", map[string]any{"url": "https://user:supersecret@example.com/private"})
	requireStatus(t, recorder, http.StatusCreated)

	if strings.Contains(recorder.Body.String(), "supersecret") {
		t.Fatalf("response leaked url credentials: %s", recorder.Body.String())
	}

	var created itemResponse[savedPageJSON]
	decodeBody(t, recorder, &created)
	if created.Item.URL != "https://example.com/private" {
		t.Fatalf("url = %q", created.Item.URL)
	}

	recorder = h.authed(http.MethodGet, "/api/saved-pages?ids="+created.Item.ID, nil)
	requireStatus(t, recorder, http.StatusOK)
	var batch listResponse[savedPageJSON]
	decodeBody(t, recorder, &batch)
	if len(batch.Items) != 1 || batch.Items[0].ID != created.Item.ID || batch.Items[0].URL != "https://example.com/private" || strings.Contains(recorder.Body.String(), "supersecret") {
		t.Fatalf("batch leaked or mismatched URL: %s", recorder.Body.String())
	}
}

func TestSavedPageValidationAndUpstreamFailures(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		body       map[string]any
		extractErr error
		wantStatus int
		wantCode   string
	}{
		{
			name:       "unsupported scheme",
			body:       map[string]any{"url": "ftp://example.com/file"},
			wantStatus: http.StatusBadRequest,
			wantCode:   "InvalidPageUrl",
		},
		{
			name:       "empty url",
			body:       map[string]any{"url": "   "},
			wantStatus: http.StatusBadRequest,
			wantCode:   "InvalidPageUrl",
		},
		{
			name:       "fetch failure",
			body:       map[string]any{"url": "https://example.com/post"},
			extractErr: domain.NewError(domain.ErrWebpageFetcherError, errors.New("dial tcp 10.0.0.1: connect: connection refused")),
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "WebpageFetcherError",
		},
		{
			name:       "empty article",
			body:       map[string]any{"url": "https://example.com/post"},
			extractErr: domain.NewError(domain.ErrArticleEmptyContent, nil),
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "ArticleEmptyContent",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			h := newHarness(t)
			h.extractor.err = testCase.extractErr

			recorder := h.authed(http.MethodPost, "/api/saved-pages", testCase.body)
			requireAPIError(t, recorder, testCase.wantStatus, testCase.wantCode)

			if strings.Contains(recorder.Body.String(), "10.0.0.1") {
				t.Fatalf("error response leaked the internal cause: %s", recorder.Body.String())
			}

			if pages := h.allSavedPageIDs(); len(pages) != 0 {
				t.Fatalf("failed create persisted %d pages", len(pages))
			}
		})
	}
}

func TestFeedItemSaveRejectsMissingURL(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	feed := h.seedFeed("Feed", "https://feeds.example.com/rss", nil)
	item := h.seedItem(feed.ID, "", func(item *domain.FeedItem) {
		item.Content = strPtr("<p>feed content</p>")
	})

	recorder := h.authed(http.MethodPost, "/api/feed-items/"+item.ID+"/save", nil)
	requireAPIError(t, recorder, http.StatusBadRequest, "FeedItemUrlMissing")

	if h.extractor.calls != 0 {
		t.Fatalf("webpage extract calls = %d, want none", h.extractor.calls)
	}

	recorder = h.authed(http.MethodGet, "/api/saved-pages/order", nil)
	requireStatus(t, recorder, http.StatusOK)

	var saved savedPageSnapshotResponse
	decodeBody(t, recorder, &saved)
	if len(saved.IDs) != 0 {
		t.Fatalf("saved page IDs = %v, want none", saved.IDs)
	}
}

func TestFeedItemSave(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	feed := h.seedFeed("Feed", "https://feeds.example.com/rss", nil)
	extracted := h.seedItem(feed.ID, "https://example.com/extracted", func(item *domain.FeedItem) {
		item.Title = "Extracted"
		item.Description = strPtr("feed description")
		item.ExtractedContent = strPtr("<p>extracted</p>")
	})
	withContent := h.seedItem(feed.ID, "https://example.com/content", func(item *domain.FeedItem) {
		item.Content = strPtr("<p>content</p>")
	})
	bare := h.seedItem(feed.ID, "https://example.com/bare", func(item *domain.FeedItem) {
		item.Title = "Bare"
	})
	h.extractor.article = domain.ExtractedArticle{Title: "Fetched", Content: "<p>fetched</p>"}

	recorder := h.authed(http.MethodPost, "/api/feed-items/"+extracted.ID+"/save", nil)
	requireStatus(t, recorder, http.StatusCreated)

	var created itemResponse[savedPageJSON]
	decodeBody(t, recorder, &created)
	if created.Item == nil || created.Item.Content != "<p>extracted</p>" {
		t.Fatalf("extracted content was not reused: %+v", created.Item)
	}

	if created.Item.Description == nil || *created.Item.Description != "feed description" {
		t.Fatalf("description = %v", created.Item.Description)
	}

	if created.Item.Read {
		t.Fatal("saved copies must start unread")
	}

	if h.extractor.calls != 0 {
		t.Fatal("saving an item with extracted content must not fetch the webpage")
	}

	duplicate := h.authed(http.MethodPost, "/api/feed-items/"+extracted.ID+"/save", nil)
	requireAPIError(t, duplicate, http.StatusConflict, "SavedPageAlreadyExists")

	var conflict errorResponse
	decodeBody(t, duplicate, &conflict)
	if conflict.URL != "https://example.com/extracted" {
		t.Fatalf("conflict url = %q", conflict.URL)
	}

	recorder = h.authed(http.MethodPost, "/api/feed-items/"+withContent.ID+"/save", nil)
	requireStatus(t, recorder, http.StatusCreated)
	decodeBody(t, recorder, &created)
	if created.Item.Content != "<p>content</p>" {
		t.Fatalf("feed content was not reused: %+v", created.Item)
	}

	if h.extractor.calls != 0 {
		t.Fatal("saving an item with feed content must not fetch the webpage")
	}

	recorder = h.authed(http.MethodPost, "/api/feed-items/"+bare.ID+"/save", nil)
	requireStatus(t, recorder, http.StatusCreated)
	decodeBody(t, recorder, &created)
	if created.Item.Content != "<p>fetched</p>" || created.Item.Title != "Fetched" {
		t.Fatalf("fetched save = %+v", created.Item)
	}

	if h.extractor.calls != 1 {
		t.Fatalf("expected one webpage fetch, got %d", h.extractor.calls)
	}

	missing := h.authed(http.MethodPost, "/api/feed-items/"+domain.NewID()+"/save", nil)
	requireAPIError(t, missing, http.StatusNotFound, "FeedItemNotFound")
}
