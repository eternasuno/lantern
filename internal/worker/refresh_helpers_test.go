package worker

import (
	"bytes"
	"context"
	"github.com/eternasuno/reader/internal/domain"
	"log/slog"
	"sync"
	"testing"
	"time"
)

var refreshTestNow = time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)

type refreshFixture struct {
	feeds   *fakeFeedRepository
	fetcher *fakeFeedFetcher
	parser  *fakeFeedParser
	fatals  fatalRecorder
	cfg     RefreshConfig
}

// newRefreshFixture wires fakes where the given feeds are due. The poll
// interval is an hour so wakes stay explicit; tests that need ticks shorten it.
func newRefreshFixture(due ...domain.Feed) *refreshFixture {
	fx := &refreshFixture{
		feeds:   newTestFeedRepository(due...),
		fetcher: &fakeFeedFetcher{body: []byte("x"), finalURL: "https://example.com/feed.xml"},
		parser:  &fakeFeedParser{},
	}

	fx.cfg = RefreshConfig{
		Feeds:        fx.feeds,
		Fetcher:      fx.fetcher,
		Parser:       fx.parser,
		PollInterval: time.Hour,
		Now:          func() time.Time { return refreshTestNow },
	}

	return fx
}

// start runs the queue until stop is called or the test ends; stop cancels the
// queue and waits for its goroutines.
func (fx *refreshFixture) start(t *testing.T) (queue *RefreshQueue, stop func()) {
	t.Helper()

	queue = newTestRefreshQueue(t, fx.cfg)
	queue.releaseBaseBackoff = time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	stop = func() {
		cancel()
		queue.Wait()
	}

	t.Cleanup(stop)
	queue.Start(ctx)

	return queue, stop
}

func testRefreshFeed(t *testing.T, id string) domain.Feed {
	t.Helper()

	return domain.Feed{ID: id, URL: testURL(t, "https://example.com/"+id+".xml")}
}

func (fx *refreshFixture) recordedCount() int {
	return len(fx.feeds.succeededList()) + len(fx.feeds.failedList())
}

// captureLogs routes the default logger into a buffer for the test and returns
// a reader of what was logged.
func captureLogs(t *testing.T) func() string {
	t.Helper()

	var (
		mu  sync.Mutex
		buf bytes.Buffer
	)

	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&lockedWriter{mu: &mu, buf: &buf}, nil)))
	t.Cleanup(func() {
		slog.SetDefault(prev)
	})

	return func() string {
		mu.Lock()
		defer mu.Unlock()

		return buf.String()
	}
}
