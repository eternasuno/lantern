package worker

import (
	"bytes"
	"context"
	"github.com/eternasuno/lantern/internal/domain"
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
	ticks   chan time.Time
	fatals  fatalRecorder
	cfg     RefreshConfig
}

// newRefreshFixture wires fakes where the given feeds are due.
func newRefreshFixture(due ...domain.Feed) *refreshFixture {
	fx := &refreshFixture{
		feeds:   newTestFeedRepository(due...),
		fetcher: &fakeFeedFetcher{body: []byte("x"), finalURL: "https://example.com/feed.xml"},
		parser:  &fakeFeedParser{},
		ticks:   make(chan time.Time),
		fatals:  fatalRecorder{first: make(chan struct{})},
	}

	fx.cfg = RefreshConfig{
		Feeds:   fx.feeds,
		Fetcher: fx.fetcher,
		Parser:  fx.parser,
		Now:     func() time.Time { return refreshTestNow },
	}

	return fx
}

// start runs the queue until stop is called or the test ends; stop cancels the
// queue and waits for its goroutines.
func (fx *refreshFixture) start(t *testing.T) (queue *RefreshQueue, stop func()) {
	t.Helper()

	queue = newTestRefreshQueue(t, fx.cfg)
	queue.startTicker = func(time.Duration) (<-chan time.Time, func()) { return fx.ticks, func() {} }
	queue.waitBackoff = skipBackoff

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

// captureLogs records logs and signals after the first message containing needle.
func captureLogs(t *testing.T, needle string) (func() string, <-chan struct{}) {
	t.Helper()

	var (
		mu  sync.Mutex
		buf bytes.Buffer
	)

	matched := make(chan struct{})
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&lockedWriter{mu: &mu, buf: &buf, needle: needle, matched: matched}, nil)))
	t.Cleanup(func() {
		slog.SetDefault(prev)
	})

	return func() string {
		mu.Lock()
		defer mu.Unlock()

		return buf.String()
	}, matched
}
