package sqlite

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestFeedRepoClaimDueRefreshPicksOldestDue(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	late := createFeedDueAt(t, store, "Late", nil, refreshAt(3))
	// Inserted in reverse ID order so only the feed_id tie-break, not insertion
	// order, claims the smaller ID first.
	tied := createFeedWithIDDueAt(t, store, "ffffffff-0000-7000-8000-000000000002", "Tied", nil, refreshAt(1))
	first := createFeedWithIDDueAt(t, store, "ffffffff-0000-7000-8000-000000000001", "First", nil, refreshAt(1))
	middle := createFeedDueAt(t, store, "Middle", nil, refreshAt(2))

	for _, want := range []domain.Feed{first, tied, middle, late} {
		claimed, _ := claimDue(t, store, refreshAt(10))
		requireClaimed(t, claimed, want)
	}

	requireNothingDue(t, store, refreshAt(10))

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed_refresh WHERE status = 'running'`); got != 4 {
		t.Fatalf("running rows = %d, want one per claimed feed", got)
	}
}

func TestFeedRepoClaimDueRefreshSkipsNotDue(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)

	requireNothingDue(t, store, refreshAt(10))

	feed := createFeedDueAt(t, store, "Example", nil, refreshAt(10))

	requireNothingDue(t, store, refreshAt(9))

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed_refresh`); got != 0 {
		t.Fatalf("attempt rows after unsuccessful claims = %d, want 0", got)
	}

	claimed, _ := claimDue(t, store, refreshAt(10))
	requireClaimed(t, claimed, feed)
}

func TestFeedRepoClaimDueRefreshSkipsFeedsWithRunningAttempt(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	running := createFeedDueAt(t, store, "Running", nil, refreshAt(0))
	waiting := createFeedDueAt(t, store, "Waiting", nil, refreshAt(1))

	claimed, _ := claimDue(t, store, refreshAt(5))
	requireClaimed(t, claimed, running)

	claimed, _ = claimDue(t, store, refreshAt(5))
	requireClaimed(t, claimed, waiting)

	requireNothingDue(t, store, refreshAt(5))
}

func TestFeedRepoClaimDueRefreshRecordsRunningAttempt(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	feed := createFeedDueAt(t, store, "Example", nil, refreshAt(0))

	recordFailure(t, store, feed, "boom", refreshAt(1))

	claimedAt := refreshAt(40)
	claimed, attemptID := claimDue(t, store, claimedAt)
	requireClaimed(t, claimed, feed)
	requireRefreshState(t, *claimed, nil, 1, ptr("boom"))

	requireNextRefreshAt(t, store, feed, refreshAt(1).Add(testRefreshInterval))
	requireFeedState(t, store, feed, nil, 1, ptr("boom"))

	running := queryStrings(t, store.ReadDB(), `SELECT id || ':' || status || ':' || started_at || ':' || COALESCE(finished_at, 'null') FROM feed_refresh WHERE status = 'running'`)
	if want := []string{fmt.Sprintf("%s:running:%d:null", attemptID, timeToMillis(claimedAt))}; !slices.Equal(running, want) {
		t.Fatalf("running rows = %v, want %v", running, want)
	}
}

func TestFeedRepoClaimDueRefreshWaitsForScheduledTimeAfterFinish(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	feed := createFeedDueAt(t, store, "Example", nil, refreshAt(0))

	claimed, attemptID := claimDue(t, store, refreshAt(1))
	requireClaimed(t, claimed, feed)

	err := store.Feeds().SucceedRefresh(context.Background(), attemptID, feed.ID, domain.FeedSyncMeta{Title: "Example"}, nil, refreshAt(2), refreshAt(32))
	if err != nil {
		t.Fatalf("succeed refresh: %v", err)
	}

	requireNothingDue(t, store, refreshAt(31))

	claimed, _ = claimDue(t, store, refreshAt(32))
	requireClaimed(t, claimed, feed)
}

func TestFeedRepoReleaseRefreshLeavesFeedDueAndAggregatesUnchanged(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeedDueAt(t, store, "Example", nil, refreshAt(0))

	recordSuccess(t, store, feed, refreshAt(1))

	nextAt := refreshAt(1).Add(testRefreshInterval)
	claimedAt := nextAt.Add(time.Minute)
	claimed, attemptID := claimDue(t, store, claimedAt)
	requireClaimed(t, claimed, feed)

	if err := store.Feeds().ReleaseRefresh(ctx, attemptID, feed.ID); err != nil {
		t.Fatalf("release refresh: %v", err)
	}

	if got := countRefreshRows(t, store, feed, "running"); got != 0 {
		t.Fatalf("running rows after release = %d, want 0", got)
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed_refresh WHERE feed_id = ?`, feed.ID); got != 1 {
		t.Fatalf("history rows after release = %d, want only the earlier success", got)
	}

	requireFeedState(t, store, feed, ptrTime(refreshAt(1)), 0, nil)
	requireNextRefreshAt(t, store, feed, nextAt)

	again, secondAttemptID := claimDue(t, store, claimedAt)
	requireClaimed(t, again, feed)

	if err := store.Feeds().FailRefresh(ctx, secondAttemptID, feed.ID, "boom", claimedAt, claimedAt.Add(testRefreshInterval)); err != nil {
		t.Fatalf("fail refresh: %v", err)
	}

	if err := store.Feeds().ReleaseRefresh(ctx, secondAttemptID, feed.ID); err != nil {
		t.Fatalf("release finished attempt: %v", err)
	}

	if got := countRefreshRows(t, store, feed, "failed"); got != 1 {
		t.Fatalf("failed rows after releasing a finished attempt = %d, want the outcome kept", got)
	}
}

func TestFeedRepoRecoverRunningRefreshes(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	full := createFeedDueAt(t, store, "Full", nil, refreshAt(0))
	fresh := createFeedDueAt(t, store, "Fresh", nil, refreshAt(0))
	finished := createFeedDueAt(t, store, "Finished", nil, refreshAt(0))

	for i := 1; i <= feedRefreshLimit; i++ {
		recordFailure(t, store, full, fmt.Sprintf("failure %d", i), refreshAt(i))
	}

	recordSuccess(t, store, finished, refreshAt(1))

	fullNext := nextRefreshAt(t, store, full)
	startRefresh(t, store, full, refreshAt(100))
	startRefresh(t, store, fresh, refreshAt(100))

	recoveredAt := refreshAt(101)
	for range 2 {
		if err := store.Feeds().RecoverRunningRefreshes(ctx, recoveredAt); err != nil {
			t.Fatalf("recover running refreshes: %v", err)
		}

		requireRecoveredRefreshes(t, store, full, fresh, recoveredAt)
		requireFeedState(t, store, finished, ptrTime(refreshAt(1)), 0, nil)
		requireNextRefreshAt(t, store, full, fullNext)
		requireNextRefreshAt(t, store, fresh, refreshAt(0))
	}

	claimed, _ := claimDue(t, store, refreshAt(102))
	requireClaimed(t, claimed, fresh)
}

func requireRecoveredRefreshes(t *testing.T, store *Store, full, fresh domain.Feed, recoveredAt time.Time) {
	t.Helper()

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed_refresh WHERE status = 'running'`); got != 0 {
		t.Fatalf("running rows after recovery = %d, want 0", got)
	}

	interrupted := queryStrings(t, store.ReadDB(), `SELECT error || ':' || finished_at FROM feed_refresh WHERE feed_id = ? AND status = 'failed' ORDER BY id DESC LIMIT 1`, full.ID)
	if want := []string{fmt.Sprintf("interrupted:%d", timeToMillis(recoveredAt))}; !slices.Equal(interrupted, want) {
		t.Fatalf("newest attempt of the full feed = %v, want %v", interrupted, want)
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed_refresh WHERE feed_id = ?`, full.ID); got != feedRefreshLimit {
		t.Fatalf("full feed history rows = %d, want pruned to %d", got, feedRefreshLimit)
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed_refresh WHERE feed_id = ? AND error = 'failure 1'`, full.ID); got != 0 {
		t.Fatalf("oldest attempt of the full feed survived the pruning")
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed_refresh WHERE feed_id = ? AND status = 'failed' AND error = 'interrupted'`, fresh.ID); got != 1 {
		t.Fatalf("interrupted rows of the fresh feed = %d, want 1", got)
	}

	requireFeedState(t, store, full, nil, feedRefreshLimit, ptr(fmt.Sprintf("failure %d", feedRefreshLimit)))
	requireFeedState(t, store, fresh, nil, 0, nil)
}

func TestFeedRepoRequestRefresh(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	now := refreshAt(5)

	if err := store.Feeds().RequestRefresh(ctx, "missing", now); err != nil {
		t.Fatalf("request refresh of a missing feed: %v", err)
	}

	waiting := createFeedDueAt(t, store, "Waiting", nil, refreshAt(0))
	recordSuccess(t, store, waiting, refreshAt(1))
	overdue := createFeedDueAt(t, store, "Overdue", nil, refreshAt(2))
	running := createFeedDueAt(t, store, "Running", nil, refreshAt(0))
	startRefresh(t, store, running, refreshAt(1))

	for _, feed := range []domain.Feed{waiting, overdue, running} {
		if err := store.Feeds().RequestRefresh(ctx, feed.ID, now); err != nil {
			t.Fatalf("request refresh of feed %q: %v", feed.Title, err)
		}
	}

	requireNextRefreshAt(t, store, waiting, now)
	requireNextRefreshAt(t, store, overdue, refreshAt(2))
	requireNextRefreshAt(t, store, running, refreshAt(0))

	claimed, _ := claimDue(t, store, now)
	requireClaimed(t, claimed, overdue)

	claimed, _ = claimDue(t, store, now)
	requireClaimed(t, claimed, waiting)

	requireNothingDue(t, store, now)
}
