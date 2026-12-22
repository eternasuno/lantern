package worker

import (
	"context"
	"errors"
	"github.com/eternasuno/lantern/internal/domain"
	"reflect"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestRefreshSyncsDueFeed(t *testing.T) {
	t.Parallel()

	finishedAt := refreshTestNow.Add(7 * time.Second)
	feed := testRefreshFeed(t, "feed-1")
	feed.Title = "Old Title"

	stored := domain.FeedValidators{ETag: new(`"old"`), LastModified: new("Fri, 13 Mar 2026 08:00:00 GMT")}
	fresh := domain.FeedValidators{ETag: new(`"new"`), LastModified: new("Sat, 14 Mar 2026 08:00:00 GMT")}
	fx := newRefreshFixture(feed)
	fx.feeds.due[0].Validators = stored
	fx.fetcher.fetched.Validators = fresh
	fx.cfg.Now = sequenceClock(refreshTestNow, finishedAt)
	entries := []domain.ParsedFeedEntry{
		parsedEntry(t, "https://example.com/one", "One"),
		parsedEntry(t, "https://example.com/two", "Two"),
	}
	fx.parser.parsed = domain.ParsedFeed{
		Title:   "Fresh Title",
		SiteURL: new("https://example.com/"),
		IconURL: new("https://example.com/icon.png"),
		Entries: slices.Clone(entries),
	}

	_, stop := fx.start(t)

	<-fx.feeds.recorded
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

	if got := fx.fetcher.validators; !reflect.DeepEqual(got, []domain.FeedValidators{stored}) {
		t.Fatalf("request validators = %+v, want [%+v]", got, stored)
	}

	assertSucceededRefresh(t, succeeded[0], claims[0].attemptID, finishedAt, entries, fresh)

	if failed := fx.feeds.failedList(); len(failed) != 0 {
		t.Fatalf("failed = %v, want none", failed)
	}
}

func assertSucceededRefresh(t *testing.T, got succeededRefresh, attemptID string, finishedAt time.Time, entries []domain.ParsedFeedEntry, fresh domain.FeedValidators) {
	t.Helper()

	if got.attemptID != attemptID || got.feedID != "feed-1" {
		t.Fatalf("succeeded attempt/feed = %q/%q, want %q/feed-1", got.attemptID, got.feedID, attemptID)
	}

	wantMeta := domain.FeedSyncMeta{
		Title:      "Fresh Title",
		SiteURL:    new("https://example.com/"),
		IconURL:    new("https://example.com/icon.png"),
		Validators: fresh,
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

func TestRefreshNotModifiedSkipsParsing(t *testing.T) {
	t.Parallel()

	finishedAt := refreshTestNow.Add(7 * time.Second)
	feed := testRefreshFeed(t, "feed-1")
	feed.FailureCount = 3
	fx := newRefreshFixture(feed)
	fx.cfg.Now = sequenceClock(refreshTestNow, finishedAt)
	fx.feeds.due[0].Validators.ETag = new(`"old"`)
	fx.fetcher.fetched = domain.FetchedFeed{NotModified: true}
	fx.parser.panics = true

	_, stop := fx.start(t)
	<-fx.feeds.recorded
	stop()

	claims := fx.feeds.claimList()
	if len(claims) != 1 || fx.recordedCount() != 1 {
		t.Fatalf("claims = %d, outcomes = %d, want one each", len(claims), fx.recordedCount())
	}

	want := unchangedRefresh{
		attemptID:     claims[0].attemptID,
		feedID:        feed.ID,
		finishedAt:    finishedAt,
		nextRefreshAt: finishedAt.Add(30 * time.Minute),
	}
	if got := fx.feeds.unchangedList(); !slices.Equal(got, []unchangedRefresh{want}) {
		t.Fatalf("SucceedUnchangedRefresh = %+v, want [%+v]", got, want)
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

			<-fx.feeds.recorded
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

			<-fx.feeds.recorded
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

			if len(fx.feeds.succeededList()) != 0 {
				t.Fatal("external failure must not succeed the attempt")
			}
		})
	}
}

func TestRefreshFailureBackoff(t *testing.T) {
	t.Parallel()

	finishedAt := refreshTestNow.Add(7 * time.Second)
	cases := []struct {
		name         string
		failureCount int
		parseFailure bool
		retryAfter   time.Duration
		wantDelay    time.Duration
	}{
		{name: "first failure", wantDelay: 30 * time.Minute},
		{name: "second failure", failureCount: 1, wantDelay: time.Hour},
		{name: "third failure", failureCount: 2, wantDelay: 2 * time.Hour},
		{name: "fourth failure", failureCount: 3, wantDelay: 4 * time.Hour},
		{name: "capped", failureCount: 50, wantDelay: 4 * time.Hour},
		{name: "parse failure", failureCount: 2, parseFailure: true, wantDelay: 2 * time.Hour},
		{name: "later retry", failureCount: 2, retryAfter: 5 * time.Hour, wantDelay: 5 * time.Hour},
		{name: "earlier retry", failureCount: 2, retryAfter: time.Hour, wantDelay: 2 * time.Hour},
		{name: "past retry", failureCount: 2, retryAfter: -time.Hour, wantDelay: 2 * time.Hour},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			feed := testRefreshFeed(t, "feed-1")
			feed.FailureCount = tc.failureCount
			fx := newRefreshFixture(feed)
			fx.cfg.Now = sequenceClock(refreshTestNow, finishedAt)
			wantSummary := "FetchFeedError: upstream 503"
			if tc.parseFailure {
				fx.parser.err = domain.NewError(domain.ErrFeedParserError, errors.New("invalid feed"))
				wantSummary = "FeedParserError: invalid feed"
			} else {
				cause := errors.New("upstream 503")
				if tc.retryAfter != 0 {
					cause = &domain.RetryAfterError{RetryAt: finishedAt.Add(tc.retryAfter), Cause: cause}
				}

				fx.fetcher.err = domain.NewError(domain.ErrFetchFeedError, cause)
			}

			_, stop := fx.start(t)
			<-fx.feeds.recorded
			stop()

			failed := fx.feeds.failedList()
			if len(failed) != 1 {
				t.Fatalf("FailRefresh calls = %d, want 1", len(failed))
			}

			wantNext := finishedAt.Add(tc.wantDelay)
			if got := failed[0]; !got.nextRefreshAt.Equal(wantNext) || got.summary != wantSummary {
				t.Fatalf("next/summary = %v/%q, want %v/%q", got.nextRefreshAt, got.summary, wantNext, wantSummary)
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

		<-fx.feeds.recorded
		if got := len(fx.feeds.failedList()); got != i+1 {
			t.Fatalf("recorded failures = %d, want %d", got, i+1)
		}
	}

	stop()
}

func TestRefreshDrainsMoreDueFeedsThanWorkers(t *testing.T) {
	t.Parallel()

	ids := []string{"a", "b", "c", "d", "e", "f"}
	feeds := make([]domain.Feed, 0, len(ids))

	for _, id := range ids {
		feeds = append(feeds, testRefreshFeed(t, id))
	}

	fx := newRefreshFixture(feeds...)
	fx.concurrency = 2

	release := make(chan struct{})
	entered := make(chan struct{}, len(feeds))

	var (
		mu                sync.Mutex
		active, maxActive int
	)

	fx.fetcher.fetch = func(ctx context.Context, url domain.NormalizedURL, validators domain.FeedValidators) (domain.FetchedFeed, error) {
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

		return domain.FetchedFeed{Body: []byte("x"), FinalURL: url.Raw()}, nil
	}

	_, stop := fx.start(t)

	// Start wakes the pool once; the second worker only claims because the
	// first claim signals it.
	for range 2 {
		<-entered
	}

	close(release)
	for range feeds {
		<-fx.feeds.recorded
	}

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
	fx.feeds.claimFinished = make(chan struct{}, 1)
	queue, stop := fx.start(t)

	// The startup pass finds nothing and only Wake can surface the feed.
	<-fx.feeds.claimFinished
	fx.feeds.makeDue(feed)
	queue.Wake()

	<-fx.feeds.recorded
	stop()

	if claims := fx.feeds.claimList(); len(claims) != 1 || claims[0].feedID != feed.ID {
		t.Fatalf("claims = %+v, want one claim of %s", claims, feed.ID)
	}
}

func TestSchedulerTickClaimsNewlyDueFeed(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		feed := testRefreshFeed(t, "feed-1")
		fx := newRefreshFixture()
		fx.start(t)

		synctest.Wait()
		fx.feeds.makeDue(feed)
		time.Sleep(time.Minute - time.Nanosecond)
		synctest.Wait()
		if got := len(fx.feeds.claimList()); got != 0 {
			t.Fatalf("claims before one minute = %d, want 0", got)
		}

		time.Sleep(time.Nanosecond)
		synctest.Wait()
		if got := len(fx.feeds.succeededList()); got != 1 {
			t.Fatalf("successful refreshes = %d, want 1 at one minute", got)
		}
	})
}
