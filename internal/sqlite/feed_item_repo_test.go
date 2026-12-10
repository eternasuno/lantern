package sqlite

import (
	"context"
	"slices"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestFeedItemGetByIDs(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeed(t, store, "Example", nil)
	addSnapshotItems(t, store, feed, 1, 2, 3)

	items, err := store.FeedItems().GetByIDs(ctx, snapshotTestIDs(2, 4, 1, 3))
	if err != nil || !slices.Equal(itemIDs(items), snapshotTestIDs(2, 1, 3)) {
		t.Fatalf("batch returned %v, err %v", itemIDs(items), err)
	}

	empty, err := store.FeedItems().GetByIDs(ctx, snapshotTestIDs(4))
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("missing batch returned %v, err %v", empty, err)
	}
}

func TestFeedItemStoredRefsAndRetention(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeed(t, store, "Example", nil)

	items := []domain.FeedItem{
		{ID: domain.NewID(), URL: mustItemURL(t, "https://example.com/first"), Title: "First"},
		{ID: domain.NewID(), URL: mustItemURL(t, "https://user:secret@example.com/second"), Title: "Second"},
	}
	seedFeedItems(t, store, feed, items)

	refs, err := listStoredRefsByFeed(ctx, store.ReadDB(), feed.ID)
	if err != nil {
		t.Fatalf("list stored refs: %v", err)
	}

	if len(refs) != 2 {
		t.Fatalf("stored refs = %d, want 2", len(refs))
	}

	if refs[0].ID != items[1].ID || refs[0].URL == nil || *refs[0].URL != *items[1].URL {
		t.Fatalf("first stored ref = %+v", refs[0])
	}

	if refs[1].ID != items[0].ID || refs[1].URL == nil || *refs[1].URL != *items[0].URL {
		t.Fatalf("second stored ref = %+v", refs[1])
	}

	if !refs[0].URL.HasCredentials() {
		t.Fatal("stored ref lost its credentials")
	}

	if err := store.Feeds().Delete(ctx, feed.ID); err != nil {
		t.Fatalf("delete feed: %v", err)
	}

	remaining, err := listStoredRefsByFeed(ctx, store.ReadDB(), feed.ID)
	if err != nil {
		t.Fatalf("list stored refs after delete: %v", err)
	}

	if len(remaining) != 0 {
		t.Fatalf("stored refs after delete = %d, want 0", len(remaining))
	}
}
