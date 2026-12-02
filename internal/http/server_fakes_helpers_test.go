package httpserver

import (
	"context"
	"sync"

	"github.com/eternasuno/lantern/internal/domain"
)

// failingSavedPageRepo wraps a real repository for deliberate error injection.

type failingSavedPageRepo struct {
	domain.SavedPageRepository
	err error
}

func (r *failingSavedPageRepo) Snapshot(context.Context, domain.SnapshotParams) ([]string, error) {
	return nil, r.err
}

func (r *failingSavedPageRepo) GetByIDs(context.Context, []string) ([]domain.SavedPage, error) {
	return nil, r.err
}

func (r *failingSavedPageRepo) Create(context.Context, domain.SavedPage) (domain.SavedPage, error) {
	return domain.SavedPage{}, r.err
}

func (r *failingSavedPageRepo) UnreadCount(context.Context, string) (int, error) {
	return 0, r.err
}

// Adapter doubles used by the HTTP handlers for network, parsing, and worker observation.

type fakeFeedFetcher struct {
	body     []byte
	finalURL string
	err      error
}

func (f *fakeFeedFetcher) FetchFeed(context.Context, domain.NormalizedURL) ([]byte, string, error) {
	if f.err != nil {
		return nil, "", f.err
	}

	return f.body, f.finalURL, nil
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
	record domain.KindleSendRecord
	err    error
	calls  int
}

func (f *fakeKindleDispatcher) IsRunning() bool {
	return false
}

func (f *fakeKindleDispatcher) EnqueueManual(ctx context.Context) (domain.KindleSendRecord, error) {
	f.calls++
	if f.err != nil {
		return domain.KindleSendRecord{}, f.err
	}

	return f.record, nil
}
