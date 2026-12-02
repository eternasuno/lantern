package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
)

type handlerTracker struct {
	mu      sync.Mutex
	closed  bool
	active  int
	drained chan struct{}
	handler http.Handler
}

var errHandlersStillRunning = errors.New("http handlers still running after shutdown timeout")

func (tracker *handlerTracker) finish() {
	tracker.mu.Lock()
	defer tracker.mu.Unlock()

	tracker.active--
	if tracker.closed && tracker.active == 0 {
		close(tracker.drained)
	}
}

func (tracker *handlerTracker) wait(ctx context.Context) error {
	select {
	case <-tracker.drained:
		return nil
	default:
	}

	select {
	case <-tracker.drained:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("%w: %w", errHandlersStillRunning, ctx.Err())
	}
}

func (tracker *handlerTracker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tracker.mu.Lock()
	if tracker.closed {
		tracker.mu.Unlock()
		http.Error(w, "server shutting down", http.StatusServiceUnavailable)

		return
	}

	tracker.active++
	tracker.mu.Unlock()
	defer tracker.finish()
	tracker.handler.ServeHTTP(w, r)
}

func (tracker *handlerTracker) closeAdmission() {
	tracker.mu.Lock()
	if !tracker.closed {
		tracker.closed = true
		if tracker.active == 0 {
			close(tracker.drained)
		}
	}

	tracker.mu.Unlock()
}
