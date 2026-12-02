package httpserver

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestSavedPageReadState(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	first := h.seedSavedPage("https://example.com/1", false)
	second := h.seedSavedPage("https://example.com/2", false)
	third := h.seedSavedPage("https://example.com/3", false)

	if err := h.db.SavedPages().SetRead(context.Background(), second.ID, true); err != nil {
		t.Fatalf("set saved page read: %v", err)
	}

	recorder := h.authed(http.MethodGet, "/api/saved-pages/unread-count", nil)
	requireStatus(t, recorder, http.StatusOK)

	var count countResponse
	decodeBody(t, recorder, &count)
	if count.Count != 2 || !domain.IsValidUUIDv7(count.Boundary) {
		t.Fatalf("unread count = %+v", count)
	}

	requireStatus(t, h.authed(http.MethodPatch, "/api/saved-pages/"+third.ID, map[string]any{"read": true}), http.StatusNoContent)
	if !h.savedByID(third.ID).Read {
		t.Fatal("PATCH read did not persist")
	}

	requireStatus(t, h.authed(http.MethodPost, "/api/saved-pages/read", map[string]any{"ids": []string{first.ID}}), http.StatusNoContent)
	if !h.savedByID(first.ID).Read {
		t.Fatal("POST read did not persist")
	}

	fourth := h.seedSavedPage("https://example.com/4", false)
	requireAPIError(t, h.authed(http.MethodPost, "/api/saved-pages/read-all", nil), http.StatusBadRequest, "RequestFailed")
	if h.savedByID(fourth.ID).Read {
		t.Fatal("bodyless saved-pages read-all changed read state")
	}

	requireStatus(t, h.authed(http.MethodPost, "/api/saved-pages/read-all", map[string]any{"before": domain.NewID()}), http.StatusNoContent)
	for _, id := range []string{first.ID, second.ID, third.ID, fourth.ID} {
		if !h.savedByID(id).Read {
			t.Fatalf("page %s still unread after read-all", id)
		}
	}

	requireStatus(t, h.authed(http.MethodDelete, "/api/saved-pages/"+second.ID, nil), http.StatusNoContent)

	recorder = h.authed(http.MethodGet, "/api/saved-pages/"+second.ID, nil)
	requireStatus(t, recorder, http.StatusOK)

	var single itemResponse[savedPageJSON]
	decodeBody(t, recorder, &single)
	if single.Item != nil {
		t.Fatal("deleted page is still returned")
	}
}

func TestSavedPageUnreadCountBoundWithReturnedBoundary(t *testing.T) {
	t.Parallel()

	var spy *unreadCountSpySavedPageRepo
	h := newHarnessWith(t, func(cfg *Config) {
		spy = &unreadCountSpySavedPageRepo{SavedPageRepository: cfg.SavedPages}
		cfg.SavedPages = spy
	})

	h.seedSavedPage("https://example.com/before", false)
	spy.onUnread = func(boundary string) {
		post := h.seedSavedPage("https://example.com/after", false)
		if post.ID <= boundary {
			t.Fatalf("post-boundary page %q <= boundary %q", post.ID, boundary)
		}
	}

	recorder := h.authed(http.MethodGet, "/api/saved-pages/unread-count", nil)
	requireStatus(t, recorder, http.StatusOK)

	var count countResponse
	decodeBody(t, recorder, &count)
	if !domain.IsValidUUIDv7(count.Boundary) || count.Boundary != spy.gotBoundary {
		t.Fatalf("count boundary = %q, repo saw %q", count.Boundary, spy.gotBoundary)
	}

	if count.Count != 1 {
		t.Fatalf("bounded unread count = %d, want 1", count.Count)
	}
}

func TestSavedPageReadAllValidationAndBoundary(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	beforePage := h.seedSavedPage("https://example.com/before", false)
	boundary := domain.NewID()
	afterPage := h.seedSavedPage("https://example.com/after", false)

	invalidID := domain.NewID()
	for _, body := range []string{
		"",
		`{}`,
		`null`,
		`{"before":null}`,
		`{"before":""}`,
		`{"before":"not-a-uuid"}`,
		`{"before":"00000000-0000-4000-8000-000000000000"}`,
		`{"before":"` + strings.ToUpper(invalidID) + `"}`,
		`{"before":"` + invalidID + `","extra":true}`,
		`{"before":"` + invalidID + `"} trailing`,
	} {
		requireAPIError(t, h.do(h.rawRequest(http.MethodPost, "/api/saved-pages/read-all", body)), http.StatusBadRequest, "RequestFailed")
	}

	if h.savedByID(beforePage.ID).Read || h.savedByID(afterPage.ID).Read {
		t.Fatal("invalid saved-pages read-all changed read state")
	}

	requireStatus(t, h.authed(http.MethodPost, "/api/saved-pages/read-all", map[string]any{"before": boundary}), http.StatusNoContent)
	if !h.savedByID(beforePage.ID).Read || h.savedByID(afterPage.ID).Read {
		t.Fatalf("bounded saved-pages read-all states = (%v, %v), want (true, false)", h.savedByID(beforePage.ID).Read, h.savedByID(afterPage.ID).Read)
	}
}
