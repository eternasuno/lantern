package worker

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

type claimedRefresh struct {
	attemptID string
	feedID    string
	now       time.Time
}

type succeededRefresh struct {
	attemptID     string
	feedID        string
	meta          domain.FeedSyncMeta
	entries       []domain.ParsedFeedEntry
	finishedAt    time.Time
	nextRefreshAt time.Time
}

type failedRefresh struct {
	attemptID     string
	feedID        string
	summary       string
	finishedAt    time.Time
	nextRefreshAt time.Time
}

type fakeFeedRepository struct {
	domain.FeedRepository

	mu  sync.Mutex
	due []domain.Feed

	claimErr   error
	succeedErr error
	failErr    error

	claimFinished chan struct{}
	recorded      chan struct{}
	claims        []claimedRefresh
	succeeded     []succeededRefresh
	failed        []failedRefresh
}

// newTestFeedRepository returns a repository where the given feeds are due.
func newTestFeedRepository(due ...domain.Feed) *fakeFeedRepository {
	return &fakeFeedRepository{
		due:      append([]domain.Feed(nil), due...),
		recorded: make(chan struct{}, max(1, len(due))),
	}
}

func (r *fakeFeedRepository) ClaimDueRefresh(ctx context.Context, attemptID string, now time.Time) (*domain.Feed, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.claimFinished != nil {
		defer signalRefreshEvent(ctx, r.claimFinished)
	}

	if r.claimErr != nil {
		return nil, r.claimErr
	}

	if len(r.due) == 0 {
		return nil, nil
	}

	feed := r.due[0]
	r.due = r.due[1:]
	r.claims = append(r.claims, claimedRefresh{attemptID: attemptID, feedID: feed.ID, now: now})

	return &feed, nil
}

func (r *fakeFeedRepository) SucceedRefresh(ctx context.Context, attemptID string, feedID string, meta domain.FeedSyncMeta, entries []domain.ParsedFeedEntry, finishedAt, nextRefreshAt time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.succeedErr != nil {
		return r.succeedErr
	}

	r.succeeded = append(r.succeeded, succeededRefresh{
		attemptID:     attemptID,
		feedID:        feedID,
		meta:          meta,
		entries:       append([]domain.ParsedFeedEntry(nil), entries...),
		finishedAt:    finishedAt,
		nextRefreshAt: nextRefreshAt,
	})
	signalRefreshEvent(ctx, r.recorded)

	return nil
}

func (r *fakeFeedRepository) FailRefresh(ctx context.Context, attemptID string, feedID string, errSummary string, finishedAt, nextRefreshAt time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.failErr != nil {
		return r.failErr
	}

	r.failed = append(r.failed, failedRefresh{
		attemptID:     attemptID,
		feedID:        feedID,
		summary:       errSummary,
		finishedAt:    finishedAt,
		nextRefreshAt: nextRefreshAt,
	})
	signalRefreshEvent(ctx, r.recorded)

	return nil
}

// makeDue marks a feed due, as RequestRefresh or an elapsed schedule would.
func (r *fakeFeedRepository) makeDue(feed domain.Feed) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.due = append(r.due, feed)
}

func signalRefreshEvent(ctx context.Context, event chan<- struct{}) {
	select {
	case event <- struct{}{}:
	case <-ctx.Done():
	}
}

func (r *fakeFeedRepository) claimList() []claimedRefresh {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]claimedRefresh(nil), r.claims...)
}

func (r *fakeFeedRepository) succeededList() []succeededRefresh {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]succeededRefresh(nil), r.succeeded...)
}

func (r *fakeFeedRepository) failedList() []failedRefresh {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]failedRefresh(nil), r.failed...)
}

type fakeFeedFetcher struct {
	mu       sync.Mutex
	calls    []string
	fetch    func(ctx context.Context, url domain.NormalizedURL) ([]byte, string, error)
	body     []byte
	finalURL string
	err      error
}

func (f *fakeFeedFetcher) FetchFeed(ctx context.Context, url domain.NormalizedURL) ([]byte, string, error) {
	f.mu.Lock()
	f.calls = append(f.calls, url.Raw())
	hook := f.fetch
	f.mu.Unlock()

	if hook != nil {
		return hook(ctx, url)
	}

	return f.body, f.finalURL, f.err
}

func (f *fakeFeedFetcher) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.calls)
}

type fakeFeedParser struct {
	parsed domain.ParsedFeed
	err    error
	panics bool
}

func (p *fakeFeedParser) ParseFeed(body []byte, baseURL string) (domain.ParsedFeed, error) {
	if p.panics {
		panic("hostile feed")
	}

	return p.parsed, p.err
}

func parsedEntry(t *testing.T, raw string, title string) domain.ParsedFeedEntry {
	t.Helper()

	return domain.ParsedFeedEntry{URL: ptrTo(testURL(t, raw)), Title: title}
}
