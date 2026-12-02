package sqlite

import (
	"context"
	"testing"
)

func TestFeedItemMarkIDsReadAndSetUnread(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()

	feed := createFeed(t, store, "Example", nil)
	item := addItems(t, store, feed, 1)[0]

	if err := store.FeedItems().MarkIDsRead(ctx, []string{item.ID, "missing"}); err != nil {
		t.Fatalf("mark ids read: %v", err)
	}

	if err := store.FeedItems().MarkIDsRead(ctx, nil); err != nil {
		t.Fatalf("mark empty ids read: %v", err)
	}

	marked, err := store.FeedItems().GetByID(ctx, item.ID)
	if err != nil {
		t.Fatalf("get marked item: %v", err)
	}

	if marked == nil || !marked.Read {
		t.Fatalf("marked item = %+v, want read", marked)
	}

	if err := store.FeedItems().SetRead(ctx, item.ID, false); err != nil {
		t.Fatalf("mark item unread: %v", err)
	}

	unread, err := store.FeedItems().GetByID(ctx, item.ID)
	if err != nil {
		t.Fatalf("get unread item: %v", err)
	}

	if unread == nil || unread.Read {
		t.Fatalf("unread item = %+v, want unread", unread)
	}

	if err := store.FeedItems().SetRead(ctx, "missing", true); err != nil {
		t.Fatalf("mark missing item read: %v", err)
	}
}

func TestFeedItemReadMarkingBoundary(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()

	folder := createFolder(t, store, "News")
	feedA := createFeed(t, store, "Feed A", &folder.ID)
	feedB := createFeed(t, store, "Feed B", &folder.ID)
	outside := createFeed(t, store, "Outside", nil)

	addSnapshotItems(t, store, feedA, 1, 2, 5)
	addSnapshotItems(t, store, feedB, 3, 6)
	addSnapshotItems(t, store, outside, 4)

	if err := store.FeedItems().SetRead(ctx, fixedTestID(2), true); err != nil {
		t.Fatalf("mark item 2 read: %v", err)
	}

	boundary := fixedTestID(6)
	addSnapshotItems(t, store, feedA, 7)
	addSnapshotItems(t, store, feedB, 8)
	addSnapshotItems(t, store, outside, 9)

	counts, err := store.FeedItems().UnreadCounts(ctx, boundary)
	if err != nil {
		t.Fatalf("bounded unread counts: %v", err)
	}
	if got := unreadCountMap(counts); len(got) != 3 || got[feedA.ID] != 2 || got[feedB.ID] != 2 || got[outside.ID] != 1 {
		t.Fatalf("bounded unread counts = %v", got)
	}

	if err := store.FeedItems().MarkFeedRead(ctx, feedA.ID, boundary); err != nil {
		t.Fatalf("mark feed read: %v", err)
	}
	counts, err = store.FeedItems().UnreadCounts(ctx, boundary)
	if err != nil {
		t.Fatalf("unread counts after feed mark: %v", err)
	}
	if got := unreadCountMap(counts); got[feedA.ID] != 0 || got[feedB.ID] != 2 || got[outside.ID] != 1 {
		t.Fatalf("bounded counts after feed mark = %v", got)
	}

	if err := store.FeedItems().MarkFolderRead(ctx, folder.ID, boundary); err != nil {
		t.Fatalf("mark folder read: %v", err)
	}
	counts, err = store.FeedItems().UnreadCounts(ctx, boundary)
	if err != nil {
		t.Fatalf("unread counts after folder mark: %v", err)
	}
	if got := unreadCountMap(counts); got[feedA.ID] != 0 || got[feedB.ID] != 0 || got[outside.ID] != 1 {
		t.Fatalf("bounded counts after folder mark = %v", got)
	}

	if err := store.FeedItems().MarkAllRead(ctx, boundary); err != nil {
		t.Fatalf("mark all read: %v", err)
	}
	counts, err = store.FeedItems().UnreadCounts(ctx, boundary)
	if err != nil {
		t.Fatalf("unread counts after mark all: %v", err)
	}
	if len(counts) != 0 {
		t.Fatalf("bounded counts after mark all = %v, want empty", counts)
	}

	unbounded, err := store.FeedItems().UnreadCounts(ctx, maxTestBoundary)
	if err != nil {
		t.Fatalf("unbounded unread counts: %v", err)
	}
	if got := unreadCountMap(unbounded); got[feedA.ID] != 1 || got[feedB.ID] != 1 || got[outside.ID] != 1 {
		t.Fatalf("post-boundary items should stay unread, got %v", got)
	}
}
