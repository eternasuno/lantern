package fetcher

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

const (
	publicTestAddress  = "203.0.113.1:8080"
	privateTestAddress = "127.0.0.1:8080"
)

type pipeListener struct {
	address *net.TCPAddr
	accept  chan net.Conn
	closed  chan struct{}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.accept:
		return conn, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Addr() net.Addr {
	return l.address
}

func (l *pipeListener) Close() error {
	// http.Server serializes Close calls to its listener.
	close(l.closed)

	return nil
}

func (l *pipeListener) connect(ctx context.Context) (net.Conn, error) {
	client, server := net.Pipe()
	var err error
	select {
	case l.accept <- server:
		return client, nil
	case <-l.closed:
		err = syscall.ECONNREFUSED
	case <-ctx.Done():
		err = ctx.Err()
	}

	_ = client.Close()
	_ = server.Close()

	return nil, err
}

type pipeServer struct {
	URL      string
	listener *pipeListener
}

func serveHTTP(t *testing.T, address string, handler http.Handler) *pipeServer {
	t.Helper()

	listener := &pipeListener{
		address: net.TCPAddrFromAddrPort(netip.MustParseAddrPort(address)),
		accept:  make(chan net.Conn),
		closed:  make(chan struct{}),
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: time.Second}
	served := make(chan error, 1)
	go func() {
		served <- server.Serve(listener)
	}()

	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Errorf("close HTTP server: %v", err)
		}

		if err := <-served; !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("serve HTTP: %v", err)
		}
	})

	return &pipeServer{URL: "http://" + address, listener: listener}
}

type pipeNetwork struct {
	hosts   map[string][]string
	servers []*pipeServer
}

func (n pipeNetwork) client(t *testing.T, cfg Config) *Client {
	t.Helper()

	client := newWithDialer(cfg, n.dialer)
	t.Cleanup(client.httpClient.CloseIdleConnections)
	t.Cleanup(client.browserlessClient.CloseIdleConnections)

	return client
}

func newTestClient(t *testing.T, cfg Config, servers ...*pipeServer) *Client {
	t.Helper()

	return (pipeNetwork{servers: servers}).client(t, cfg)
}

// The fake, like net.Dialer, calls control before connecting each resolved
// address and reports the first attempt's error when every attempt fails.
func (n pipeNetwork) dialer(control dialControlFunc) dialContextFunc {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}

		addresses, err := n.lookup(host)
		if err != nil {
			return nil, err
		}

		var firstErr error
		for _, ip := range addresses {
			resolved := net.JoinHostPort(ip, port)
			conn, err := n.dialResolved(ctx, network, resolved, control)
			if err == nil {
				return conn, nil
			}

			if firstErr == nil {
				firstErr = err
			}
		}

		return nil, firstErr
	}
}

func (n pipeNetwork) lookup(host string) ([]string, error) {
	if addr, err := netip.ParseAddr(host); err == nil {
		return []string{addr.String()}, nil
	}

	if answers := n.hosts[host]; len(answers) > 0 {
		return answers, nil
	}

	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

func (n pipeNetwork) dialResolved(ctx context.Context, network, address string, control dialControlFunc) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if err := control(ctx, network, address, nil); err != nil {
		return nil, err
	}

	for _, server := range n.servers {
		if server.listener.Addr().String() == address {
			return server.listener.connect(ctx)
		}
	}

	return nil, syscall.ECONNREFUSED
}

func blockHosts(hosts []string) func(address string) error {
	return func(address string) error {
		addrPort, err := netip.ParseAddrPort(address)
		if err == nil && slices.Contains(hosts, addrPort.Addr().String()) {
			return domain.ErrBlockedAddress
		}

		return nil
	}
}
