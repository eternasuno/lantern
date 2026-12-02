package httpserver

import (
	"context"
	"sync"

	"github.com/eternasuno/lantern/internal/domain"
)

// failingSavedPageRepo wraps a real repository for deliberate error injection.

type failingSavedPageRepo struct {
	domain.SavedPageRepository
	snapshotErr error
	batchErr    error
	createErr   error
	unreadErr   error
}

func (r *failingSavedPageRepo) Snapshot(ctx context.Context, params domain.SnapshotParams) ([]string, error) {
	if r.snapshotErr != nil {
		return nil, r.snapshotErr
	}

	return r.SavedPageRepository.Snapshot(ctx, params)
}

func (r *failingSavedPageRepo) GetByIDs(ctx context.Context, ids []string) ([]domain.SavedPage, error) {
	if r.batchErr != nil {
		return nil, r.batchErr
	}

	return r.SavedPageRepository.GetByIDs(ctx, ids)
}

func (r *failingSavedPageRepo) Create(ctx context.Context, page domain.SavedPage) (domain.SavedPage, error) {
	if r.createErr != nil {
		return domain.SavedPage{}, r.createErr
	}

	return r.SavedPageRepository.Create(ctx, page)
}

func (r *failingSavedPageRepo) UnreadCount(ctx context.Context, boundary string) (int, error) {
	if r.unreadErr != nil {
		return 0, r.unreadErr
	}

	return r.SavedPageRepository.UnreadCount(ctx, boundary)
}

// Adapter doubles used by the HTTP handlers for network, parsing, and worker observation.

type fakeFeedFetcher struct {
	mu       sync.Mutex
	body     []byte
	finalURL string
	err      error
	calls    int
	fetch    func(ctx context.Context, target domain.NormalizedURL) ([]byte, string, error)
}

func (f *fakeFeedFetcher) FetchFeed(ctx context.Context, target domain.NormalizedURL) ([]byte, string, error) {
	f.mu.Lock()
	f.calls++
	fetch := f.fetch
	body := f.body
	finalURL := f.finalURL
	err := f.err
	f.mu.Unlock()

	if fetch != nil {
		return fetch(ctx, target)
	}

	if err != nil {
		return nil, "", err
	}

	return body, finalURL, nil
}

// beforeExtract models the fetch phase (blocking, cancellation) that precedes the article result.
type fakeWebpageExtractor struct {
	mu            sync.Mutex
	article       domain.ExtractedArticle
	err           error
	calls         int
	lastURL       string
	beforeExtract func(ctx context.Context, target domain.NormalizedURL) error
}

func (f *fakeWebpageExtractor) ExtractWebpage(ctx context.Context, target domain.NormalizedURL) (domain.ExtractedArticle, error) {
	f.mu.Lock()
	f.calls++
	f.lastURL = target.Raw()
	beforeExtract := f.beforeExtract
	article := f.article
	err := f.err
	f.mu.Unlock()

	if beforeExtract != nil {
		if hookErr := beforeExtract(ctx, target); hookErr != nil {
			return domain.ExtractedArticle{}, hookErr
		}
	}

	if err != nil {
		return domain.ExtractedArticle{}, err
	}

	return article, nil
}

type fakeFeedParser struct {
	parsed domain.ParsedFeed
	err    error
}

func (f *fakeFeedParser) ParseFeed(body []byte, baseURL string) (domain.ParsedFeed, error) {
	if f.err != nil {
		return domain.ParsedFeed{}, f.err
	}

	return f.parsed, nil
}

type fakeRefresher struct {
	mu    sync.Mutex
	wakes int
}

func (f *fakeRefresher) Wake() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.wakes++
}

func (f *fakeRefresher) wakeCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.wakes
}

type fakeKindleDispatcher struct {
	running bool
	record  domain.KindleSendRecord
	err     error
	calls   int
}

func (f *fakeKindleDispatcher) IsRunning() bool {
	return f.running
}

func (f *fakeKindleDispatcher) EnqueueManual(ctx context.Context) (domain.KindleSendRecord, error) {
	f.calls++
	if f.err != nil {
		return domain.KindleSendRecord{}, f.err
	}

	return f.record, nil
}
