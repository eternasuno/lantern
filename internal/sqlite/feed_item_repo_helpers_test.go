package sqlite

import (
	"context"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func snapshotTestIDs(seqs ...uint64) []string {
	ids := make([]string, len(seqs))
	for i, seq := range seqs {
		ids[i] = fixedTestID(seq)
	}

	return ids
}

func addSnapshotItems(t *testing.T, store *Store, feed domain.Feed, seqs ...uint64) {
	t.Helper()

	items := make([]domain.FeedItem, len(seqs))
	for i, id := range snapshotTestIDs(seqs...) {
		items[i] = domain.FeedItem{ID: id, FeedID: feed.ID, URL: mustItemURL(t, "https://example.com/items/"+id), Title: feed.Title}
	}

	seedFeedItems(t, store, feed, items)
}

func loadTestFeedItems(t *testing.T, store *Store, feedID string) []domain.FeedItem {
	t.Helper()

	ctx := context.Background()
	repo := store.FeedItems()
	groups, err := repo.SnapshotByFeed(ctx, feedID, domain.SortOrderNewest, domain.SnapshotParams{Boundary: maxTestBoundary})
	if err != nil {
		t.Fatalf("snapshot feed items: %v", err)
	}

	if len(groups) == 0 {
		return nil
	}

	items, err := repo.GetByIDs(ctx, groups[0].IDs)
	if err != nil {
		t.Fatalf("load feed items: %v", err)
	}

	return items
}
