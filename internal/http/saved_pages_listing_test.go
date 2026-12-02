package httpserver

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestSavedPageGet(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	page := h.seedSavedPage("https://example.com/saved", false)

	byID := h.authed(http.MethodGet, "/api/saved-pages/"+page.ID, nil)
	requireStatus(t, byID, http.StatusOK)

	var fetched itemResponse[savedPageJSON]
	decodeBody(t, byID, &fetched)
	if fetched.Item == nil || fetched.Item.ID != page.ID {
		t.Fatalf("get item = %+v", fetched.Item)
	}

	unknown := h.authed(http.MethodGet, "/api/saved-pages/"+domain.NewID(), nil)
	requireStatus(t, unknown, http.StatusOK)
	decodeBody(t, unknown, &fetched)
	if fetched.Item != nil {
		t.Fatalf("unknown id returned %+v", fetched.Item)
	}
}

func TestSavedPageSnapshot(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	recorder := h.authed(http.MethodGet, "/api/saved-pages/order", nil)
	requireStatus(t, recorder, http.StatusOK)
	type response struct {
		Boundary string   `json:"boundary"`
		IDs      []string `json:"ids"`
	}

	var empty response
	decodeSnapshotBody(t, recorder, &empty)
	if empty.IDs == nil || len(empty.IDs) != 0 || !domain.IsValidUUIDv7(empty.Boundary) {
		t.Fatalf("empty snapshot = %s", recorder.Body.String())
	}

	first := h.seedSavedPage("https://example.com/first", false)
	second := h.seedSavedPage("https://example.com/second", true)
	third := h.seedSavedPage("https://example.com/third", false)
	for _, test := range []struct {
		query string
		ids   []string
	}{
		{query: "", ids: []string{third.ID, second.ID, first.ID}},
		{query: "?unread=0", ids: []string{third.ID, second.ID, first.ID}},
		{query: "?unread=%20TrUe%20", ids: []string{third.ID, first.ID}},
		{query: "?unread&keep=" + second.ID, ids: []string{third.ID, second.ID, first.ID}},
	} {
		recorder := h.authed(http.MethodGet, "/api/saved-pages/order"+test.query, nil)
		requireStatus(t, recorder, http.StatusOK)
		var snapshot response
		decodeSnapshotBody(t, recorder, &snapshot)
		if !reflect.DeepEqual(snapshot.IDs, test.ids) || !domain.IsValidUUIDv7(snapshot.Boundary) || snapshot.Boundary <= third.ID {
			t.Fatalf("snapshot %q = %s, want IDs %v and boundary after %q", test.query, recorder.Body.String(), test.ids, third.ID)
		}
	}
}

func TestSavedPageBatchRequestOrderAndMissingIDs(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	first := h.seedSavedPage("https://example.com/first", true)
	second := h.seedSavedPage("https://example.com/second", false)

	recorder := h.authed(http.MethodGet, "/api/saved-pages?ids="+first.ID+","+domain.NewID()+","+second.ID, nil)
	requireStatus(t, recorder, http.StatusOK)
	var batch listResponse[savedPageJSON]
	decodeBody(t, recorder, &batch)
	if len(batch.Items) != 2 || batch.Items[0].ID != first.ID || batch.Items[1].ID != second.ID {
		t.Fatalf("batch = %s, want first and second in request order", recorder.Body.String())
	}

	if batch.Items[0].Content != first.Content || !batch.Items[0].Read {
		t.Fatalf("first page fields = %+v", batch.Items[0])
	}
}

func TestSavedPageRepositoryErrorsAreSanitized(t *testing.T) {
	t.Parallel()

	repoErr := domain.NewError(domain.ErrSavedPageRepositoryError, errors.New("sqlite: disk I/O error at /data/lantern.db"))
	h := newHarnessWith(t, func(cfg *Config) {
		cfg.SavedPages = &failingSavedPageRepo{
			SavedPageRepository: cfg.SavedPages,
			snapshotErr:         repoErr,
			batchErr:            repoErr,
			unreadErr:           repoErr,
		}
	})

	for _, target := range []string{"/api/saved-pages/order", "/api/saved-pages?ids=" + domain.NewID(), "/api/saved-pages/unread-count"} {
		recorder := h.authed(http.MethodGet, target, nil)
		requireAPIError(t, recorder, http.StatusInternalServerError, "SavedPageRepositoryError")
		if strings.TrimSpace(recorder.Body.String()) != `{"error":"SavedPageRepositoryError"}` {
			t.Fatalf("unexpected error payload: %s", recorder.Body.String())
		}
	}
}
