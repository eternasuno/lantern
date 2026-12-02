package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"
)

func TestServeUntilExitDrainsAndStopsWorkers(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started, release, finished, stopped := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(release) })
	handler := noopExtractionHandler{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		w.WriteHeader(http.StatusOK)
		close(finished)
	})}
	done := make(chan error, 1)
	go func() {
		done <- serveUntilExit(ctx, listener, handler, func() {
			select {
			case <-finished:
			default:
				t.Error("workers stopped before handler completed")
			}
			close(stopped)
		}, shutdownTimeout)
	}()
	responses := make(chan error, 1)
	go func() {
		resp, err := http.Get("http://" + listener.Addr().String() + "/")
		if err == nil {
			if resp.StatusCode != http.StatusOK {
				err = errors.New("unexpected response status")
			}
			_ = resp.Body.Close()
		}
		responses <- err
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not start")
	}
	cancel()
	select {
	case <-stopped:
		t.Fatal("workers stopped while handler was blocked")
	case <-done:
		t.Fatal("server returned while handler was blocked")
	default:
	}
	releaseOnce.Do(func() { close(release) })
	select {
	case err := <-responses:
		if err != nil {
			t.Fatalf("request: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("request did not finish")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serveUntilExit: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not stop")
	}
	select {
	case <-finished:
	default:
		t.Fatal("handler did not finish")
	}
	select {
	case <-stopped:
	default:
		t.Fatal("workers did not stop")
	}
}

func TestServeUntilExitWaitsForExtractionsBeforeWorkers(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	handler := &extractionWaitHandler{entered: make(chan struct{}), release: make(chan struct{})}
	stopped := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- serveUntilExit(ctx, listener, handler, func() { close(stopped) }, shutdownTimeout)
	}()
	cancel()
	<-handler.entered
	select {
	case <-stopped:
		t.Fatal("workers stopped before extractions finished")
	default:
	}

	close(handler.release)
	if err := <-done; err != nil {
		t.Fatalf("serveUntilExit: %v", err)
	}

	select {
	case <-stopped:
	default:
		t.Fatal("workers did not stop")
	}
}

func TestServeUntilExitWaitsForForcedHandler(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	started := make(chan struct{})
	canceled := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	t.Cleanup(func() { releaseOnce.Do(func() { close(release) }) })

	stopped := make(chan struct{})
	done := make(chan error, 1)
	handler := noopExtractionHandler{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(canceled)
		<-release
	})}
	go func() {
		done <- serveUntilExit(ctx, listener, handler, func() { close(stopped) }, 1200*time.Millisecond)
	}()

	startShutdownTestRequest(t, listener.Addr().String(), started)

	cancel()
	select {
	case <-canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("forced close did not cancel request")
	}

	select {
	case <-stopped:
		t.Fatal("workers stopped before handler completed")
	case <-done:
		t.Fatal("server returned before handler completed")
	default:
	}

	releaseOnce.Do(func() { close(release) })

	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errHandlersStillRunning) {
			t.Fatalf("serveUntilExit error = %v, want deadline exceeded without handler timeout", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not stop after handler completed")
	}

	select {
	case <-stopped:
	default:
		t.Fatal("workers did not stop")
	}
}

func TestServeUntilExitTimesOutWithBlockedHandler(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	started := make(chan struct{})
	release := make(chan struct{})
	handlerDone := make(chan struct{})
	t.Cleanup(func() {
		close(release)
		waitForChannelCleanup(t, started, handlerDone, "handler")
	})

	const timeout = 150 * time.Millisecond
	stopped := make(chan struct{})
	done := make(chan error, 1)
	handler := noopExtractionHandler{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(handlerDone)
		close(started)
		<-release
	})}
	go func() {
		done <- serveUntilExit(ctx, listener, handler, func() { close(stopped) }, timeout)
	}()

	startShutdownTestRequest(t, listener.Addr().String(), started)

	start := time.Now()
	cancel()

	select {
	case err := <-done:
		if elapsed := time.Since(start); elapsed >= 3*timeout {
			t.Fatalf("shutdown took %v, want < %v (3x timeout)", elapsed, 3*timeout)
		}

		if !errors.Is(err, errHandlersStillRunning) || !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errShutdownDeadline) {
			t.Fatalf("serveUntilExit error = %v, want handler timeout without worker deadline", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("serveUntilExit did not return within timeout")
	}

	select {
	case <-stopped:
	default:
		t.Fatal("workers did not stop")
	}
}

func TestServeUntilExitEnforcesSingleDeadlineAcrossAllBlockedStages(t *testing.T) {
	t.Parallel()

	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	handler := &blockedShutdownHandler{
		handlerStarted: make(chan struct{}),
		releaseHandler: make(chan struct{}),
		handlerDone:    make(chan struct{}),
		extractEntered: make(chan struct{}),
		releaseExtract: make(chan struct{}),
	}
	workerStarted := make(chan struct{})
	releaseWorkers := make(chan struct{})
	workerDone := make(chan struct{})
	t.Cleanup(func() {
		close(handler.releaseHandler)
		close(handler.releaseExtract)
		close(releaseWorkers)
		waitForChannelCleanup(t, handler.handlerStarted, handler.handlerDone, "handler")
		waitForChannelCleanup(t, workerStarted, workerDone, "workers")
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	const timeout = 240 * time.Millisecond
	done := make(chan error, 1)
	go func() {
		done <- serveUntilExit(ctx, listener, handler, func() {
			defer close(workerDone)
			close(workerStarted)
			<-releaseWorkers
		}, timeout)
	}()

	startShutdownTestRequest(t, listener.Addr().String(), handler.handlerStarted)

	start := time.Now()
	cancel()

	var shutdownErr error
	select {
	case shutdownErr = <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("serveUntilExit did not return within single deadline")
	}

	if elapsed := time.Since(start); elapsed >= 3*timeout {
		t.Fatalf("shutdown took %v, want < %v (3x timeout)", elapsed, 3*timeout)
	}

	assertAllStageErrors(t, shutdownErr, handler.extractEntered, workerStarted)
}

func TestFatalExitError(t *testing.T) {
	t.Parallel()

	fatalErr := errors.New("fatal terminal status error")
	shutdownErr := errors.New("shutdown failed")

	t.Run("normal shutdown without fatal cause", func(t *testing.T) {
		parentCtx, cancelParent := context.WithCancel(context.Background())
		runCtx, cancelRun := context.WithCancelCause(parentCtx)
		defer cancelRun(nil)

		cancelParent()
		if got := fatalExitError(runCtx, nil); got != nil {
			t.Fatalf("fatalExitError() = %v, want nil", got)
		}

		if got := fatalExitError(runCtx, shutdownErr); !errors.Is(got, shutdownErr) {
			t.Fatalf("fatalExitError() = %v, want %v", got, shutdownErr)
		}
	})

	t.Run("fatal cause joined with shutdown error even if parent cancels later", func(t *testing.T) {
		parentCtx, cancelParent := context.WithCancel(context.Background())
		runCtx, cancelRun := context.WithCancelCause(parentCtx)
		defer cancelRun(nil)

		cancelRun(fatalErr)
		cancelParent()

		got := fatalExitError(runCtx, shutdownErr)
		if !errors.Is(got, fatalErr) || !errors.Is(got, shutdownErr) {
			t.Fatalf("fatalExitError() = %v, want both %v and %v", got, fatalErr, shutdownErr)
		}
	})
}
