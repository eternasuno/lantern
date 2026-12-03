package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"testing"
)

type pipeListener struct {
	incoming  chan net.Conn
	closed    chan struct{}
	closeOnce sync.Once
}

func newPipeHTTP(t *testing.T) (*pipeListener, *http.Client) {
	t.Helper()

	listener := &pipeListener{incoming: make(chan net.Conn), closed: make(chan struct{})}
	transport := &http.Transport{DialContext: listener.dialContext}
	t.Cleanup(func() {
		_ = listener.Close()
		transport.CloseIdleConnections()
	})

	return listener, &http.Client{Transport: transport}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case <-l.closed:
		return nil, net.ErrClosed
	case conn := <-l.incoming:
		return conn, nil
	}
}

func (l *pipeListener) Close() error {
	l.closeOnce.Do(func() { close(l.closed) })

	return nil
}

func (*pipeListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 8080}
}

func (l *pipeListener) dialContext(ctx context.Context, _, _ string) (net.Conn, error) {
	client, server := net.Pipe()
	var err error
	select {
	case l.incoming <- server:
		return client, nil
	case <-l.closed:
		err = net.ErrClosed
	case <-ctx.Done():
		err = ctx.Err()
	}

	_ = client.Close()
	_ = server.Close()

	return nil, err
}

func startShutdownTestRequest(t *testing.T, client *http.Client, addr string, started <-chan struct{}) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}

	go func() {
		resp, err := client.Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
	}()

	<-started
}

func waitForChannelCleanup(started <-chan struct{}, done <-chan struct{}) {
	select {
	case <-started:
		<-done
	default:
	}
}

func assertShutdownErrors(t *testing.T, err error, workerStarted <-chan struct{}) {
	t.Helper()

	for _, target := range []error{errHandlersStillRunning, errShutdownDeadline, context.DeadlineExceeded} {
		if !errors.Is(err, target) {
			t.Fatalf("shutdown error = %v, want errors.Is(_, %v)", err, target)
		}
	}

	select {
	case <-workerStarted:
	default:
		t.Fatal("stopWorkers was not started")
	}
}
