package httpserver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestFeedItemExtract(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	feed := h.seedFeed("Go Blog", "https://feeds.example.com/rss", nil)
	cached := h.seedItem(feed.ID, "https://example.com/cached", func(item *domain.FeedItem) {
		item.ExtractedContent = strPtr("<p>cached</p>")
	})
	bare := h.seedItem(feed.ID, "https://example.com/bare", nil)
	h.extractor.article = domain.ExtractedArticle{Title: "Extracted", Content: "<p>extracted</p>"}

	recorder := h.authed(http.MethodPost, "/api/feed-items/"+cached.ID+"/extract", nil)
	requireStatus(t, recorder, http.StatusOK)

	var extracted itemResponse[feedItemJSON]
	decodeBody(t, recorder, &extracted)
	if extracted.Item == nil || extracted.Item.ExtractedContent == nil || *extracted.Item.ExtractedContent != "<p>cached</p>" {
		t.Fatalf("cached item = %+v", extracted.Item)
	}

	if h.extractor.calls != 0 {
		t.Fatal("cached extraction must not fetch the webpage")
	}

	recorder = h.authed(http.MethodPost, "/api/feed-items/"+bare.ID+"/extract", nil)
	requireStatus(t, recorder, http.StatusOK)
	decodeBody(t, recorder, &extracted)
	if extracted.Item.ExtractedContent == nil || *extracted.Item.ExtractedContent != "<p>extracted</p>" {
		t.Fatalf("extracted item = %+v", extracted.Item)
	}

	if h.extractor.calls != 1 {
		t.Fatalf("webpage extract calls = %d", h.extractor.calls)
	}

	stored := h.feedItemByID(bare.ID)
	if stored.ExtractedContent == nil || *stored.ExtractedContent != "<p>extracted</p>" {
		t.Fatal("extracted content was not stored")
	}

	requireAPIError(t, h.authed(http.MethodPost, "/api/feed-items/"+domain.NewID()+"/extract", nil), http.StatusNotFound, "FeedItemNotFound")

	h.extractor.err = domain.NewError(domain.ErrArticleExtractorError, errors.New("readability failed"))
	failing := h.seedItem(feed.ID, "https://example.com/failing", nil)
	requireAPIError(t, h.authed(http.MethodPost, "/api/feed-items/"+failing.ID+"/extract", nil), http.StatusUnprocessableEntity, "ArticleExtractorError")
}

func TestFeedItemExtractRejectsMissingURL(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	feed := h.seedFeed("Feed", "https://feeds.example.com/rss", nil)
	bare := h.seedItem(feed.ID, "", nil)
	cached := h.seedItem(feed.ID, "", func(item *domain.FeedItem) {
		item.ExtractedContent = strPtr("<p>cached</p>")
	})

	for _, item := range []domain.FeedItem{bare, cached} {
		recorder := h.authed(http.MethodPost, "/api/feed-items/"+item.ID+"/extract", nil)
		requireAPIError(t, recorder, http.StatusBadRequest, "FeedItemUrlMissing")
	}

	if h.extractor.calls != 0 {
		t.Fatalf("webpage extract calls = %d, want none", h.extractor.calls)
	}
}

func TestFeedItemExtractReturnsFirstStoredContent(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	feed := h.seedFeed("Go Blog", "https://feeds.example.com/rss", nil)
	item := h.seedItem(feed.ID, "https://example.com/race", nil)

	started := make(chan struct{}, 2)
	release := make(chan struct{})
	h.extractor.beforeExtract = func(ctx context.Context, target domain.NormalizedURL) error {
		started <- struct{}{}
		<-release

		return nil
	}
	h.extractor.article = domain.ExtractedArticle{Title: "Second", Content: "<p>second</p>"}

	var (
		wg  sync.WaitGroup
		rec [2]*httptest.ResponseRecorder
	)
	for i := range 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			rec[idx] = h.authed(http.MethodPost, "/api/feed-items/"+item.ID+"/extract", nil)
		}(i)
	}

	<-started
	<-started

	// Simulate an independent worker winning the race before extract finishes.
	const firstContent = "<p>first</p>"
	first, err := h.db.FeedItems().SaveExtractedContentIfEmpty(context.Background(), item.ID, *item.URL, firstContent)
	close(release)
	wg.Wait()
	if err != nil {
		t.Fatalf("first writer: %v", err)
	}

	if first == nil || first.ExtractedContent == nil || *first.ExtractedContent != firstContent {
		t.Fatalf("first writer returned %+v, want content %q", first, firstContent)
	}

	for i, r := range rec {
		requireStatus(t, r, http.StatusOK)
		var resp itemResponse[feedItemJSON]
		decodeBody(t, r, &resp)
		if resp.Item == nil || resp.Item.ExtractedContent == nil || *resp.Item.ExtractedContent != firstContent {
			t.Fatalf("response %d = %+v, want first-writer content", i, resp.Item)
		}
	}

	h.extractor.mu.Lock()
	calls := h.extractor.calls
	h.extractor.mu.Unlock()
	if calls != 2 {
		t.Fatalf("webpage extract calls = %d, want 2", calls)
	}
}

func TestFeedItemExtractReturnsCurrentItemAfterURLChange(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	feed := h.seedFeed("Go Blog", "https://feeds.example.com/rss", nil)
	item := h.seedItem(feed.ID, "https://example.com/old", nil)
	const newURL = "https://example.com/new"

	h.extractor.article = domain.ExtractedArticle{Content: "<p>Old URL body</p>"}
	h.extractor.beforeExtract = func(ctx context.Context, target domain.NormalizedURL) error {
		_, err := h.db.WriteDB().ExecContext(ctx, `UPDATE feed_item SET url = ?, extracted_content = NULL WHERE id = ?`, newURL, item.ID)

		return err
	}

	recorder := h.authed(http.MethodPost, "/api/feed-items/"+item.ID+"/extract", nil)
	requireStatus(t, recorder, http.StatusOK)

	var resp itemResponse[feedItemJSON]
	decodeBody(t, recorder, &resp)
	if resp.Item == nil || resp.Item.ID != item.ID || resp.Item.URL == nil || *resp.Item.URL != newURL || resp.Item.ExtractedContent != nil {
		t.Fatalf("response item = %+v, want the same item at %s with no cache", resp.Item, newURL)
	}

	if h.extractor.lastURL != item.URL.Raw() {
		t.Fatalf("fetched URL = %q, want %q", h.extractor.lastURL, item.URL.Raw())
	}

	stored := h.feedItemByID(item.ID)
	if stored.ExtractedContent != nil {
		t.Fatal("stale body was cached")
	}
}

func blockForegroundExtraction(h *harness) (<-chan struct{}, chan struct{}) {
	entered := make(chan struct{}, maxConcurrentForegroundFetches+2)
	release := make(chan struct{})

	h.extractor.beforeExtract = func(ctx context.Context, _ domain.NormalizedURL) error {
		entered <- struct{}{}
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	h.extractor.article = domain.ExtractedArticle{Title: "Ok", Content: "<p>ok</p>"}

	return entered, release
}

func TestForegroundFetchSemaphoreBoundsConcurrency(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	entered, release := blockForegroundExtraction(h)

	responses := make(chan *httptest.ResponseRecorder, maxConcurrentForegroundFetches)
	var wg sync.WaitGroup
	defer func() {
		close(release)
		wg.Wait()
		close(responses)
		for rec := range responses {
			requireStatus(t, rec, http.StatusCreated)
		}
	}()

	for i := range maxConcurrentForegroundFetches {
		req := h.newRequest(http.MethodPost, "/api/saved-pages", map[string]any{"url": "https://example.com/sem/" + strconv.Itoa(i)})
		req.AddCookie(h.sessionCookie())
		wg.Add(1)
		go func() {
			defer wg.Done()
			responses <- h.do(req)
		}()
	}

	for range maxConcurrentForegroundFetches {
		select {
		case <-entered:
		case rec := <-responses:
			t.Fatalf("request returned before extraction was released: status %d body %s", rec.Code, rec.Body.String())
		}
	}

	// Fifth request is rejected immediately without blocking when all slots are busy.
	requireAPIError(t, h.authed(http.MethodPost, "/api/saved-pages", map[string]any{"url": "https://example.com/sem/overflow"}), http.StatusTooManyRequests, "TooManyRequests")
	requireAPIError(t, h.authed(http.MethodPost, "/api/feeds/preview", map[string]any{"url": "https://example.com/sem/feed"}), http.StatusTooManyRequests, "TooManyRequests")

	h.extractor.mu.Lock()
	calls := h.extractor.calls
	h.extractor.mu.Unlock()
	if calls != maxConcurrentForegroundFetches {
		t.Fatalf("extract calls = %d, want %d", calls, maxConcurrentForegroundFetches)
	}

}

func TestFeedItemExtractAdmission(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	feed := h.seedFeed("Go Blog", "https://feeds.example.com/rss", nil)
	items := make([]domain.FeedItem, 0, maxConcurrentForegroundFetches)
	for i := range maxConcurrentForegroundFetches {
		items = append(items, h.seedItem(feed.ID, "https://example.com/admit/"+strconv.Itoa(i), nil))
	}

	cachedItem := h.seedItem(feed.ID, "https://example.com/cached", func(item *domain.FeedItem) {
		item.ExtractedContent = strPtr("<p>cached</p>")
	})
	overflowItem := h.seedItem(feed.ID, "https://example.com/overflow", nil)

	entered, release := blockForegroundExtraction(h)

	responses := make(chan *httptest.ResponseRecorder, maxConcurrentForegroundFetches)
	var wg sync.WaitGroup
	defer func() {
		close(release)
		wg.Wait()
		close(responses)
		for rec := range responses {
			requireStatus(t, rec, http.StatusOK)
		}
	}()

	for i := range maxConcurrentForegroundFetches {
		req := h.newRequest(http.MethodPost, "/api/feed-items/"+items[i].ID+"/extract", nil)
		req.AddCookie(h.sessionCookie())
		wg.Add(1)
		go func() {
			defer wg.Done()
			responses <- h.do(req)
		}()
	}

	for range maxConcurrentForegroundFetches {
		select {
		case <-entered:
		case rec := <-responses:
			t.Fatalf("request returned before extraction was released: status %d body %s", rec.Code, rec.Body.String())
		}
	}

	// A cached item is served without a fetch slot; a new uncached item is rejected.
	requireStatus(t, h.authed(http.MethodPost, "/api/feed-items/"+cachedItem.ID+"/extract", nil), http.StatusOK)

	requireAPIError(t, h.authed(http.MethodPost, "/api/feed-items/"+overflowItem.ID+"/extract", nil), http.StatusTooManyRequests, "TooManyRequests")

	requireAPIError(t, h.authed(http.MethodPost, "/api/feed-items/"+items[0].ID+"/extract", nil), http.StatusTooManyRequests, "TooManyRequests")

	h.extractor.mu.Lock()
	calls := h.extractor.calls
	h.extractor.mu.Unlock()
	if calls != maxConcurrentForegroundFetches {
		t.Fatalf("extract calls = %d, want %d", calls, maxConcurrentForegroundFetches)
	}
}

func TestFeedItemExtractDeadline(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		feed := h.seedFeed("Go Blog", "https://feeds.example.com/rss", nil)
		slow := h.seedItem(feed.ID, "https://example.com/slow", nil)
		fast := h.seedItem(feed.ID, "https://example.com/fast", nil)

		h.extractor.beforeExtract = func(ctx context.Context, target domain.NormalizedURL) error {
			if strings.HasSuffix(target.Raw(), "/slow") {
				<-ctx.Done()

				return domain.NewError(domain.ErrWebpageFetcherError, ctx.Err())
			}

			return nil
		}
		h.extractor.article = domain.ExtractedArticle{Title: "Fast", Content: "<p>fast</p>"}

		start := time.Now()
		requireAPIError(t, h.authed(http.MethodPost, "/api/feed-items/"+slow.ID+"/extract", nil), http.StatusUnprocessableEntity, "WebpageFetcherError")
		if elapsed := time.Since(start); elapsed != 55*time.Second {
			t.Fatalf("extraction took %s, want 55s", elapsed)
		}

		requireStatus(t, h.authed(http.MethodPost, "/api/feed-items/"+fast.ID+"/extract", nil), http.StatusOK)
	})
}

func TestFeedItemExtractRequestCancellation(t *testing.T) {
	t.Parallel()

	repo := &countingExtractionRepo{}
	h := newHarnessWith(t, func(cfg *Config) {
		repo.FeedItemRepository = cfg.FeedItems
		cfg.FeedItems = repo
	})
	feed := h.seedFeed("Feed", "https://feeds.example.com/rss", nil)
	item := h.seedItem(feed.ID, "https://example.com/item", nil)
	started := make(chan struct{})
	h.extractor.beforeExtract = func(ctx context.Context, _ domain.NormalizedURL) error {
		close(started)
		<-ctx.Done()

		return nil
	}
	h.extractor.article = domain.ExtractedArticle{Content: "<p>content</p>"}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	req := h.newRequest(http.MethodPost, "/api/feed-items/"+item.ID+"/extract", nil).WithContext(ctx)
	req.AddCookie(h.sessionCookie())
	finished := make(chan *httptest.ResponseRecorder, 1)
	go func() { finished <- h.do(req) }()
	<-started
	cancel()

	requireAPIError(t, <-finished, http.StatusInternalServerError, "RequestFailed")
	if repo.saves != 0 {
		t.Fatalf("save calls = %d, want 0", repo.saves)
	}
}

type countingExtractionRepo struct {
	domain.FeedItemRepository
	saves int
}

func (r *countingExtractionRepo) SaveExtractedContentIfEmpty(ctx context.Context, id string, sourceURL domain.NormalizedURL, content string) (*domain.FeedItem, error) {
	r.saves++

	return r.FeedItemRepository.SaveExtractedContentIfEmpty(ctx, id, sourceURL, content)
}

func TestFeedItemExtractContainsPanic(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	feed := h.seedFeed("Feed", "https://feeds.example.com/rss", nil)
	item := h.seedItem(feed.ID, "https://example.com/item", nil)
	h.extractor.beforeExtract = func(context.Context, domain.NormalizedURL) error {
		panic("extractor panic")
	}

	requireAPIError(t, h.authed(http.MethodPost, "/api/feed-items/"+item.ID+"/extract", nil), http.StatusInternalServerError, "RequestFailed")
	if h.feedItemByID(item.ID).ExtractedContent != nil {
		t.Fatal("panicking extraction saved content")
	}
}
