package sqlite

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestFeedItemSaveExtractedContentIfEmpty(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		existing *string
		missing  bool
	}{
		{name: "missing", missing: true},
		{name: "null"},
		{name: "text", existing: ptr("<p>first</p>")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newTestStore(t)
			ctx := context.Background()
			if tc.missing {
				result, err := store.FeedItems().SaveExtractedContentIfEmpty(ctx, "missing", mustURL(t, "https://example.com/missing"), "<p>x</p>")
				requireCode(t, err, domain.ErrFeedItemNotFound)
				if result != nil {
					t.Fatalf("returned item = %+v, want nil for a missing item", result)
				}

				return
			}

			feed := createFeed(t, store, "Example", nil)
			item := domain.FeedItem{
				ID:               domain.NewID(),
				FeedID:           feed.ID,
				URL:              mustItemURL(t, "https://example.com/items/"+domain.NewID()),
				Title:            "Item",
				ExtractedContent: tc.existing,
			}

			seedFeedItems(t, store, feed, []domain.FeedItem{item})

			if err := store.FeedItems().SetRead(ctx, item.ID, true); err != nil {
				t.Fatalf("mark item read: %v", err)
			}

			const incoming = "<p>incoming</p>"

			result, err := store.FeedItems().SaveExtractedContentIfEmpty(ctx, item.ID, *item.URL, incoming)
			if err != nil {
				t.Fatalf("SaveExtractedContentIfEmpty: %v", err)
			}

			want := incoming
			if tc.existing != nil {
				want = *tc.existing
			}

			if result == nil || result.ExtractedContent == nil || *result.ExtractedContent != want {
				t.Fatalf("returned content = %v, want %q", result, want)
			}

			if !result.Read || result.ID != item.ID {
				t.Fatalf("returned item = %+v, want same read item", result)
			}

			stored, err := store.FeedItems().GetByID(ctx, item.ID)
			if err != nil {
				t.Fatalf("get item: %v", err)
			}

			if stored == nil || stored.ExtractedContent == nil || *stored.ExtractedContent != want {
				t.Fatalf("stored content = %v, want %q", stored, want)
			}
		})
	}
}

func TestFeedItemSaveExtractedContentIfEmptyReturnsCurrentItemOnURLMismatch(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeed(t, store, "Example", nil)
	item := addItems(t, store, feed, 1)[0]
	oldURL := mustURL(t, "https://example.com/old")

	result, err := store.FeedItems().SaveExtractedContentIfEmpty(ctx, item.ID, oldURL, "<p>Stale body</p>")
	if err != nil || result == nil {
		t.Fatalf("save returned (%+v, %v), want current item", result, err)
	}

	if result.ID != item.ID || result.URL == nil || *result.URL != *item.URL || result.Title != item.Title || result.ExtractedContent != nil {
		t.Fatalf("returned item = %+v, want the current row with no cache", result)
	}

	stored, err := store.FeedItems().GetByID(ctx, item.ID)
	if err != nil || stored == nil || stored.ExtractedContent != nil {
		t.Fatalf("stored item = %+v, err = %v, want an item with no cache", stored, err)
	}
}

func TestFeedItemSaveExtractedContentIfEmptyConcurrentWritersAgree(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeed(t, store, "Example", nil)
	items := addItems(t, store, feed, 1)

	const writers = 8

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		seen = make(map[string]struct{})
	)

	for i := range writers {
		wg.Add(1)

		go func() {
			defer wg.Done()

			result, err := store.FeedItems().SaveExtractedContentIfEmpty(ctx, items[0].ID, *items[0].URL, fmt.Sprintf("<p>writer %d</p>", i))
			if err != nil {
				t.Errorf("writer %d: %v", i, err)

				return
			}

			if result == nil || result.ExtractedContent == nil {
				t.Errorf("writer %d returned %+v, want an item with extracted content", i, result)

				return
			}

			mu.Lock()
			defer mu.Unlock()

			seen[*result.ExtractedContent] = struct{}{}
		}()
	}

	wg.Wait()

	if len(seen) != 1 {
		t.Fatalf("writers observed %d distinct contents, want 1: %v", len(seen), seen)
	}

	stored, err := store.FeedItems().GetByID(ctx, items[0].ID)
	if err != nil || stored == nil || stored.ExtractedContent == nil {
		t.Fatalf("stored item = %+v, err = %v, want an item with extracted content", stored, err)
	}

	if _, ok := seen[*stored.ExtractedContent]; !ok {
		t.Fatalf("stored content = %q, want the content returned to all writers: %v", *stored.ExtractedContent, seen)
	}
}
