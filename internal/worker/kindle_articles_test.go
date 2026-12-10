package worker

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestRunJobResolvesFeedItemBodies(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)

	defaultFeed := domain.Feed{ID: "default", Title: "Default Feed", ReaderMode: domain.ReaderModeDefault, Order: domain.SortOrderNewest}
	extractedFeed := domain.Feed{ID: "extracted", Title: "Extracted Feed", ReaderMode: domain.ReaderModeExtracted, Order: domain.SortOrderNewest}

	items := map[string][]domain.FeedItem{
		"default": {
			{ID: "default-content", FeedID: "default", URL: ptrTo(testURL(t, "https://example.com/default-content")), Title: "Default Content", Content: ptrTo("<p>content</p>"), Description: ptrTo("<p>description</p>")},
			{ID: "default-description", FeedID: "default", URL: ptrTo(testURL(t, "https://example.com/default-description")), Title: "Default Description", Description: ptrTo("<p>description</p>")},
			{ID: "default-empty", FeedID: "default", URL: ptrTo(testURL(t, "https://example.com/default-empty")), Title: "Default Empty"},
		},
		"extracted": {
			{ID: "linkless-content", FeedID: "extracted", Title: "Linkless Content", Content: ptrTo("<p>linkless content</p>"), Description: ptrTo("<p>description</p>"), ExtractedContent: ptrTo("<p>stale cached body</p>")},
			{ID: "linkless-description", FeedID: "extracted", Title: "Linkless Description", Description: ptrTo("<p>linkless description</p>")},
			{ID: "linkless-empty", FeedID: "extracted", Title: "Linkless Empty"},
			{ID: "extracted-cached", FeedID: "extracted", URL: ptrTo(testURL(t, "https://example.com/extracted-cached")), Title: "Cached", Content: ptrTo("<p>default content</p>"), ExtractedContent: ptrTo("<p>cached extracted</p>")},
			{ID: "extracted-fetch", FeedID: "extracted", URL: ptrTo(testURL(t, "https://example.com/uncached")), Title: "Fetched"},
			{ID: "extracted-fetch-fail", FeedID: "extracted", URL: ptrTo(testURL(t, "https://example.com/fetch-fail")), Title: "Fetch Fail", Content: ptrTo("<p>fetch fallback</p>")},
			{ID: "extracted-extract-fail", FeedID: "extracted", URL: ptrTo(testURL(t, "https://example.com/extract-fail")), Title: "Extract Fail", Description: ptrTo("<p>description fallback</p>")},
		},
	}

	sends := &fakeKindleSendRepository{
		feeds: []domain.Feed{defaultFeed, extractedFeed},
		items: items,
	}

	extractor := &fakeWebpageExtractor{}
	extractor.extract = func(ctx context.Context, url domain.NormalizedURL) (domain.ExtractedArticle, error) {
		switch url.Raw() {
		case "https://example.com/uncached":
			return domain.ExtractedArticle{Content: "<p>extracted body</p>"}, nil
		default:
			return domain.ExtractedArticle{}, errors.New("extraction failed")
		}
	}

	feedItems := &fakeFeedItemRepository{}
	builder := &fakeEPUBBuilder{}

	sender := newTestKindleSender(t, KindleConfig{
		KindleSends:      sends,
		FeedItems:        feedItems,
		WebpageExtractor: extractor,
		EPUBBuilder:      builder,
		MailSender:       &fakeMailSender{},
		Now:              func() time.Time { return now },
	})

	if _, err := sender.EnqueueManual(context.Background()); err != nil {
		t.Fatalf("EnqueueManual() error = %v", err)
	}

	sender.Wait()

	if sends.completedList()[0].status != domain.KindleStatusSucceeded {
		t.Fatalf("completed status = %s, want succeeded", sends.completedList()[0].status)
	}

	captured := builder.captured()
	articles := make(map[string]domain.KindleArticle, len(captured.articles))
	for _, article := range captured.articles {
		articles[article.ID] = article
	}

	wantBodies := map[string]string{
		"default-content":        "<p>content</p>",
		"default-description":    "<p>description</p>",
		"default-empty":          "",
		"extracted-cached":       "<p>cached extracted</p>",
		"extracted-fetch":        "<p>extracted body</p>",
		"extracted-fetch-fail":   "<p>fetch fallback</p>",
		"extracted-extract-fail": "<p>description fallback</p>",
		"linkless-content":       "<p>linkless content</p>",
		"linkless-description":   "<p>linkless description</p>",
		"linkless-empty":         "",
	}

	for id, want := range wantBodies {
		article, ok := articles[id]
		if !ok || article.HTMLBody != want {
			t.Fatalf("article %q = %+v, want body %q", id, article, want)
		}
	}

	for _, id := range []string{"linkless-content", "linkless-description", "linkless-empty"} {
		if url := articles[id].URL; url != "" {
			t.Fatalf("article %q original link URL = %q, want empty", id, url)
		}
	}

	fetched := extractor.callList()
	slices.Sort(fetched)
	wantFetched := []string{"https://example.com/extract-fail", "https://example.com/fetch-fail", "https://example.com/uncached"}
	if !slices.Equal(fetched, wantFetched) {
		t.Fatalf("fetched URLs = %v, want %v", fetched, wantFetched)
	}

	saved := feedItems.savedList()
	savedIDs := make([]string, 0, len(saved))
	for _, entry := range saved {
		savedIDs = append(savedIDs, entry.id)
		if entry.content != "<p>extracted body</p>" {
			t.Fatalf("saved extracted content = %q, want %q", entry.content, "<p>extracted body</p>")
		}
	}

	if !slices.Equal(savedIDs, []string{"extracted-fetch"}) {
		t.Fatalf("cached extracted IDs = %v, want [extracted-fetch]", savedIDs)
	}
}

func TestExtractFeedItemContinuesOnCacheWriteError(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
	feed := domain.Feed{
		ID:         "feed-1",
		URL:        testURL(t, "https://example.com/feed.xml"),
		Title:      "Feed",
		ReaderMode: domain.ReaderModeExtracted,
		Order:      domain.SortOrderNewest,
	}
	item := domain.FeedItem{
		ID:     "item-1",
		FeedID: "feed-1",
		URL:    ptrTo(testURL(t, "https://example.com/item")),
		Title:  "Item",
	}

	sends := &fakeKindleSendRepository{
		feeds: []domain.Feed{feed},
		items: map[string][]domain.FeedItem{"feed-1": {item}},
	}
	builder := &fakeEPUBBuilder{}
	sender := newTestKindleSender(t, KindleConfig{
		KindleSends: sends,
		FeedItems:   &fakeFeedItemRepository{saveErr: errors.New("db busy for https://user:secret@example.com/db")},
		WebpageExtractor: &fakeWebpageExtractor{extract: func(ctx context.Context, url domain.NormalizedURL) (domain.ExtractedArticle, error) {
			return domain.ExtractedArticle{Content: "<p>fresh</p>"}, nil
		}},
		EPUBBuilder: builder,
		MailSender:  &fakeMailSender{},
		Now:         func() time.Time { return now },
	})

	if _, err := sender.EnqueueManual(context.Background()); err != nil {
		t.Fatalf("EnqueueManual() error = %v", err)
	}

	sender.Wait()

	captured := builder.captured()
	if len(captured.articles) != 1 || captured.articles[0].HTMLBody != "<p>fresh</p>" {
		t.Fatalf("articles = %+v, want extracted body despite cache save error", captured.articles)
	}
}

func TestLoadArticleUsesCurrentURLAfterRefresh(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		url     string
		cache   string
		wantURL string
	}{
		{name: "new URL has no cache", url: "https://user:pass@example.com/new", wantURL: "https://example.com/new"},
		{name: "new URL has a cache", url: "https://example.com/new", cache: "<p>New URL body</p>", wantURL: "https://example.com/new"},
		{name: "URL was removed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			const defaultBody = "<p>Feed body</p>"
			feed := domain.Feed{ID: "feed-1", ReaderMode: domain.ReaderModeExtracted}
			item := domain.FeedItem{ID: "item-1", FeedID: feed.ID, URL: ptrTo(testURL(t, "https://example.com/old")), Content: ptrTo(defaultBody)}
			var newURL *domain.NormalizedURL
			if tc.url != "" {
				newURL = ptrTo(testURL(t, tc.url))
			}

			feedItems := &fakeFeedItemRepository{}
			extractor := &fakeWebpageExtractor{extract: func(_ context.Context, _ domain.NormalizedURL) (domain.ExtractedArticle, error) {
				feedItems.currentURLs = map[string]*domain.NormalizedURL{item.ID: newURL}
				feedItems.extracted = map[string]string{item.ID: tc.cache}

				return domain.ExtractedArticle{Content: "<p>Old URL body</p>"}, nil
			}}
			sender := &KindleSender{
				kindleSends: &fakeKindleSendRepository{
					feeds: []domain.Feed{feed},
					items: map[string][]domain.FeedItem{feed.ID: {item}},
				},
				feedItems:        feedItems,
				webpageExtractor: extractor,
			}

			article, ok, err := sender.loadArticle(context.Background(), domain.KindleArticleRef{ID: item.ID}, domain.KindleLanguageEnglish)
			if err != nil || !ok {
				t.Fatalf("loadArticle() = %v, %v, want an article", ok, err)
			}

			if article.HTMLBody != defaultBody {
				t.Fatalf("article body = %q, want %q", article.HTMLBody, defaultBody)
			}

			if article.URL != tc.wantURL {
				t.Fatalf("article URL = %q, want %q", article.URL, tc.wantURL)
			}

			if fetched := extractor.callList(); !slices.Equal(fetched, []string{item.URL.Raw()}) {
				t.Fatalf("fetched URLs = %v, want [%s]", fetched, item.URL.Raw())
			}

			if got := feedItems.extractedFor(item.ID); got != tc.cache || len(feedItems.savedList()) != 0 {
				t.Fatalf("cached body = %q, writes = %v, want %q with no writes", got, feedItems.savedList(), tc.cache)
			}
		})
	}
}

func TestExtractFeedItemKeepsConcurrentWinnerContent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		existing string
		want     string
	}{
		{name: "existing winner is kept", existing: "<p>winner</p>", want: "<p>winner</p>"},
		{name: "blank winner is replaced", existing: " \t\n\u00a0", want: "<p>mine</p>"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
			feed := domain.Feed{ID: "feed-1", Title: "Feed", ReaderMode: domain.ReaderModeExtracted, Order: domain.SortOrderNewest}
			// The unread snapshot predates the winner's write, so it carries no extracted content.
			item := domain.FeedItem{ID: "item-1", FeedID: "feed-1", URL: ptrTo(testURL(t, "https://example.com/item")), Title: "Item"}

			sends := &fakeKindleSendRepository{
				feeds: []domain.Feed{feed},
				items: map[string][]domain.FeedItem{"feed-1": {item}},
			}
			feedItems := &fakeFeedItemRepository{extracted: map[string]string{"item-1": tt.existing}}
			builder := &fakeEPUBBuilder{}

			sender := newTestKindleSender(t, KindleConfig{
				KindleSends: sends,
				FeedItems:   feedItems,
				WebpageExtractor: &fakeWebpageExtractor{extract: func(ctx context.Context, url domain.NormalizedURL) (domain.ExtractedArticle, error) {
					return domain.ExtractedArticle{Content: "<p>mine</p>"}, nil
				}},
				EPUBBuilder: builder,
				MailSender:  &fakeMailSender{},
				Now:         func() time.Time { return now },
			})

			if _, err := sender.EnqueueManual(context.Background()); err != nil {
				t.Fatalf("EnqueueManual() error = %v", err)
			}

			sender.Wait()

			captured := builder.captured()
			if len(captured.articles) != 1 || captured.articles[0].HTMLBody != tt.want {
				t.Fatalf("articles = %+v, want a single article with body %q", captured.articles, tt.want)
			}

			if got := feedItems.extractedFor("item-1"); got != tt.want {
				t.Fatalf("persisted extracted content = %q, want %q", got, tt.want)
			}
		})
	}
}
func TestRunJobStreamsArticlesAndBooksWithBoundedLiveState(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
	pages := []domain.SavedPage{
		{ID: "page-1", URL: testURL(t, "https://example.com/p1"), Title: "P1", Content: "<p>body1</p>"},
		{ID: "page-2", URL: testURL(t, "https://example.com/p2"), Title: "P2", Content: "<p>body2</p>"},
	}
	feed := domain.Feed{ID: "feed-1", Title: "Feed", Order: domain.SortOrderOldest}
	items := map[string][]domain.FeedItem{
		"feed-1": {
			{ID: "item-1", FeedID: "feed-1", URL: ptrTo(testURL(t, "https://example.com/i1")), Title: "I1", Content: ptrTo("<p>i1</p>")},
			{ID: "item-2", FeedID: "feed-1", URL: ptrTo(testURL(t, "https://example.com/i2")), Title: "I2", Content: ptrTo("<p>i2</p>")},
		},
	}

	var events []string

	sends := &fakeKindleSendRepository{
		savedPages: pages,
		feeds:      []domain.Feed{feed},
		items:      items,
		onGetArticle: func(ref domain.KindleArticleRef) {
			events = append(events, "get:"+ref.ID)
		},
	}

	packer := &boundedStreamPacker{
		books: []domain.EPUBBook{
			{Title: "book-1", Filename: "b1.epub", Data: []byte("b1"), SavedPageIDs: []string{"page-1", "page-2"}, ArticleCount: 2},
			{Title: "book-2", Filename: "b2.epub", Data: []byte("b2"), FeedItemIDs: []string{"item-1", "item-2"}, ArticleCount: 2},
		},
		onAdd: func(id string) {
			events = append(events, "add:"+id)
		},
		onFinish: func() {
			events = append(events, "finish")
		},
		onRead: func(index int) {
			events = append(events, fmt.Sprintf("read:%d", index))
		},
		onClose: func() {
			events = append(events, "close")
		},
	}

	mailer := &fakeMailSender{}
	mailer.send = func(ctx context.Context, delivery domain.KindleDelivery, book domain.EPUBBook) error {
		events = append(events, "send:"+book.Title)

		return nil
	}

	sender := newTestKindleSender(t, KindleConfig{
		KindleSends: sends,
		EPUBBuilder: &fakeEPUBBuilder{packer: packer},
		MailSender:  mailer,
		Now:         func() time.Time { return now },
	})

	if _, err := sender.EnqueueManual(context.Background()); err != nil {
		t.Fatalf("EnqueueManual() error = %v", err)
	}

	sender.Wait()

	if !packer.closed {
		t.Fatal("expected packer.Close() to be called")
	}

	wantEvents := []string{
		"get:page-1", "add:page-1",
		"get:page-2", "add:page-2",
		"get:item-1", "add:item-1",
		"get:item-2", "add:item-2",
		"finish",
		"read:0", "send:book-1",
		"read:1", "send:book-2",
		"close",
	}
	if !slices.Equal(events, wantEvents) {
		t.Fatalf("events = %v, want %v", events, wantEvents)
	}
}

func TestRunJobClosesPackerOnFailureAndCancellation(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
	page := domain.SavedPage{ID: "page-1", URL: testURL(t, "https://example.com/p1"), Title: "P1", Content: "body"}

	t.Run("mail failure closes packer", func(t *testing.T) {
		t.Parallel()

		packer := &boundedStreamPacker{
			books: []domain.EPUBBook{{Title: "book-1", SavedPageIDs: []string{"page-1"}, ArticleCount: 1}},
		}
		mailer := &fakeMailSender{
			send: func(ctx context.Context, delivery domain.KindleDelivery, book domain.EPUBBook) error {
				return errors.New("smtp down")
			},
		}

		sender := newTestKindleSender(t, KindleConfig{
			KindleSends: &fakeKindleSendRepository{savedPages: []domain.SavedPage{page}},
			EPUBBuilder: &fakeEPUBBuilder{packer: packer},
			MailSender:  mailer,
			Now:         func() time.Time { return now },
		})

		if _, err := sender.EnqueueManual(context.Background()); err != nil {
			t.Fatalf("EnqueueManual() error = %v", err)
		}

		sender.Wait()

		if !packer.closed {
			t.Fatal("expected packer.Close() after mail failure")
		}
	})

	t.Run("base context cancel closes packer", func(t *testing.T) {
		t.Parallel()

		baseCtx, cancel := context.WithCancel(context.Background())
		packer := &boundedStreamPacker{}
		sends := &fakeKindleSendRepository{
			savedPages: []domain.SavedPage{page},
			onGetArticle: func(ref domain.KindleArticleRef) {
				cancel()
			},
		}

		sender := newTestKindleSender(t, KindleConfig{
			BaseCtx:     baseCtx,
			KindleSends: sends,
			EPUBBuilder: &fakeEPUBBuilder{packer: packer},
			MailSender:  &fakeMailSender{},
			Now:         func() time.Time { return now },
		})

		if _, err := sender.EnqueueManual(context.Background()); err != nil {
			t.Fatalf("EnqueueManual() error = %v", err)
		}

		sender.Wait()

		if !packer.closed {
			t.Fatal("expected packer.Close() after context cancellation")
		}
	})
}
