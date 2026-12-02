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
		name      string
		existing  *string
		wantWrote bool
		missing   bool
	}{
		{name: "missing", missing: true},
		{name: "null", existing: nil, wantWrote: true},
		{name: "text", existing: ptr("<p>first</p>"), wantWrote: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newTestStore(t)
			ctx := context.Background()
			if tc.missing {
				_, wrote, err := store.FeedItems().SaveExtractedContentIfEmpty(ctx, "missing", "<p>x</p>")
				requireCode(t, err, domain.ErrFeedItemNotFound)
				if wrote {
					t.Fatal("wrote = true for a missing item")
				}

				return
			}

			feed := createFeed(t, store, "Example", nil)
			item := domain.FeedItem{
				ID:               domain.NewID(),
				FeedID:           feed.ID,
				URL:              mustURL(t, "https://example.com/items/"+domain.NewID()),
				Title:            "Item",
				ExtractedContent: tc.existing,
			}

			seedFeedItems(t, store, feed, []domain.FeedItem{item})

			if err := store.FeedItems().SetRead(ctx, item.ID, true); err != nil {
				t.Fatalf("mark item read: %v", err)
			}

			const incoming = "<p>incoming</p>"

			result, wrote, err := store.FeedItems().SaveExtractedContentIfEmpty(ctx, item.ID, incoming)
			if err != nil {
				t.Fatalf("SaveExtractedContentIfEmpty: %v", err)
			}

			want := incoming
			if !tc.wantWrote {
				want = *tc.existing
			}

			if wrote != tc.wantWrote {
				t.Fatalf("wrote = %v, want %v", wrote, tc.wantWrote)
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

func TestFeedItemSaveExtractedContentIfEmptyConcurrentWritersAgree(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeed(t, store, "Example", nil)
	items := addItems(t, store, feed, 1)

	const writers = 8

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		winners int
		seen    = make(map[string]struct{})
	)

	for i := range writers {
		wg.Add(1)

		go func() {
			defer wg.Done()

			result, wrote, err := store.FeedItems().SaveExtractedContentIfEmpty(ctx, items[0].ID, fmt.Sprintf("<p>writer %d</p>", i))
			if err != nil {
				t.Errorf("writer %d: %v", i, err)

				return
			}

			mu.Lock()
			defer mu.Unlock()

			if wrote {
				winners++
			}

			seen[*result.ExtractedContent] = struct{}{}
		}()
	}

	wg.Wait()

	if winners != 1 {
		t.Fatalf("winning writers = %d, want 1", winners)
	}

	if len(seen) != 1 {
		t.Fatalf("writers observed %d distinct contents, want 1: %v", len(seen), seen)
	}
}
