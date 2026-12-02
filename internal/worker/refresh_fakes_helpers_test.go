package worker

import (
	"context"
	"github.com/eternasuno/lantern/internal/domain"
	"sync"
	"testing"
	"time"
)

// errorScript yields the scripted error for each successive call and then
// repeats after; a nil entry means that call succeeds.
type errorScript struct {
	steps []error
	after error
	calls int
}

func (s *errorScript) next() error {
	s.calls++

	if len(s.steps) == 0 {
		return s.after
	}

	err := s.steps[0]
	s.steps = s.steps[1:]

	return err
}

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

type releasedRefresh struct {
	attemptID string
	feedID    string
}

// fakeFeedRepository models the refresh queue: due feeds are claimed one at a
// time, a claimed feed is running until it is succeeded, failed, or released,
// and a released feed is due again. A failed write leaves the attempt running.
type fakeFeedRepository struct {
	mu      sync.Mutex
	due     []domain.Feed
	running map[string]domain.Feed

	claimScript   errorScript
	succeedScript errorScript
	failScript    errorScript
	releaseScript errorScript

	claimFinished   chan struct{}
	recorded        chan struct{}
	releaseFinished chan struct{}
	claims          []claimedRefresh
	succeeded       []succeededRefresh
	failed          []failedRefresh
	released        []releasedRefresh
}

// newTestFeedRepository returns a repository where the given feeds are due.
func newTestFeedRepository(due ...domain.Feed) *fakeFeedRepository {
	return &fakeFeedRepository{
		due:      append([]domain.Feed(nil), due...),
		running:  make(map[string]domain.Feed),
		recorded: make(chan struct{}, max(1, len(due))),
	}
}

func (r *fakeFeedRepository) List(ctx context.Context) ([]domain.Feed, error) {
	return nil, nil
}

func (r *fakeFeedRepository) GetByID(ctx context.Context, id string) (*domain.Feed, error) {
	return nil, nil
}

func (r *fakeFeedRepository) Create(ctx context.Context, feed domain.Feed, now time.Time) (domain.Feed, error) {
	return feed, nil
}

func (r *fakeFeedRepository) Delete(ctx context.Context, id string) error {
	return nil
}

func (r *fakeFeedRepository) UpdateReaderMode(ctx context.Context, id string, mode domain.ReaderMode) error {
	return nil
}

func (r *fakeFeedRepository) UpdateOrder(ctx context.Context, id string, order domain.SortOrder) error {
	return nil
}

func (r *fakeFeedRepository) MoveToFolder(ctx context.Context, id string, folderID *string) error {
	return nil
}

func (r *fakeFeedRepository) RequestRefresh(ctx context.Context, feedID string, now time.Time) error {
	return nil
}

func (r *fakeFeedRepository) RecoverRunningRefreshes(ctx context.Context, now time.Time) error {
	return nil
}

func (r *fakeFeedRepository) ClaimDueRefresh(ctx context.Context, attemptID string, now time.Time) (*domain.Feed, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.claimFinished != nil {
		defer signalRefreshEvent(ctx, r.claimFinished)
	}

	if err := r.claimScript.next(); err != nil {
		return nil, err
	}

	if len(r.due) == 0 {
		return nil, nil
	}

	feed := r.due[0]
	r.due = r.due[1:]
	r.running[attemptID] = feed
	r.claims = append(r.claims, claimedRefresh{attemptID: attemptID, feedID: feed.ID, now: now})

	return &feed, nil
}

func (r *fakeFeedRepository) SucceedRefresh(ctx context.Context, attemptID string, feedID string, meta domain.FeedSyncMeta, entries []domain.ParsedFeedEntry, finishedAt, nextRefreshAt time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.succeedScript.next(); err != nil {
		return err
	}

	delete(r.running, attemptID)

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

	if err := r.failScript.next(); err != nil {
		return err
	}

	delete(r.running, attemptID)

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

func (r *fakeFeedRepository) ReleaseRefresh(ctx context.Context, attemptID string, feedID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.releaseScript.next(); err != nil {
		return err
	}

	feed, ok := r.running[attemptID]
	if ok {
		delete(r.running, attemptID)
		r.due = append([]domain.Feed{feed}, r.due...)
	}

	r.released = append(r.released, releasedRefresh{attemptID: attemptID, feedID: feedID})
	if r.releaseFinished != nil {
		signalRefreshEvent(ctx, r.releaseFinished)
	}

	return nil
}

func (r *fakeFeedRepository) ImportOPML(ctx context.Context, doc domain.OPMLDocument, now time.Time) (domain.OPMLImportResult, error) {
	return domain.OPMLImportResult{}, nil
}

func (r *fakeFeedRepository) ExportOPML(ctx context.Context) ([]domain.OPMLExportFolder, []domain.Feed, error) {
	return nil, nil, nil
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

func (r *fakeFeedRepository) releasedList() []releasedRefresh {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]releasedRefresh(nil), r.released...)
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
	mu     sync.Mutex
	parsed domain.ParsedFeed
	err    error
	panics bool
	calls  int
}

func (p *fakeFeedParser) ParseFeed(body []byte, baseURL string) (domain.ParsedFeed, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.calls++

	if p.panics {
		panic("hostile feed")
	}

	return p.parsed, p.err
}
func parsedEntry(t *testing.T, raw string, title string) domain.ParsedFeedEntry {
	t.Helper()

	return domain.ParsedFeedEntry{URL: testURL(t, raw), Title: title}
}
