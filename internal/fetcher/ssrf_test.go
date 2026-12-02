package fetcher

import (
	"context"
	"errors"
	"github.com/eternasuno/lantern/internal/domain"
	"net/http"
	"net/netip"
	"strings"
	"testing"
)

func TestIsBlockedIP(t *testing.T) {
	blocked := []string{
		"127.0.0.1",
		"10.0.0.1",
		"172.16.0.1",
		"192.168.1.1",
		"169.254.169.254",
		"100.64.0.1",
		"0.0.0.0",
		"224.0.0.1",
		"198.18.0.1",
		"255.255.255.255",
		"::1",
		"fe80::1",
		"fe80::1%eth0",
		"::",
		"192.0.0.1",
		"240.0.0.1",
		"fc00::1",
		"ff02::1",
		"64:ff9b::127.0.0.1",
		"64:ff9b::192.0.2.1",
		"64:ff9b:1::1",
		"64:ff9b:1:ffff::1",
		"::ffff:127.0.0.1",
		"::ffff:10.0.0.1",
	}

	for _, raw := range blocked {
		t.Run(raw, func(t *testing.T) {
			addr, err := netip.ParseAddr(raw)
			if err != nil {
				t.Fatalf("parse %q: %v", raw, err)
			}

			if !IsBlockedIP(addr) {
				t.Fatalf("expected %s to be blocked", raw)
			}
		})
	}

	allowed := []string{
		"93.184.216.34",
		"2606:2800:220:1:248:1893:25c8:1946",
		"2606:2800:220:1:248:1893:25c8:1946%eth0",
		"64:ff9c::1",
		"8.8.8.8",
		"1.1.1.1",
	}

	for _, raw := range allowed {
		t.Run(raw, func(t *testing.T) {
			addr, err := netip.ParseAddr(raw)
			if err != nil {
				t.Fatalf("parse %q: %v", raw, err)
			}

			if IsBlockedIP(addr) {
				t.Fatalf("expected %s to be allowed", raw)
			}
		})
	}

	if !IsBlockedIP(netip.Addr{}) {
		t.Fatal("expected invalid address to be blocked")
	}
}

func TestCheckDialAddress(t *testing.T) {
	if err := checkDialAddress("127.0.0.1:80"); !errors.Is(err, domain.ErrBlockedAddress) {
		t.Fatalf("expected loopback dial to be blocked, got %v", err)
	}

	if err := checkDialAddress("[fe80::1]:443"); !errors.Is(err, domain.ErrBlockedAddress) {
		t.Fatalf("expected link-local dial to be blocked, got %v", err)
	}

	if err := checkDialAddress("169.254.169.254:80"); !errors.Is(err, domain.ErrBlockedAddress) {
		t.Fatalf("expected metadata address dial to be blocked, got %v", err)
	}

	if err := checkDialAddress("93.184.216.34:443"); err != nil {
		t.Fatalf("expected public dial to be allowed, got %v", err)
	}

	if err := checkDialAddress("93.184.216.34"); !errors.Is(err, errInvalidDialAddr) {
		t.Fatalf("expected portless address to be rejected, got %v", err)
	}
}

func TestPrivateNetworkBlocked(t *testing.T) {
	server := serveHTTP(t, privateTestAddress, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<html><body>should not be reached</body></html>"))
	}))

	client := newTestClient(t, Config{}, server)
	ctx := context.Background()

	_, _, err := client.FetchFeed(ctx, mustNormalizedURL(t, server.URL+"/feed.xml"))
	requireDomainCode(t, err, domain.ErrFetchFeedError)

	_, _, err = client.FetchDirect(ctx, mustNormalizedURL(t, server.URL+"/page"))
	requireDomainCode(t, err, domain.ErrWebpageFetcherError)

	_, _, _, err = client.FetchImage(ctx, server.URL+"/image.png")
	if err == nil {
		t.Fatal("expected image fetch against loopback to fail")
	}

	if !strings.Contains(err.Error(), "blocked non-public address") {
		t.Fatalf("expected blocked address error, got %v", err)
	}
}

func TestDialChecksResolvedAddress(t *testing.T) {
	server := serveHTTP(t, privateTestAddress, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("unexpected"))
	}))

	network := pipeNetwork{hosts: map[string][]string{"localhost": {"127.0.0.1"}}, servers: []*pipeServer{server}}
	client := network.client(t, Config{})
	_, _, err := client.FetchFeed(context.Background(), mustNormalizedURL(t, "http://localhost:8080/feed"))
	if !errors.Is(err, domain.ErrBlockedAddress) {
		t.Fatalf("expected resolved loopback to be blocked, got %v", err)
	}
}

func TestFetchDirectBlockedAddressMatchesSentinel(t *testing.T) {
	server := serveHTTP(t, privateTestAddress, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("unexpected"))
	}))

	client := newTestClient(t, Config{}, server)
	_, _, err := client.FetchDirect(context.Background(), mustNormalizedURL(t, server.URL+"/page"))
	requireDomainCode(t, err, domain.ErrWebpageFetcherError)

	if !errors.Is(err, domain.ErrBlockedAddress) {
		t.Fatalf("expected errors.Is(err, domain.ErrBlockedAddress), got %v", err)
	}
}

func TestCheckedDialerKeepsBlockedSentinelAcrossResolvedAddresses(t *testing.T) {
	both := []string{"127.0.0.1", "127.0.0.2"}
	blockedFirst := []string{"127.0.0.2", "127.0.0.1"}

	tests := []struct {
		name        string
		answers     []string
		blocked     []string
		listening   bool
		wantBlocked bool
		wantConn    bool
	}{
		{name: "refused before blocked", answers: both, blocked: []string{"127.0.0.2"}, wantBlocked: true},
		{name: "blocked before refused", answers: blockedFirst, blocked: []string{"127.0.0.2"}, wantBlocked: true},
		{name: "all blocked", answers: both, blocked: both, wantBlocked: true},
		{name: "nothing blocked", answers: both},
		{name: "blocked before connectable", answers: blockedFirst, blocked: []string{"127.0.0.2"}, listening: true, wantConn: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			network := pipeNetwork{hosts: map[string][]string{"multi.test": tt.answers}}
			if tt.listening {
				server := serveHTTP(t, privateTestAddress, http.NotFoundHandler())
				network.servers = []*pipeServer{server}
			}

			dialer := newCheckedDialer(blockHosts(tt.blocked), network.dialer)
			conn, err := dialer.DialContext(context.Background(), "tcp", "multi.test:8080")
			if conn != nil {
				_ = conn.Close()
			}

			if (conn != nil) != tt.wantConn || (err == nil) != tt.wantConn {
				t.Fatalf("dial result conn=%v err=%v, want connection=%v", conn, err, tt.wantConn)
			}

			if errors.Is(err, domain.ErrBlockedAddress) != tt.wantBlocked {
				t.Fatalf("errors.Is(err, ErrBlockedAddress) != %v for %v", tt.wantBlocked, err)
			}

			if tt.wantBlocked && strings.Count(err.Error(), domain.ErrBlockedAddress.Error()) != 1 {
				t.Fatalf("expected the blocked sentinel text once, got %v", err)
			}
		})
	}
}
