package sqlite

import (
	"context"
	"fmt"
	"slices"
	"testing"
)

func TestFeedRepoPrunesRefreshHistoryToNewestTen(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	failing := createFeed(t, store, "Failing", nil)
	syncing := createFeed(t, store, "Syncing", nil)
	untouched := createFeed(t, store, "Untouched", nil)

	for i := 1; i <= 3; i++ {
		recordFailure(t, store, untouched, fmt.Sprintf("untouched %d", i), refreshAt(i))
	}

	for i := 1; i <= 12; i++ {
		recordFailure(t, store, failing, fmt.Sprintf("failure %d", i), refreshAt(i))
		recordSuccess(t, store, syncing, refreshAt(i))
	}

	retained := queryStrings(t, store.ReadDB(), `SELECT error FROM feed_refresh WHERE feed_id = ? ORDER BY id`, failing.ID)
	want := []string{"failure 3", "failure 4", "failure 5", "failure 6", "failure 7", "failure 8", "failure 9", "failure 10", "failure 11", "failure 12"}
	if !slices.Equal(retained, want) {
		t.Fatalf("retained failing history = %v, want the newest ten %v", retained, want)
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed_refresh WHERE feed_id = ?`, syncing.ID); got != 10 {
		t.Fatalf("syncing feed history rows = %d, want 10", got)
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed_refresh WHERE feed_id = ?`, untouched.ID); got != 3 {
		t.Fatalf("untouched feed history rows = %d, want 3", got)
	}

	requireFeedState(t, store, failing, nil, 12, ptr("failure 12"))
}

func TestFeedRepoPruneKeepsRunningAttempts(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	feed := createFeed(t, store, "Example", nil)
	running := startRefresh(t, store, feed, refreshAt(0))

	for i := 1; i <= 12; i++ {
		recordFailure(t, store, feed, fmt.Sprintf("failure %d", i), refreshAt(i))
	}

	if got := countRefreshRows(t, store, feed, "running"); got != 1 {
		t.Fatalf("running rows = %d, want the running attempt kept", got)
	}

	if got := countRefreshRows(t, store, feed, "failed"); got != feedRefreshLimit {
		t.Fatalf("failed rows = %d, want the newest %d", got, feedRefreshLimit)
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed_refresh WHERE id = ? AND status = 'running'`, running); got != 1 {
		t.Fatalf("running attempt %q was pruned", running)
	}
}

func TestFeedRepoPruneDoesNotKeepNewestSucceededRefresh(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	feed := createFeed(t, store, "Example", nil)

	recordSuccess(t, store, feed, refreshAt(0))
	for i := 1; i <= 11; i++ {
		recordFailure(t, store, feed, fmt.Sprintf("failure %d", i), refreshAt(i))
	}

	requireFeedState(t, store, feed, ptrTime(refreshAt(0)), 11, ptr("failure 11"))

	if got := countRefreshRows(t, store, feed, "succeeded"); got != 0 {
		t.Fatalf("succeeded rows = %d, want the success pruned with the oldest history", got)
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed_refresh WHERE feed_id = ?`, feed.ID); got != feedRefreshLimit {
		t.Fatalf("history rows = %d, want the newest %d", got, feedRefreshLimit)
	}
}

func TestFeedRepoDeleteCascadesRefreshState(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	deleted := createFeed(t, store, "Deleted", nil)
	kept := createFeed(t, store, "Kept", nil)

	recordFailure(t, store, deleted, "boom", refreshAt(1))
	recordSuccess(t, store, deleted, refreshAt(2))
	recordFailure(t, store, kept, "boom", refreshAt(1))

	if err := store.Feeds().Delete(context.Background(), deleted.ID); err != nil {
		t.Fatalf("delete feed: %v", err)
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed_refresh WHERE feed_id = ?`, deleted.ID); got != 0 {
		t.Fatalf("deleted feed history rows = %d, want 0", got)
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed_schedule WHERE feed_id = ?`, deleted.ID); got != 0 {
		t.Fatalf("deleted feed schedule rows = %d, want 0", got)
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed_refresh WHERE feed_id = ?`, kept.ID); got != 1 {
		t.Fatalf("kept feed history rows = %d, want 1", got)
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed_schedule WHERE feed_id = ?`, kept.ID); got != 1 {
		t.Fatalf("kept feed schedule rows = %d, want 1", got)
	}
}
