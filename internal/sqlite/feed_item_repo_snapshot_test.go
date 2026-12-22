package sqlite

import (
	"context"
	"slices"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestGroupedFeedItemSnapshots(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	repo := store.FeedItems()
	folder := createFolder(t, store, "News")
	oldest := createFeed(t, store, "Oldest", &folder.ID)
	newest := createFeed(t, store, "Newest", &folder.ID)
	outside := createFeed(t, store, "Outside", nil)
	if err := store.Feeds().UpdateOrder(ctx, oldest.ID, domain.SortOrderOldest); err != nil {
		t.Fatalf("set oldest order: %v", err)
	}

	addSnapshotItems(t, store, oldest, 1, 3, 7)
	addSnapshotItems(t, store, newest, 2, 5, 8)
	addSnapshotItems(t, store, outside, 4, 6)
	if err := repo.SetRead(ctx, fixedTestID(7), true); err != nil {
		t.Fatalf("mark newest item in oldest feed read: %v", err)
	}

	params := domain.SnapshotParams{Boundary: fixedTestID(7)}
	all, err := repo.SnapshotAll(ctx, params)
	requireFeedItemGroups(t, all, err,
		domain.FeedItemGroup{FeedID: newest.ID, IDs: snapshotTestIDs(5, 2)},
		domain.FeedItemGroup{FeedID: oldest.ID, IDs: snapshotTestIDs(1, 3, 7)},
		domain.FeedItemGroup{FeedID: outside.ID, IDs: snapshotTestIDs(6, 4)},
	)

	params.Unread = true
	folderGroups, err := repo.SnapshotByFolder(ctx, folder.ID, params)
	requireFeedItemGroups(t, folderGroups, err,
		domain.FeedItemGroup{FeedID: newest.ID, IDs: snapshotTestIDs(5, 2)},
		domain.FeedItemGroup{FeedID: oldest.ID, IDs: snapshotTestIDs(1, 3)},
	)

	unread, err := repo.SnapshotAll(ctx, params)
	requireFeedItemGroups(t, unread, err,
		domain.FeedItemGroup{FeedID: newest.ID, IDs: snapshotTestIDs(5, 2)},
		domain.FeedItemGroup{FeedID: oldest.ID, IDs: snapshotTestIDs(1, 3)},
		domain.FeedItemGroup{FeedID: outside.ID, IDs: snapshotTestIDs(6, 4)},
	)

	missing, err := repo.SnapshotByFolder(ctx, "missing", params)
	requireFeedItemGroups(t, missing, err)

	params.Keep = fixedTestID(7)
	kept, err := repo.SnapshotByFolder(ctx, folder.ID, params)
	requireFeedItemGroups(t, kept, err,
		domain.FeedItemGroup{FeedID: newest.ID, IDs: snapshotTestIDs(5, 2)},
		domain.FeedItemGroup{FeedID: oldest.ID, IDs: snapshotTestIDs(1, 3, 7)},
	)

	params.Keep = fixedTestID(8)
	beyondBoundary, err := repo.SnapshotAll(ctx, params)
	requireFeedItemGroups(t, beyondBoundary, err, unread...)
}

func TestFeedItemSnapshotsKeepOnlyTheRequestedReadItem(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	repo := store.FeedItems()
	folder := createFolder(t, store, "News")
	feed := createFeed(t, store, "Example", &folder.ID)
	addSnapshotItems(t, store, feed, 1, 2, 3, 4)
	for _, seq := range []uint64{2, 3} {
		if err := repo.SetRead(ctx, fixedTestID(seq), true); err != nil {
			t.Fatalf("mark item %d read: %v", seq, err)
		}
	}

	params := domain.SnapshotParams{Boundary: fixedTestID(4), Unread: true, Keep: fixedTestID(3)}
	want := domain.FeedItemGroup{FeedID: feed.ID, IDs: snapshotTestIDs(4, 3, 1)}
	all, err := repo.SnapshotAll(ctx, params)
	requireFeedItemGroups(t, all, err, want)
	byFolder, err := repo.SnapshotByFolder(ctx, folder.ID, params)
	requireFeedItemGroups(t, byFolder, err, want)
	byFeed, err := repo.SnapshotByFeed(ctx, feed.ID, domain.SortOrderNewest, params)
	requireFeedItemGroups(t, byFeed, err, want)
}

func TestGroupedFeedItemSnapshotsOrderByTitleAndFeedID(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	folder := createFolder(t, store, "News")
	dueAt := testFeedDueAt
	lowercase := createFeedWithIDDueAt(t, store, fixedTestID(1), "alpha", &folder.ID, dueAt)
	higherID := createFeedWithIDDueAt(t, store, fixedTestID(3), "Zulu", &folder.ID, dueAt)
	lowerID := createFeedWithIDDueAt(t, store, fixedTestID(2), "Zulu", &folder.ID, dueAt)
	addSnapshotItems(t, store, lowercase, 30)
	addSnapshotItems(t, store, higherID, 20)
	addSnapshotItems(t, store, lowerID, 10)

	want := []domain.FeedItemGroup{
		{FeedID: lowerID.ID, IDs: snapshotTestIDs(10)},
		{FeedID: higherID.ID, IDs: snapshotTestIDs(20)},
		{FeedID: lowercase.ID, IDs: snapshotTestIDs(30)},
	}
	params := domain.SnapshotParams{Boundary: fixedTestID(30)}
	all, err := store.FeedItems().SnapshotAll(ctx, params)
	requireFeedItemGroups(t, all, err, want...)
	folderGroups, err := store.FeedItems().SnapshotByFolder(ctx, folder.ID, params)
	requireFeedItemGroups(t, folderGroups, err, want...)
}

func TestSingleFeedItemSnapshot(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	repo := store.FeedItems()
	feed := createFeed(t, store, "Example", nil)
	addSnapshotItems(t, store, feed, 1, 2, 3, 4)
	if err := repo.SetRead(ctx, fixedTestID(2), true); err != nil {
		t.Fatalf("mark item read: %v", err)
	}

	params := domain.SnapshotParams{Boundary: fixedTestID(3)}
	newest, err := repo.SnapshotByFeed(ctx, feed.ID, domain.SortOrderNewest, params)
	requireFeedItemGroups(t, newest, err, domain.FeedItemGroup{FeedID: feed.ID, IDs: snapshotTestIDs(3, 2, 1)})
	oldest, err := repo.SnapshotByFeed(ctx, feed.ID, domain.SortOrderOldest, params)
	requireFeedItemGroups(t, oldest, err, domain.FeedItemGroup{FeedID: feed.ID, IDs: snapshotTestIDs(1, 2, 3)})
	params.Unread = true
	unread, err := repo.SnapshotByFeed(ctx, feed.ID, domain.SortOrderOldest, params)
	requireFeedItemGroups(t, unread, err, domain.FeedItemGroup{FeedID: feed.ID, IDs: snapshotTestIDs(1, 3)})
	params.Keep = fixedTestID(2)
	kept, err := repo.SnapshotByFeed(ctx, feed.ID, domain.SortOrderOldest, params)
	requireFeedItemGroups(t, kept, err, domain.FeedItemGroup{FeedID: feed.ID, IDs: snapshotTestIDs(1, 2, 3)})
	missing, err := repo.SnapshotByFeed(ctx, "missing", domain.SortOrderNewest, params)
	requireFeedItemGroups(t, missing, err)
}

func TestFeedItemSnapshotOverflow(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	folder := createFolder(t, store, "News")
	feed := createFeed(t, store, "Example", &folder.ID)
	seedFeedItemRows(t, store.WriteDB(), feed.ID, domain.ListSnapshotLimit+1)

	repo := store.FeedItems()
	params := domain.SnapshotParams{Boundary: maxTestBoundary}
	groups, err := repo.SnapshotAll(ctx, params)
	requireCode(t, err, domain.ErrFeedItemRepositoryError)
	if groups != nil {
		t.Error("SnapshotAll returned non-nil groups on overflow")
	}

	groups, err = repo.SnapshotByFolder(ctx, folder.ID, params)
	requireCode(t, err, domain.ErrFeedItemRepositoryError)
	if groups != nil {
		t.Error("SnapshotByFolder returned non-nil groups on overflow")
	}

	groups, err = repo.SnapshotByFeed(ctx, feed.ID, domain.SortOrderNewest, params)
	requireCode(t, err, domain.ErrFeedItemRepositoryError)
	if groups != nil {
		t.Error("SnapshotByFeed returned non-nil groups on overflow")
	}
}

func requireFeedItemGroups(t *testing.T, got []domain.FeedItemGroup, err error, want ...domain.FeedItemGroup) {
	t.Helper()

	if err != nil || got == nil || !slices.EqualFunc(got, want, func(a, b domain.FeedItemGroup) bool {
		return a.FeedID == b.FeedID && slices.Equal(a.IDs, b.IDs)
	}) {
		t.Fatalf("snapshot returned %+v, err %v, want %+v", got, err, want)
	}
}
