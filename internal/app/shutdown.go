package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

const shutdownTimeout = 3 * time.Second

var errShutdownDeadline = errors.New("shutdown deadline exceeded")

func shutdownAll(server *http.Server, tracker *handlerTracker, stopWorkers func()) error {
	rootCtx, cancelRoot := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancelRoot()

	// Anchor each phase to shutdown start, including phases created after a drain.
	rootDeadline, _ := rootCtx.Deadline()
	start := rootDeadline.Add(-shutdownTimeout)

	httpCtx, cancelHTTP := context.WithDeadline(rootCtx, start.Add(shutdownTimeout/2))
	defer cancelHTTP()

	shutdownErr := drainHTTPServer(httpCtx, server)
	tracker.closeAdmission()

	handlerCtx, cancelHandler := context.WithDeadline(rootCtx, start.Add(shutdownTimeout*2/3))
	defer cancelHandler()

	handlerErr := tracker.wait(handlerCtx)
	if handlerErr != nil {
		slog.Error("http handler shutdown failed", "error", handlerErr)
	}

	workerErr := stopWorkersWithContext(rootCtx, stopWorkers)
	if workerErr != nil {
		slog.Error("worker shutdown failed", "error", workerErr)
	}

	return errors.Join(shutdownErr, handlerErr, workerErr)
}

func stopWorkersWithContext(ctx context.Context, stopWorkers func()) error {
	done := make(chan struct{})
	go func() {
		defer close(done)
		stopWorkers()
	}()

	if err := waitForCompletion(ctx, done); err != nil {
		return fmt.Errorf("stop workers: %w: %w", errShutdownDeadline, err)
	}

	return nil
}

func waitForCompletion(ctx context.Context, done <-chan struct{}) error {
	select {
	case <-done:
		return nil
	default:
	}

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func drainHTTPServer(ctx context.Context, server *http.Server) error {
	shutdownErr := server.Shutdown(ctx)
	if shutdownErr == nil {
		return nil
	}

	if closeErr := server.Close(); closeErr != nil && !errors.Is(closeErr, http.ErrServerClosed) {
		return fmt.Errorf("shutdown http server: %w", errors.Join(shutdownErr, closeErr))
	}

	return fmt.Errorf("shutdown http server: %w", shutdownErr)
}
