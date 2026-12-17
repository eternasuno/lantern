package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
	"github.com/eternasuno/lantern/internal/sqlite"
)

const (
	testAppURL        = "https://lantern.example.com"
	testPassword      = "correct horse battery staple"
	testSessionSecret = "0123456789abcdef0123456789abcdef"

	testRefreshInterval = 30 * time.Minute
)

func strPtr(value string) *string {
	return &value
}

type testClock struct {
	mu      sync.Mutex
	current time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.current
}

func (c *testClock) Advance(delta time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.current = c.current.Add(delta)
}

type harness struct {
	t         *testing.T
	handler   http.Handler
	db        *sqlite.Store
	clock     *testClock
	refresher *fakeRefresher

	kindle      *fakeKindleDispatcher
	feedFetcher *fakeFeedFetcher
	feedParser  *fakeFeedParser
	extractor   *fakeWebpageExtractor

	cookieMu sync.Mutex
	cookie   *http.Cookie
}

func newHarness(t *testing.T) *harness {
	t.Helper()

	return newHarnessWith(t, nil)
}

var harnessDBSequence atomic.Uint64

func newHarnessWith(t *testing.T, configure func(*Config)) *harness {
	t.Helper()

	name := fmt.Sprintf("%s-%d", t.Name(), harnessDBSequence.Add(1))
	db, err := sqlite.OpenMemory(context.Background(), name)
	if err != nil {
		t.Fatalf("open sqlite store: %v", err)
	}

	t.Cleanup(func() {
		if closeErr := db.Close(); closeErr != nil {
			t.Errorf("close sqlite store: %v", closeErr)
		}
	})

	h := &harness{
		t:           t,
		db:          db,
		clock:       &testClock{current: time.Date(2026, time.March, 1, 8, 0, 0, 0, time.UTC)},
		refresher:   &fakeRefresher{},
		kindle:      &fakeKindleDispatcher{},
		feedFetcher: &fakeFeedFetcher{},
		feedParser:  &fakeFeedParser{},
		extractor:   &fakeWebpageExtractor{},
	}

	cfg := Config{
		AppPassword:   testPassword,
		AppOrigin:     domain.Origin{Scheme: "https", Host: "lantern.example.com", Port: "443"},
		SessionSecret: []byte(testSessionSecret),
		Now:           h.clock.Now,
		HealthCheck:   func(ctx context.Context) error { return db.ReadDB().PingContext(ctx) },
		StaticFS:      fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!doctype html><html></html>")}},

		Folders:     db.Folders(),
		Feeds:       db.Feeds(),
		FeedItems:   db.FeedItems(),
		SavedPages:  db.SavedPages(),
		Settings:    db.Settings(),
		KindleSends: db.KindleSends(),
		APITokens:   db.APITokens(),

		FeedFetcher:      h.feedFetcher,
		FeedParser:       h.feedParser,
		WebpageExtractor: h.extractor,

		Refresher: h.refresher,
		Kindle:    h.kindle,
	}

	if configure != nil {
		configure(&cfg)
	}

	h.handler = NewServer(cfg)

	return h
}

func (h *harness) do(req *http.Request) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	h.handler.ServeHTTP(recorder, req)

	return recorder
}

func (h *harness) newRequest(method string, target string, body any) *http.Request {
	h.t.Helper()

	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			h.t.Fatalf("encode request body: %v", err)
		}

		payload = bytes.NewReader(encoded)
	}

	req := httptest.NewRequest(method, target, payload)
	req.Header.Set("Origin", testAppURL)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	return req
}

func (h *harness) rawPost(target string, body string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	req.Header.Set("Origin", testAppURL)
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(h.sessionCookie())

	return req
}

func (h *harness) raw(method string, target string, body any) *httptest.ResponseRecorder {
	return h.do(h.newRequest(method, target, body))
}

func (h *harness) authed(method string, target string, body any) *httptest.ResponseRecorder {
	req := h.newRequest(method, target, body)
	req.AddCookie(h.sessionCookie())

	return h.do(req)
}

func (h *harness) sessionCookie() *http.Cookie {
	h.t.Helper()

	h.cookieMu.Lock()
	defer h.cookieMu.Unlock()

	if h.cookie != nil {
		return h.cookie
	}

	recorder := h.raw(http.MethodPost, "/api/auth/login", map[string]any{"password": testPassword})
	if recorder.Code != http.StatusNoContent {
		h.t.Fatalf("login failed: status %d body %s", recorder.Code, recorder.Body.String())
	}

	h.cookie = findCookie(h.t, recorder)

	return h.cookie
}

func findCookie(t *testing.T, recorder *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()

	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == sessionCookieName {
			return cookie
		}
	}

	t.Fatalf("response has no %s cookie", sessionCookieName)

	return nil
}

func requireStatus(t *testing.T, recorder *httptest.ResponseRecorder, want int) {
	t.Helper()

	if recorder.Code != want {
		t.Fatalf("status = %d, want %d, body = %s", recorder.Code, want, recorder.Body.String())
	}
}

func requireJSONContentType(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()

	if got := recorder.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("content type = %q", got)
	}
}

func requireAPIError(t *testing.T, recorder *httptest.ResponseRecorder, wantStatus int, wantCode string) errorResponse {
	t.Helper()

	requireStatus(t, recorder, wantStatus)
	requireJSONContentType(t, recorder)

	var payload errorResponse
	decodeBody(t, recorder, &payload)

	if payload.Error != wantCode {
		t.Fatalf("error code = %q, want %q", payload.Error, wantCode)
	}

	return payload
}

func decodeBody(t *testing.T, recorder *httptest.ResponseRecorder, dst any) {
	t.Helper()

	if err := json.Unmarshal(recorder.Body.Bytes(), dst); err != nil {
		t.Fatalf("decode body %q: %v", recorder.Body.String(), err)
	}
}
