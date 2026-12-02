package worker

import (
	"context"
	"errors"
	"github.com/eternasuno/reader/internal/domain"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestRefreshSyncsDueFeed(t *testing.T) {
	t.Parallel()

	finishedAt := refreshTestNow.Add(7 * time.Second)
	feed := testRefreshFeed(t, "feed-1")
	feed.Title = "Old Title"

	fx := newRefreshFixture(feed)
	fx.cfg.Now = sequenceClock(refreshTestNow, finishedAt)
	entries := []domain.ParsedFeedEntry{
		parsedEntry(t, "https://example.com/one", "One"),
		parsedEntry(t, "https://example.com/two", "Two"),
	}
	fx.parser.parsed = domain.ParsedFeed{
		Title:   "Fresh Title",
		SiteURL: ptrTo("https://example.com/"),
		IconURL: ptrTo("https://example.com/icon.png"),
		Entries: slices.Clone(entries),
	}

	_, stop := fx.start(t)

	waitFor(t, func() bool { return fx.recordedCount() == 1 }, "feed refreshed")
	stop()

	claims := fx.feeds.claimList()
	if len(claims) != 1 || claims[0].feedID != "feed-1" || !claims[0].now.Equal(refreshTestNow) {
		t.Fatalf("claims = %+v, want one claim of feed-1 at %v", claims, refreshTestNow)
	}

	if !slices.Equal(fx.fetcher.calls, []string{feed.URL.Raw()}) {
		t.Fatalf("fetched URLs = %v, want [%s]", fx.fetcher.calls, feed.URL.Raw())
	}

	succeeded := fx.feeds.succeededList()
	if len(succeeded) != 1 {
		t.Fatalf("SucceedRefresh calls = %d, want 1", len(succeeded))
	}

	assertSucceededRefresh(t, succeeded[0], claims[0].attemptID, finishedAt, entries)

	if failed, released := fx.feeds.failedList(), fx.feeds.releasedList(); len(failed) != 0 || len(released) != 0 {
		t.Fatalf("failed = %v, released = %v, want none", failed, released)
	}
}

func assertSucceededRefresh(t *testing.T, got succeededRefresh, attemptID string, finishedAt time.Time, entries []domain.ParsedFeedEntry) {
	t.Helper()

	if got.attemptID != attemptID || got.feedID != "feed-1" {
		t.Fatalf("succeeded attempt/feed = %q/%q, want %q/feed-1", got.attemptID, got.feedID, attemptID)
	}

	wantMeta := domain.FeedSyncMeta{
		Title:   "Fresh Title",
		SiteURL: ptrTo("https://example.com/"),
		IconURL: ptrTo("https://example.com/icon.png"),
	}
	if !reflect.DeepEqual(got.meta, wantMeta) {
		t.Fatalf("meta = %+v, want %+v", got.meta, wantMeta)
	}

	if !reflect.DeepEqual(got.entries, entries) {
		t.Fatalf("entries = %+v, want %+v in source order", got.entries, entries)
	}

	wantNext := finishedAt.Add(30 * time.Minute)
	if !got.finishedAt.Equal(finishedAt) || !got.nextRefreshAt.Equal(wantNext) {
		t.Fatalf("finished/next = %v/%v, want %v/%v", got.finishedAt, got.nextRefreshAt, finishedAt, wantNext)
	}
}

func TestRefreshFallsBackToFeedTitleAndHost(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		parsedTitle string
		feedTitle   string
		want        string
	}{
		{name: "parsed title wins", parsedTitle: "Parsed", feedTitle: "Stored", want: "Parsed"},
		{name: "stored feed title", parsedTitle: "   ", feedTitle: "Stored", want: "Stored"},
		{name: "url host", parsedTitle: "", feedTitle: "", want: "example.com"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			feed := testRefreshFeed(t, "feed-1")
			feed.Title = tc.feedTitle

			fx := newRefreshFixture(feed)
			fx.parser.parsed = domain.ParsedFeed{Title: tc.parsedTitle}
			_, stop := fx.start(t)

			waitFor(t, func() bool { return fx.recordedCount() == 1 }, "feed refreshed")
			stop()

			succeeded := fx.feeds.succeededList()
			if len(succeeded) != 1 || succeeded[0].meta.Title != tc.want {
				t.Fatalf("succeeded = %+v, want one refresh titled %q", succeeded, tc.want)
			}
		})
	}
}

func TestRefreshRecordsExternalFailures(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		setup   func(fetcher *fakeFeedFetcher, parser *fakeFeedParser)
		summary string
	}{
		{
			name: "fetch failure is sanitized",
			setup: func(fetcher *fakeFeedFetcher, parser *fakeFeedParser) {
				fetcher.err = domain.NewError(domain.ErrFetchFeedError, errors.New("fetch failed for https://alice:secret@example.com/feed.xml"))
			},
			summary: "FetchFeedError: fetch failed for https://example.com/feed.xml",
		},
		{
			name: "parse failure",
			setup: func(fetcher *fakeFeedFetcher, parser *fakeFeedParser) {
				parser.err = domain.NewError(domain.ErrFeedParserError, errors.New("invalid feed"))
			},
			summary: "FeedParserError: invalid feed",
		},
		{
			name: "parser panic is contained as a parse failure",
			setup: func(fetcher *fakeFeedFetcher, parser *fakeFeedParser) {
				parser.panics = true
			},
			summary: "FeedParserError: feed parser panicked",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			finishedAt := refreshTestNow.Add(3 * time.Second)

			fx := newRefreshFixture(testRefreshFeed(t, "feed-1"))
			fx.cfg.Now = sequenceClock(refreshTestNow, finishedAt)
			tc.setup(fx.fetcher, fx.parser)

			_, stop := fx.start(t)

			waitFor(t, func() bool { return fx.recordedCount() == 1 }, "failure recorded")
			stop()

			claims := fx.feeds.claimList()
			failed := fx.feeds.failedList()

			if len(claims) != 1 || len(failed) != 1 {
				t.Fatalf("claims = %d, failed = %d, want 1 and 1", len(claims), len(failed))
			}

			want := failedRefresh{
				attemptID:     claims[0].attemptID,
				feedID:        "feed-1",
				summary:       tc.summary,
				finishedAt:    finishedAt,
				nextRefreshAt: finishedAt.Add(30 * time.Minute),
			}
			if failed[0] != want {
				t.Fatalf("FailRefresh = %+v, want %+v", failed[0], want)
			}

			if len(fx.feeds.succeededList()) != 0 || len(fx.feeds.releasedList()) != 0 {
				t.Fatal("external failure must not succeed or release the attempt")
			}
		})
	}
}

func TestRefreshExternalFailuresNeverFatal(t *testing.T) {
	t.Parallel()

	feed := testRefreshFeed(t, "feed-1")
	fx := newRefreshFixture()
	fx.fetcher.err = domain.NewError(domain.ErrFetchFeedError, errors.New("upstream 502"))

	queue, stop := fx.start(t)

	for i := range 10 {
		fx.feeds.makeDue(feed)
		queue.Wake()

		waitFor(t, func() bool { return len(fx.feeds.failedList()) == i+1 }, "failure recorded")
	}

	stop()

	if released := fx.feeds.releasedList(); len(released) != 0 {
		t.Fatalf("released = %v, want none for external failures", released)
	}
}

func TestRefreshDrainsMoreDueFeedsThanWorkers(t *testing.T) {
	t.Parallel()

	ids := []string{"a", "b", "c", "d", "e", "f"}
	feeds := make([]domain.Feed, 0, len(ids))

	for _, id := range ids {
		feeds = append(feeds, testRefreshFeed(t, id))
	}

	fx := newRefreshFixture(feeds...)
	fx.cfg.Concurrency = 2

	release := make(chan struct{})
	entered := make(chan struct{}, len(feeds))

	var (
		mu                sync.Mutex
		active, maxActive int
	)

	fx.fetcher.fetch = func(ctx context.Context, url domain.NormalizedURL) ([]byte, string, error) {
		mu.Lock()
		active++
		maxActive = max(maxActive, active)
		mu.Unlock()

		entered <- struct{}{}

		select {
		case <-release:
		case <-ctx.Done():
		}

		mu.Lock()
		active--
		mu.Unlock()

		return []byte("x"), url.Raw(), nil
	}

	_, stop := fx.start(t)

	// Start wakes the pool once; the second worker only claims because the
	// first claim signals it.
	for range 2 {
		select {
		case <-entered:
		case <-time.After(testWaitTimeout):
			t.Fatal("timed out waiting for two concurrent refreshes")
		}
	}

	close(release)
	waitFor(t, func() bool { return len(fx.feeds.succeededList()) == len(feeds) }, "all due feeds refreshed")
	stop()

	var got []string
	for _, refresh := range fx.feeds.succeededList() {
		got = append(got, refresh.feedID)
	}

	slices.Sort(got)

	if !slices.Equal(got, ids) {
		t.Fatalf("refreshed feeds = %v, want each of %v once", got, ids)
	}

	if maxActive != 2 {
		t.Fatalf("max concurrent refreshes = %d, want 2", maxActive)
	}
}

func TestWakeClaimsNewlyDueFeed(t *testing.T) {
	t.Parallel()

	feed := testRefreshFeed(t, "feed-1")
	fx := newRefreshFixture()
	queue, stop := fx.start(t)

	// The startup pass finds nothing and the tick is an hour away, so only Wake
	// can surface the feed.
	waitFor(t, func() bool { return fx.feeds.claimCallCount() >= 1 }, "startup claim pass")
	fx.feeds.makeDue(feed)
	queue.Wake()

	waitFor(t, func() bool { return len(fx.feeds.succeededList()) == 1 }, "woken refresh")
	stop()

	if claims := fx.feeds.claimList(); len(claims) != 1 || claims[0].feedID != feed.ID {
		t.Fatalf("claims = %+v, want one claim of %s", claims, feed.ID)
	}
}

func TestSchedulerTickClaimsNewlyDueFeed(t *testing.T) {
	t.Parallel()

	feed := testRefreshFeed(t, "feed-1")
	fx := newRefreshFixture()
	fx.cfg.PollInterval = 5 * time.Millisecond
	_, stop := fx.start(t)

	waitFor(t, func() bool { return fx.feeds.claimCallCount() >= 1 }, "startup claim pass")
	fx.feeds.makeDue(feed)

	waitFor(t, func() bool { return len(fx.feeds.succeededList()) == 1 }, "refresh on tick")
	stop()
}
