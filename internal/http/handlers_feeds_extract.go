package httpserver

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

func (s *server) handleFeedItemExtract(w http.ResponseWriter, r *http.Request) {
	item, err := s.cfg.FeedItems.GetByID(r.Context(), r.PathValue("id"))
	if err == nil && item == nil {
		err = domain.NewError(domain.ErrFeedItemNotFound, nil)
	}

	if err != nil {
		writeError(w, err)

		return
	}

	extracted := *item
	if item.ExtractedContent == nil {
		updated, err := s.extracts.do(r.Context(), item.ID, func(ctx context.Context) (*domain.FeedItem, error) {
			return s.extractFeedItem(ctx, item.ID)
		})
		if err != nil {
			writeError(w, err)

			return
		}

		extracted = *updated
	}

	converted := toFeedItemJSON(extracted)

	writeJSON(w, http.StatusOK, itemResponse[feedItemJSON]{Item: &converted})
}

func (s *server) extractFeedItem(ctx context.Context, itemID string) (*domain.FeedItem, error) {
	latest, err := s.cfg.FeedItems.GetByID(ctx, itemID)
	if err != nil {
		return nil, err
	}

	if latest == nil {
		return nil, domain.NewError(domain.ErrFeedItemNotFound, nil)
	}

	if latest.ExtractedContent != nil {
		return latest, nil
	}

	article, err := s.cfg.WebpageExtractor.ExtractWebpage(ctx, latest.URL)
	if err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	updated, _, err := s.cfg.FeedItems.SaveExtractedContentIfEmpty(ctx, latest.ID, article.Content)
	if err != nil {
		return nil, err
	}

	return updated, nil
}

type extractCall struct {
	done    chan struct{}
	cancel  context.CancelFunc
	waiters int
	item    *domain.FeedItem
	err     error
}

type extractGroup struct {
	mu         sync.Mutex
	closed     bool
	active     int
	drained    chan struct{}
	calls      map[string]*extractCall
	inflight   map[*extractCall]struct{}
	sem        slotSemaphore
	timeout    time.Duration
	beforeJoin func(key string)
}

func newExtractGroup(sem slotSemaphore, timeout time.Duration) *extractGroup {
	return &extractGroup{
		calls:    make(map[string]*extractCall),
		inflight: make(map[*extractCall]struct{}),
		sem:      sem,
		timeout:  timeout,
	}
}

func (g *extractGroup) do(ctx context.Context, key string, fn func(context.Context) (*domain.FeedItem, error)) (*domain.FeedItem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if g.beforeJoin != nil {
		g.beforeJoin(key)
	}

	call, err := g.joinOrStart(ctx, key, fn)
	if err != nil {
		return nil, err
	}

	select {
	case <-call.done:
		return call.item, call.err
	case <-ctx.Done():
		g.abandon(key, call)

		return nil, ctx.Err()
	}
}

func (g *extractGroup) joinOrStart(ctx context.Context, key string, fn func(context.Context) (*domain.FeedItem, error)) (*extractCall, error) {
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()

		return nil, domain.NewError(domain.ErrTooManyRequests, nil)
	}

	if call, ok := g.calls[key]; ok {
		call.waiters++
		g.mu.Unlock()

		return call, nil
	}

	if !g.sem.tryAcquire() {
		g.mu.Unlock()

		return nil, domain.NewError(domain.ErrTooManyRequests, nil)
	}

	callCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), g.timeout)
	call := &extractCall{done: make(chan struct{}), cancel: cancel, waiters: 1}
	g.calls[key] = call
	g.inflight[call] = struct{}{}
	g.active++
	g.mu.Unlock()

	go g.run(callCtx, key, call, fn)

	return call, nil
}

func (g *extractGroup) run(callCtx context.Context, key string, call *extractCall, fn func(context.Context) (*domain.FeedItem, error)) {
	item, err := runContained(callCtx, fn)
	call.cancel()
	g.sem.release()

	g.mu.Lock()
	call.item = item
	call.err = err
	delete(g.inflight, call)
	if g.calls[key] == call {
		delete(g.calls, key)
	}

	close(call.done)

	g.active--
	if g.closed && g.active == 0 {
		close(g.drained)
	}

	g.mu.Unlock()
}

func runContained(ctx context.Context, fn func(context.Context) (*domain.FeedItem, error)) (item *domain.FeedItem, err error) {
	defer func() {
		if recover() != nil {
			item, err = nil, errors.New("feed item extraction panicked")
		}
	}()

	return fn(ctx)
}

func (g *extractGroup) abandon(key string, call *extractCall) {
	g.mu.Lock()
	call.waiters--
	shouldCancel := call.waiters == 0
	if shouldCancel && g.calls[key] == call {
		delete(g.calls, key)
	}

	g.mu.Unlock()

	if shouldCancel {
		call.cancel()
	}
}

func (g *extractGroup) closeAndDrained() <-chan struct{} {
	g.mu.Lock()
	if !g.closed {
		g.closed = true
		g.drained = make(chan struct{})
		if g.active == 0 {
			close(g.drained)
		}
	}

	drained := g.drained
	g.mu.Unlock()

	return drained
}

func (g *extractGroup) cancelInflight() {
	g.mu.Lock()
	for call := range g.inflight {
		call.cancel()
	}
	g.mu.Unlock()
}
