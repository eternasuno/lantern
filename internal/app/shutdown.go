package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

var errShutdownDeadline = errors.New("shutdown deadline exceeded")

func shutdownAll(server *http.Server, tracker *handlerTracker, handler ShutdownHandler, stopWorkers func(), timeout time.Duration) error {
	rootCtx, cancelRoot := context.WithTimeout(context.Background(), timeout)
	defer cancelRoot()

	// Anchor each phase to shutdown start, including phases created after a drain.
	rootDeadline, _ := rootCtx.Deadline()
	start := rootDeadline.Add(-timeout)

	httpCtx, cancelHTTP := context.WithDeadline(rootCtx, start.Add(timeout/2))
	defer cancelHTTP()

	shutdownErr := drainHTTPServer(httpCtx, server)
	tracker.closeAdmission()

	handlerCtx, cancelHandler := context.WithDeadline(rootCtx, start.Add(timeout*2/3))
	defer cancelHandler()

	handlerErr := tracker.wait(handlerCtx)
	if handlerErr != nil {
		slog.Error("http handler shutdown failed", "error", handlerErr)
	}

	extractCtx, cancelExtract := context.WithDeadline(rootCtx, start.Add(timeout*5/6))
	defer cancelExtract()

	extractionErr := handler.WaitExtractions(extractCtx)
	if extractionErr != nil {
		extractionErr = fmt.Errorf("wait for extractions: %w", extractionErr)
		slog.Error("extraction shutdown failed", "error", extractionErr)
	}

	workerErr := stopWorkersWithContext(rootCtx, stopWorkers)
	if workerErr != nil {
		slog.Error("worker shutdown failed", "error", workerErr)
	}

	return errors.Join(shutdownErr, handlerErr, extractionErr, workerErr)
}

func stopWorkersWithContext(ctx context.Context, stopWorkers func()) error {
	done := make(chan struct{})
	go func() {
		defer close(done)
		stopWorkers()
	}()

	select {
	case <-done:
		return nil
	default:
	}

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("stop workers: %w: %w", errShutdownDeadline, ctx.Err())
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

// loadConfig reads the bootstrap environment variables, applying the defaults
// documented in README.md and generating a per-startup session secret when none
// is configured.
