// Package app manages the process lifecycle, including request admission and
// draining and the ordered shutdown of HTTP, extractions, and workers.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"
)

const (
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 30 * time.Second
	// writeTimeout bounds full handler execution and response writing; 60s stays
	// above the 55s foreground fetch/extract timeout.
	writeTimeout = 60 * time.Second
)

// ShutdownHandler serves HTTP requests and waits for background extractions.
type ShutdownHandler interface {
	http.Handler
	WaitExtractions(context.Context) error
}

// Serve runs HTTP until the context ends or serving stops, then drains requests
// and extractions and stops workers within shutdownTimeout.
func Serve(ctx context.Context, listener net.Listener, handler ShutdownHandler, stopWorkers func(), shutdownTimeout time.Duration) error {
	trackedHandler := &handlerTracker{handler: handler, drained: make(chan struct{})}
	server := &http.Server{
		Addr:              listener.Addr().String(),
		Handler:           trackedHandler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
	}
	serveErrs := make(chan error, 1)

	go func() {
		slog.Info("lantern listening", "addr", server.Addr)
		serveErrs <- server.Serve(listener)
	}()

	var serveErr error
	select {
	case <-ctx.Done():
		slog.Info("lantern shutting down")
	case serveErr = <-serveErrs:
		if errors.Is(serveErr, http.ErrServerClosed) {
			serveErr = nil
		}
	}

	shutdownErr := shutdownAll(server, trackedHandler, handler, stopWorkers, shutdownTimeout)
	if serveErr != nil {
		return errors.Join(fmt.Errorf("serve http: %w", serveErr), shutdownErr)
	}

	return shutdownErr
}
