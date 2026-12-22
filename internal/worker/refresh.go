package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

const (
	defaultRefreshConcurrency = 5
	refreshInterval           = 30 * time.Minute
	maxBackoffDoublings       = 3
	refreshPollInterval       = time.Minute
)

type RefreshConfig struct {
	Feeds   domain.FeedRepository
	Fetcher domain.FeedFetcher
	Parser  domain.FeedParser
	Now     domain.Clock
	OnFatal func(error)
}

// RefreshQueue refreshes due feeds through a bounded worker pool. The database
// is the queue: each worker claims one due feed at a time, so no in-memory
// queue or dedupe state exists.
type RefreshQueue struct {
	feeds       domain.FeedRepository
	fetcher     domain.FeedFetcher
	parser      domain.FeedParser
	concurrency int
	now         domain.Clock
	onFatal     func(error)

	wake chan struct{}
	wg   sync.WaitGroup
}

func NewRefreshQueue(cfg RefreshConfig) *RefreshQueue {
	return &RefreshQueue{
		feeds:       cfg.Feeds,
		fetcher:     cfg.Fetcher,
		parser:      cfg.Parser,
		concurrency: defaultRefreshConcurrency,
		now:         cfg.Now,
		onFatal:     cfg.OnFatal,
		wake:        make(chan struct{}, 1),
	}
}

// Wake asks an idle worker to look for due feeds. It never blocks, and wakes
// that arrive while a signal is already pending coalesce into it.
func (q *RefreshQueue) Wake() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// Start launches the worker pool and the scheduler tick, and wakes the pool once
// so overdue feeds refresh immediately.
func (q *RefreshQueue) Start(ctx context.Context) {
	for range q.concurrency {
		q.wg.Go(func() {
			q.work(ctx)
		})
	}

	q.wg.Go(func() {
		tickLoop(ctx, refreshPollInterval, func(context.Context) { q.Wake() })
	})

	q.Wake()
}

// Wait blocks until all workers and the scheduler started by Start have exited.
func (q *RefreshQueue) Wait() {
	q.wg.Wait()
}

func (q *RefreshQueue) work(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-q.wake:
			if !q.drain(ctx) {
				return
			}
		}
	}
}

// drain reports whether the worker should wait for more work.
func (q *RefreshQueue) drain(ctx context.Context) bool {
	for ctx.Err() == nil {
		attemptID := domain.NewID()

		claimed, err := q.feeds.ClaimDueRefresh(ctx, attemptID, q.now().UTC())
		if err != nil {
			if ctx.Err() == nil {
				q.recordDBFailure("claim due feed refresh failed", err)
			}

			return false
		}

		if claimed == nil {
			return true
		}

		q.Wake()

		if !q.refresh(ctx, attemptID, *claimed) {
			return false
		}
	}

	return false
}

// refresh reports whether the attempt was recorded. Startup recovery marks
// attempts left running by a shutdown or database error as interrupted.
func (q *RefreshQueue) refresh(ctx context.Context, attemptID string, claimed domain.ClaimedFeedRefresh) bool {
	feed := claimed.Feed
	fetched, err := q.fetcher.FetchFeed(ctx, feed.URL, claimed.Validators)

	var parsed domain.ParsedFeed
	if err == nil && !fetched.NotModified {
		parsed, err = q.parseFeed(fetched.Body, fetched.FinalURL)
	}

	if ctx.Err() != nil {
		return false
	}

	finishedAt := q.now().UTC()
	nextRefreshAt := finishedAt.Add(refreshInterval)

	switch {
	case err != nil:
		err = q.failRefresh(ctx, attemptID, feed, err, finishedAt)
	case fetched.NotModified:
		err = q.feeds.SucceedUnchangedRefresh(ctx, attemptID, feed.ID, finishedAt, nextRefreshAt)
	default:
		meta := domain.FeedSyncMeta{
			Title:      resolveFeedTitle(parsed.Title, feed),
			SiteURL:    parsed.SiteURL,
			IconURL:    parsed.IconURL,
			Validators: fetched.Validators,
		}

		// The repository plans item changes using the retention in its write transaction.
		err = q.feeds.SucceedRefresh(ctx, attemptID, feed.ID, meta, parsed.Entries, finishedAt, nextRefreshAt)
	}

	if err == nil {
		return true
	}

	if ctx.Err() == nil {
		q.recordDBFailure("feed refresh failed", err, "feed_id", feed.ID)
	}

	return false
}

// failRefresh backs off by the feed's consecutive failures, or longer when the server asked for it.
func (q *RefreshQueue) failRefresh(ctx context.Context, attemptID string, feed domain.Feed, cause error, finishedAt time.Time) error {
	logFailure(slog.LevelWarn, "feed refresh failed", cause, "feed_id", feed.ID)

	nextRefreshAt := finishedAt.Add(refreshInterval << min(feed.FailureCount, maxBackoffDoublings))
	if retry, ok := errors.AsType[*domain.RetryAfterError](cause); ok && retry.RetryAt.After(nextRefreshAt) {
		nextRefreshAt = retry.RetryAt
	}

	return q.feeds.FailRefresh(ctx, attemptID, feed.ID, domain.SanitizeErrorText(cause.Error()), finishedAt, nextRefreshAt)
}

// parseFeed turns a parser panic on untrusted feed bytes into an external
// FeedParserError so one hostile feed cannot crash-loop the process.
func (q *RefreshQueue) parseFeed(body []byte, finalURL string) (parsed domain.ParsedFeed, err error) {
	defer func() {
		if recover() != nil {
			parsed, err = domain.ParsedFeed{}, domain.NewError(domain.ErrFeedParserError, errors.New("feed parser panicked"))
		}
	}()

	return q.parser.ParseFeed(body, finalURL)
}

func resolveFeedTitle(parsedTitle string, feed domain.Feed) string {
	if title := strings.TrimSpace(parsedTitle); title != "" {
		return title
	}

	if title := strings.TrimSpace(feed.Title); title != "" {
		return title
	}

	return feed.URL.Host()
}

func (q *RefreshQueue) recordDBFailure(msg string, err error, attrs ...any) {
	logFailure(slog.LevelError, msg, err, attrs...)
	q.onFatal(fmt.Errorf("%s: %w", msg, sanitizedError{cause: err}))
}
