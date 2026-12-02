package fetcher

import (
	"context"
	"errors"
	"github.com/eternasuno/reader/internal/domain"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRedirectPolicy(t *testing.T) {
	newRequest := func(t *testing.T, raw string) *http.Request {
		t.Helper()

		req, err := http.NewRequest(http.MethodGet, raw, nil)
		if err != nil {
			t.Fatalf("new request %q: %v", raw, err)
		}

		return req
	}

	t.Run("too many redirects", func(t *testing.T) {
		via := make([]*http.Request, maxRedirects)
		for i := range via {
			via[i] = newRequest(t, "https://example.com/step")
		}

		if err := redirectPolicy(newRequest(t, "https://example.com/next"), via); !errors.Is(err, errTooManyRedirects) {
			t.Fatalf("expected redirect limit error, got %v", err)
		}
	})

	t.Run("rejects non http scheme", func(t *testing.T) {
		via := []*http.Request{newRequest(t, "https://example.com/step")}

		if err := redirectPolicy(newRequest(t, "file:///etc/passwd"), via); !errors.Is(err, errBadRedirectURL) {
			t.Fatalf("expected scheme rejection, got %v", err)
		}
	})

	t.Run("rejects empty host", func(t *testing.T) {
		via := []*http.Request{newRequest(t, "https://example.com/step")}
		req := &http.Request{URL: &url.URL{Scheme: "http"}}

		if err := redirectPolicy(req, via); !errors.Is(err, errBadRedirectURL) {
			t.Fatalf("expected host rejection, got %v", err)
		}
	})

	t.Run("strips authorization across hosts and keeps it stripped on subsequent hops", func(t *testing.T) {
		initial := newRequest(t, "https://a.example/step")
		initial.Header.Set("Authorization", "Bearer secret")
		hop1 := newRequest(t, "https://b.example/hop1")
		hop1.Header.Set("Authorization", "Bearer secret")

		if err := redirectPolicy(hop1, []*http.Request{initial}); err != nil {
			t.Fatalf("unexpected error on hop 1: %v", err)
		}

		if hop1.Header.Get("Authorization") != "" {
			t.Fatal("expected authorization header to be stripped on hop 1")
		}

		hop2 := newRequest(t, "https://b.example/hop2")
		hop2.Header.Set("Authorization", "Bearer secret")

		if err := redirectPolicy(hop2, []*http.Request{initial, hop1}); err != nil {
			t.Fatalf("unexpected error on hop 2: %v", err)
		}

		if hop2.Header.Get("Authorization") != "" {
			t.Fatal("expected authorization header to stay stripped on hop 2")
		}
	})

	t.Run("keeps authorization on same host", func(t *testing.T) {
		via := []*http.Request{newRequest(t, "https://a.example/step")}
		req := newRequest(t, "https://a.example/next")
		req.Header.Set("Authorization", "Bearer secret")

		if err := redirectPolicy(req, via); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if req.Header.Get("Authorization") != "Bearer secret" {
			t.Fatal("expected authorization header to be kept")
		}
	})

	t.Run("strips authorization on https to http downgrade", func(t *testing.T) {
		via := []*http.Request{newRequest(t, "https://example.com/a")}
		req := newRequest(t, "http://example.com/b")
		req.Header.Set("Authorization", "Bearer secret")

		if err := redirectPolicy(req, via); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if req.Header.Get("Authorization") != "" {
			t.Fatal("expected authorization header to be stripped")
		}
	})

	t.Run("strips authorization on port change", func(t *testing.T) {
		via := []*http.Request{newRequest(t, "https://example.com:8443/a")}
		req := newRequest(t, "https://example.com/b")
		req.Header.Set("Authorization", "Bearer secret")

		if err := redirectPolicy(req, via); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if req.Header.Get("Authorization") != "" {
			t.Fatal("expected authorization header to be stripped")
		}
	})

	t.Run("keeps authorization on same scheme and port", func(t *testing.T) {
		via := []*http.Request{newRequest(t, "https://example.com/a")}
		req := newRequest(t, "https://example.com/b")
		req.Header.Set("Authorization", "Bearer secret")

		if err := redirectPolicy(req, via); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if req.Header.Get("Authorization") != "Bearer secret" {
			t.Fatal("expected authorization header to be kept")
		}
	})

	t.Run("keeps authorization across default port", func(t *testing.T) {
		via := []*http.Request{newRequest(t, "https://example.com/a")}
		req := newRequest(t, "https://example.com:443/b")
		req.Header.Set("Authorization", "Bearer secret")

		if err := redirectPolicy(req, via); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if req.Header.Get("Authorization") != "Bearer secret" {
			t.Fatal("expected authorization header to be kept")
		}
	})
}

func TestRedirectToBlockedAddress(t *testing.T) {
	var blockedHits atomic.Int32

	blockedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		blockedHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer blockedServer.Close()

	allowedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, blockedServer.URL+"/secret", http.StatusFound)
	}))
	defer allowedServer.Close()

	allowedAddress := allowedServer.Listener.Addr().String()

	client := New(Config{})
	client.httpClient = newHTTPClientWithDialCheck(func(address string) error {
		if address == allowedAddress {
			return nil
		}

		return checkDialAddress(address)
	})

	_, _, err := client.FetchFeed(context.Background(), mustNormalizedURL(t, allowedServer.URL+"/feed.xml"))
	requireDomainCode(t, err, domain.ErrFetchFeedError)

	if blockedHits.Load() != 0 {
		t.Fatal("expected redirect target to be blocked before connecting")
	}

	if !strings.Contains(err.Error(), "blocked non-public address") {
		t.Fatalf("expected blocked address error, got %v", err)
	}
}

func TestFetchDirectBlockedCredentialedRedirectMatchesSentinel(t *testing.T) {
	var blockedHits atomic.Int32

	blockedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		blockedHits.Add(1)
	}))
	defer blockedServer.Close()

	blockedURL, err := url.Parse(blockedServer.URL)
	if err != nil {
		t.Fatal(err)
	}

	allowedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://rediruser:redirsecret@"+blockedURL.Host+"/secret", http.StatusFound)
	}))
	defer allowedServer.Close()

	allowedAddress := allowedServer.Listener.Addr().String()

	client := New(Config{})
	client.httpClient = newHTTPClientWithDialCheck(func(address string) error {
		if address == allowedAddress {
			return nil
		}

		return checkDialAddress(address)
	})

	_, _, err = client.FetchDirect(context.Background(), mustNormalizedURL(t, allowedServer.URL+"/page"))
	requireDomainCode(t, err, domain.ErrWebpageFetcherError)

	if !errors.Is(err, domain.ErrBlockedAddress) {
		t.Fatalf("expected errors.Is(err, domain.ErrBlockedAddress), got %v", err)
	}

	if strings.Contains(err.Error(), "redirsecret") || blockedHits.Load() != 0 {
		t.Fatalf("redirect leaked credentials or reached blocked server: %v", err)
	}
}
