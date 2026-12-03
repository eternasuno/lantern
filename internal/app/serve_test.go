package app

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

const testShutdownTimeout = 3 * time.Second

func TestServeDrainsAndStopsWorkers(t *testing.T) {
	listener, client := newPipeHTTP(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started, release, finished, stopped := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(release) })
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		w.WriteHeader(http.StatusOK)
		close(finished)
	})
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, listener, handler, func() {
			select {
			case <-finished:
			default:
				t.Error("workers stopped before handler completed")
			}
			close(stopped)
		}, testShutdownTimeout)
	}()
	responses := make(chan error, 1)
	go func() {
		resp, err := client.Get("http://" + listener.Addr().String() + "/")
		if err == nil {
			if resp.StatusCode != http.StatusOK {
				err = errors.New("unexpected response status")
			}
			_ = resp.Body.Close()
		}
		responses <- err
	}()
	<-started
	cancel()
	select {
	case <-stopped:
		t.Fatal("workers stopped while handler was blocked")
	case <-done:
		t.Fatal("server returned while handler was blocked")
	default:
	}
	releaseOnce.Do(func() { close(release) })
	if err := <-responses; err != nil {
		t.Fatalf("request: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("Serve: %v", err)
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

func TestServeWaitsForForcedHandler(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		listener, client := newPipeHTTP(t)

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		started := make(chan struct{})
		canceled := make(chan struct{})
		release := make(chan struct{})
		var releaseOnce sync.Once
		t.Cleanup(func() { releaseOnce.Do(func() { close(release) }) })

		stopped := make(chan struct{})
		done := make(chan error, 1)
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)
			<-r.Context().Done()
			close(canceled)
			<-release
		})
		go func() {
			done <- Serve(ctx, listener, handler, func() { close(stopped) }, 1200*time.Millisecond)
		}()

		startShutdownTestRequest(t, client, listener.Addr().String(), started)

		cancel()
		<-canceled
		synctest.Wait()

		select {
		case <-stopped:
			t.Fatal("workers stopped before handler completed")
		case <-done:
			t.Fatal("server returned before handler completed")
		default:
		}

		releaseOnce.Do(func() { close(release) })

		err := <-done
		if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errHandlersStillRunning) {
			t.Fatalf("Serve error = %v, want deadline exceeded without handler timeout", err)
		}

		select {
		case <-stopped:
		default:
			t.Fatal("workers did not stop")
		}
	})
}

func TestServeTimesOutWithBlockedHandler(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		listener, client := newPipeHTTP(t)

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		started := make(chan struct{})
		release := make(chan struct{})
		handlerDone := make(chan struct{})
		t.Cleanup(func() {
			close(release)
			waitForChannelCleanup(started, handlerDone)
		})

		const timeout = 150 * time.Millisecond
		stopped := make(chan struct{})
		done := make(chan error, 1)
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer close(handlerDone)
			close(started)
			<-release
		})
		go func() {
			done <- Serve(ctx, listener, handler, func() { close(stopped) }, timeout)
		}()

		startShutdownTestRequest(t, client, listener.Addr().String(), started)

		cancel()

		err := <-done
		if !errors.Is(err, errHandlersStillRunning) || !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errShutdownDeadline) {
			t.Fatalf("Serve error = %v, want handler timeout without worker deadline", err)
		}

		select {
		case <-handlerDone:
			t.Fatal("handler finished before shutdown returned")
		default:
		}

		select {
		case <-stopped:
		default:
			t.Fatal("workers did not stop")
		}
	})
}

func TestServeEnforcesSingleDeadlineAcrossAllBlockedStages(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		listener, client := newPipeHTTP(t)

		handlerStarted := make(chan struct{})
		releaseHandler := make(chan struct{})
		handlerDone := make(chan struct{})
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer close(handlerDone)
			close(handlerStarted)
			<-releaseHandler
		})
		workerStarted := make(chan struct{})
		releaseWorkers := make(chan struct{})
		workerDone := make(chan struct{})
		t.Cleanup(func() {
			close(releaseHandler)
			close(releaseWorkers)
			waitForChannelCleanup(handlerStarted, handlerDone)
			waitForChannelCleanup(workerStarted, workerDone)
		})

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		const timeout = 240 * time.Millisecond
		done := make(chan error, 1)
		go func() {
			done <- Serve(ctx, listener, handler, func() {
				defer close(workerDone)
				close(workerStarted)
				<-releaseWorkers
			}, timeout)
		}()

		startShutdownTestRequest(t, client, listener.Addr().String(), handlerStarted)

		// The deadline sentinel fires only if shutdown runs past its virtual budget.
		afterDeadline, cancelAfterDeadline := context.WithTimeout(t.Context(), timeout+time.Nanosecond)
		defer cancelAfterDeadline()
		cancel()

		assertShutdownErrors(t, <-done, workerStarted)
		if err := afterDeadline.Err(); err != nil {
			t.Fatalf("shutdown exceeded its shared deadline: %v", err)
		}
	})
}
