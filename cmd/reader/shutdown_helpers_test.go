package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"
)

type noopExtractionHandler struct {
	http.Handler
}

func (noopExtractionHandler) WaitExtractions(context.Context) error {
	return nil
}

type extractionWaitHandler struct {
	entered chan struct{}
	release chan struct{}
}

func (h *extractionWaitHandler) ServeHTTP(http.ResponseWriter, *http.Request) {}

func (h *extractionWaitHandler) WaitExtractions(ctx context.Context) error {
	close(h.entered)
	select {
	case <-h.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type blockedShutdownHandler struct {
	handlerStarted chan struct{}
	releaseHandler chan struct{}
	handlerDone    chan struct{}
	extractEntered chan struct{}
	releaseExtract chan struct{}
}

func (h *blockedShutdownHandler) ServeHTTP(http.ResponseWriter, *http.Request) {
	defer close(h.handlerDone)
	close(h.handlerStarted)
	<-h.releaseHandler
}

func (h *blockedShutdownHandler) WaitExtractions(ctx context.Context) error {
	close(h.extractEntered)
	select {
	case <-h.releaseExtract:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("blocked extractions: %w", ctx.Err())
	}
}

func startShutdownTestRequest(t *testing.T, addr string, started <-chan struct{}) {
	t.Helper()

	reqCtx, cancelReq := context.WithCancel(context.Background())
	t.Cleanup(cancelReq)

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "http://"+addr+"/", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}

	go func() {
		resp, err := (&http.Client{}).Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
	}()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not start")
	}
}

func waitForChannelCleanup(t *testing.T, started <-chan struct{}, done <-chan struct{}, name string) {
	t.Helper()

	select {
	case <-started:
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Errorf("blocked %s did not exit after release", name)
		}
	default:
	}
}

func assertAllStageErrors(t *testing.T, err error, extractEntered <-chan struct{}, workerStarted <-chan struct{}) {
	t.Helper()

	for _, target := range []error{errHandlersStillRunning, errShutdownDeadline, context.DeadlineExceeded} {
		if !errors.Is(err, target) {
			t.Fatalf("shutdown error = %v, want errors.Is(_, %v)", err, target)
		}
	}

	select {
	case <-extractEntered:
	default:
		t.Fatal("WaitExtractions was not entered")
	}

	select {
	case <-workerStarted:
	default:
		t.Fatal("stopWorkers was not started")
	}
}
