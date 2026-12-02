package sqlite

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestFeedRepoReadsRefreshStateFromSchedule(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeed(t, store, "Example", nil)
	succeededAt := refreshAt(5)

	_, err := store.WriteDB().ExecContext(
		ctx,
		`UPDATE feed_schedule SET last_success_at = ?, consecutive_failures = 7, last_error = 'stored' WHERE feed_id = ?`,
		timeToMillis(succeededAt),
		feed.ID,
	)
	if err != nil {
		t.Fatalf("write schedule: %v", err)
	}

	requireFeedState(t, store, feed, &succeededAt, 7, ptr("stored"))

	listed, err := store.Feeds().List(ctx)
	if err != nil || len(listed) != 1 {
		t.Fatalf("list feeds: (%v, %v)", listed, err)
	}

	requireRefreshState(t, listed[0], &succeededAt, 7, ptr("stored"))

	_, exported, err := store.Feeds().ExportOPML(ctx)
	if err != nil || len(exported) != 1 {
		t.Fatalf("export feeds: (%v, %v)", exported, err)
	}

	requireRefreshState(t, exported[0], &succeededAt, 7, ptr("stored"))

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed_refresh`); got != 0 {
		t.Fatalf("feed_refresh rows = %d, want 0: the state must not come from history", got)
	}
}

func TestFeedRepoRefreshOutcomesUpdateAggregates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		history       []refreshOutcome
		wantUpdatedAt *time.Time
		wantFailures  int
		wantLastError *string
	}{
		{name: "no refreshes"},
		{
			name:          "failures only",
			history:       []refreshOutcome{refreshFailed("e1", refreshAt(1)), refreshFailed("e2", refreshAt(2))},
			wantFailures:  2,
			wantLastError: ptr("e2"),
		},
		{
			name:          "failures after a success",
			history:       []refreshOutcome{refreshSucceeded(refreshAt(1)), refreshFailed("e2", refreshAt(2)), refreshFailed("e3", refreshAt(3))},
			wantUpdatedAt: ptrTime(refreshAt(1)),
			wantFailures:  2,
			wantLastError: ptr("e3"),
		},
		{
			name:          "success resets earlier failures",
			history:       []refreshOutcome{refreshFailed("e1", refreshAt(1)), refreshFailed("e2", refreshAt(2)), refreshSucceeded(refreshAt(3))},
			wantUpdatedAt: ptrTime(refreshAt(3)),
		},
		{
			name:          "only failures after the newest success count",
			history:       []refreshOutcome{refreshFailed("e1", refreshAt(1)), refreshSucceeded(refreshAt(2)), refreshFailed("e2", refreshAt(3)), refreshSucceeded(refreshAt(4)), refreshFailed("e3", refreshAt(5))},
			wantUpdatedAt: ptrTime(refreshAt(4)),
			wantFailures:  1,
			wantLastError: ptr("e3"),
		},
		{
			name:          "updated at is the newest success",
			history:       []refreshOutcome{refreshSucceeded(refreshAt(1)), refreshSucceeded(refreshAt(2))},
			wantUpdatedAt: ptrTime(refreshAt(2)),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := newTestStore(t)
			feed := createFeed(t, store, "Example", nil)

			for _, outcome := range tc.history {
				recordRefresh(t, store, feed, outcome)
			}

			requireFeedState(t, store, feed, tc.wantUpdatedAt, tc.wantFailures, tc.wantLastError)

			listed, err := store.Feeds().List(context.Background())
			if err != nil || len(listed) != 1 {
				t.Fatalf("list feeds: (%v, %v)", listed, err)
			}

			requireRefreshState(t, listed[0], tc.wantUpdatedAt, tc.wantFailures, tc.wantLastError)
		})
	}
}

func TestFeedRepoSucceedRefreshResetsFailuresAndSchedulesNext(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeed(t, store, "Example", nil)

	recordFailure(t, store, feed, "e1", refreshAt(1))
	recordFailure(t, store, feed, "e2", refreshAt(2))
	requireFeedState(t, store, feed, nil, 2, ptr("e2"))

	attemptID := startRefresh(t, store, feed, refreshAt(59))
	nextAt := refreshAt(90)
	err := store.Feeds().SucceedRefresh(ctx, attemptID, feed.ID, domain.FeedSyncMeta{Title: "Example"}, nil, refreshAt(60), nextAt)
	if err != nil {
		t.Fatalf("succeed refresh: %v", err)
	}

	requireFeedState(t, store, feed, ptrTime(refreshAt(60)), 0, nil)
	requireNextRefreshAt(t, store, feed, nextAt)

	finished := queryStrings(t, store.ReadDB(), `SELECT status || ':' || COALESCE(error, 'none') || ':' || finished_at FROM feed_refresh WHERE id = ?`, attemptID)
	if want := []string{fmt.Sprintf("succeeded:none:%d", timeToMillis(refreshAt(60)))}; !slices.Equal(finished, want) {
		t.Fatalf("attempt row = %v, want %v", finished, want)
	}
}

func TestFeedRepoFailRefreshCountsFailureAndKeepsLastSuccess(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeed(t, store, "Example", nil)

	recordSuccess(t, store, feed, refreshAt(1))

	attemptID := startRefresh(t, store, feed, refreshAt(59))
	nextAt := refreshAt(90)
	if err := store.Feeds().FailRefresh(ctx, attemptID, feed.ID, "boom", refreshAt(60), nextAt); err != nil {
		t.Fatalf("fail refresh: %v", err)
	}

	requireFeedState(t, store, feed, ptrTime(refreshAt(1)), 1, ptr("boom"))
	requireNextRefreshAt(t, store, feed, nextAt)

	finished := queryStrings(t, store.ReadDB(), `SELECT status || ':' || error || ':' || finished_at FROM feed_refresh WHERE id = ?`, attemptID)
	if want := []string{fmt.Sprintf("failed:boom:%d", timeToMillis(refreshAt(60)))}; !slices.Equal(finished, want) {
		t.Fatalf("attempt row = %v, want %v", finished, want)
	}
}

func TestFeedRepoFailRefreshSanitizesError(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	feed := createFeed(t, store, "Example", nil)

	recordFailure(t, store, feed, "refresh failed for https://user:secret@example.com/feed.xml", testFeedDueAt)

	got, err := store.Feeds().GetByID(context.Background(), feed.ID)
	if err != nil || got == nil {
		t.Fatalf("get feed: (%v, %v)", got, err)
	}

	if got.LastError == nil || *got.LastError != "refresh failed for https://example.com/feed.xml" {
		t.Fatalf("last error = %v, want the credentials stripped", got.LastError)
	}

	history := queryStrings(t, store.ReadDB(), `SELECT error FROM feed_refresh WHERE feed_id = ?`, feed.ID)
	if want := []string{"refresh failed for https://example.com/feed.xml"}; !slices.Equal(history, want) {
		t.Fatalf("stored attempt errors = %v, want %v", history, want)
	}
}

func TestFeedRepoFinishForDeletedFeedIsIgnored(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeedDueAt(t, store, "Deleted", nil, refreshAt(0))

	claimed, attemptID := claimDue(t, store, refreshAt(1))
	requireClaimed(t, claimed, feed)

	if err := store.Feeds().Delete(ctx, feed.ID); err != nil {
		t.Fatalf("delete feed: %v", err)
	}

	items := []domain.ParsedFeedEntry{{URL: mustURL(t, "https://example.com/a"), Title: "A"}}
	err := store.Feeds().SucceedRefresh(ctx, attemptID, feed.ID, domain.FeedSyncMeta{Title: "Gone"}, items, refreshAt(2), refreshAt(32))
	if err != nil {
		t.Fatalf("succeed refresh for deleted feed: %v", err)
	}

	if err := store.Feeds().FailRefresh(ctx, attemptID, feed.ID, "boom", refreshAt(2), refreshAt(32)); err != nil {
		t.Fatalf("fail refresh for deleted feed: %v", err)
	}

	if err := store.Feeds().ReleaseRefresh(ctx, attemptID, feed.ID); err != nil {
		t.Fatalf("release refresh for deleted feed: %v", err)
	}

	if got := countRows(t, store, `SELECT (SELECT COUNT(*) FROM feed_refresh) + (SELECT COUNT(*) FROM feed_item) + (SELECT COUNT(*) FROM feed_schedule)`); got != 0 {
		t.Fatalf("rows written for a deleted feed = %d, want 0", got)
	}
}

func TestFeedRepoFinishReplayHasNoSecondEffect(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeedDueAt(t, store, "Example", nil, refreshAt(0))

	claimed, attemptID := claimDue(t, store, refreshAt(1))
	requireClaimed(t, claimed, feed)

	if err := store.Settings().UpdateRetention(ctx, 1); err != nil {
		t.Fatalf("update retention: %v", err)
	}

	first := []domain.ParsedFeedEntry{{URL: mustURL(t, "https://example.com/first"), Title: "First"}}
	err := store.Feeds().SucceedRefresh(ctx, attemptID, feed.ID, domain.FeedSyncMeta{Title: "First sync"}, first, refreshAt(2), refreshAt(32))
	if err != nil {
		t.Fatalf("succeed refresh: %v", err)
	}

	second := []domain.ParsedFeedEntry{{URL: mustURL(t, "https://example.com/second"), Title: "Second"}}
	err = store.Feeds().SucceedRefresh(ctx, attemptID, feed.ID, domain.FeedSyncMeta{Title: "Second sync"}, second, refreshAt(3), refreshAt(33))
	if err != nil {
		t.Fatalf("replay succeed refresh: %v", err)
	}

	if err := store.Feeds().FailRefresh(ctx, attemptID, feed.ID, "late failure", refreshAt(4), refreshAt(34)); err != nil {
		t.Fatalf("fail after succeed: %v", err)
	}

	got, err := store.Feeds().GetByID(ctx, feed.ID)
	if err != nil || got == nil {
		t.Fatalf("get feed: (%v, %v)", got, err)
	}

	if got.Title != "First sync" {
		t.Fatalf("title = %q, want the first sync kept", got.Title)
	}

	requireRefreshState(t, *got, ptrTime(refreshAt(2)), 0, nil)
	requireNextRefreshAt(t, store, feed, refreshAt(32))

	stored := queryStrings(t, store.ReadDB(), `SELECT title FROM feed_item WHERE feed_id = ?`, feed.ID)
	if want := []string{"First"}; !slices.Equal(stored, want) {
		t.Fatalf("stored items = %v, want %v", stored, want)
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed_refresh WHERE feed_id = ? AND status = 'succeeded'`, feed.ID); got != 1 {
		t.Fatalf("succeeded rows = %d, want 1", got)
	}

	if got := countRefreshRows(t, store, feed, "failed"); got != 0 {
		t.Fatalf("failed rows = %d, want 0", got)
	}
}

func TestFeedRepoFinishRequiresTheRunningAttemptOfTheFeed(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	owner := createFeedDueAt(t, store, "Owner", nil, refreshAt(0))
	other := createFeedDueAt(t, store, "Other", nil, refreshAt(0))
	attemptID := startRefresh(t, store, owner, refreshAt(1))

	wrongFeed := store.Feeds().FailRefresh(ctx, attemptID, other.ID, "boom", refreshAt(2), refreshAt(32))
	unknownAttempt := store.Feeds().FailRefresh(ctx, domain.NewID(), owner.ID, "boom", refreshAt(2), refreshAt(32))
	if wrongFeed != nil || unknownAttempt != nil {
		t.Fatalf("mismatched finish errors = (%v, %v), want none", wrongFeed, unknownAttempt)
	}

	for _, feed := range []domain.Feed{owner, other} {
		requireFeedState(t, store, feed, nil, 0, nil)
		requireNextRefreshAt(t, store, feed, refreshAt(0))
	}

	if got := countRefreshRows(t, store, owner, "running"); got != 1 {
		t.Fatalf("running rows of the owner = %d, want the attempt untouched", got)
	}
}

func TestFeedRepoSucceedRefreshUsesRetentionAtCommit(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeed(t, store, "Example", nil)
	other := createFeed(t, store, "Other", nil)
	stored := addItems(t, store, feed, 3)
	otherItems := addItems(t, store, other, 2)
	attemptID := startRefresh(t, store, feed, refreshAt(1))

	entries := []domain.ParsedFeedEntry{
		{URL: mustURL(t, "https://example.com/new-top"), Title: "New top"},
		{URL: stored[2].URL, Title: "Duplicate of stored top"},
		{URL: stored[0].URL, Title: "Previously oldest"},
	}

	if err := store.Settings().UpdateRetention(ctx, 2); err != nil {
		t.Fatalf("lower retention after parsing: %v", err)
	}

	meta := domain.FeedSyncMeta{Title: feed.Title}
	if err := store.Feeds().SucceedRefresh(ctx, attemptID, feed.ID, meta, entries, refreshAt(2), refreshAt(32)); err != nil {
		t.Fatalf("succeed refresh: %v", err)
	}

	urls := queryStrings(t, store.ReadDB(), `SELECT url FROM feed_item WHERE feed_id = ? ORDER BY id DESC`, feed.ID)
	if want := []string{entries[0].URL.Raw(), entries[1].URL.Raw()}; !slices.Equal(urls, want) {
		t.Fatalf("retained URLs = %v, want %v", urls, want)
	}

	if got := itemIDs(loadTestFeedItems(t, store, other.ID)); !slices.Equal(got, []string{otherItems[1].ID, otherItems[0].ID}) {
		t.Fatalf("other feed items = %v, want both unchanged", got)
	}
}

func TestFeedRepoSucceedRefreshIsAtomic(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeedDueAt(t, store, "Example", nil, refreshAt(0))

	claimed, attemptID := claimDue(t, store, refreshAt(1))
	requireClaimed(t, claimed, feed)

	if _, err := store.WriteDB().ExecContext(
		ctx,
		`CREATE TRIGGER fail_schedule_update BEFORE UPDATE ON feed_schedule BEGIN SELECT RAISE(ABORT, 'boom'); END;`,
	); err != nil {
		t.Fatalf("create trigger: %v", err)
	}

	items := []domain.ParsedFeedEntry{{URL: mustURL(t, "https://example.com/a"), Title: "A"}}
	meta := domain.FeedSyncMeta{Title: "Synced", SiteURL: ptr("https://example.com/")}
	err := store.Feeds().SucceedRefresh(ctx, attemptID, feed.ID, meta, items, refreshAt(2), refreshAt(32))
	requireCode(t, err, domain.ErrFeedRepositoryError)

	got, getErr := store.Feeds().GetByID(ctx, feed.ID)
	if getErr != nil || got == nil {
		t.Fatalf("get feed: (%v, %v)", got, getErr)
	}

	if got.Title != "Example" || got.SiteURL != nil {
		t.Fatalf("feed after failed sync = %+v, want the metadata unchanged", got)
	}

	if count := countRows(t, store, `SELECT COUNT(*) FROM feed_item WHERE feed_id = ?`, feed.ID); count != 0 {
		t.Fatalf("items after failed sync = %d, want 0", count)
	}

	if count := countRefreshRows(t, store, feed, "running"); count != 1 {
		t.Fatalf("running rows after failed sync = %d, want the attempt still running", count)
	}
}

func TestFeedRepoSucceedRefresh(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeed(t, store, "Example", nil)

	startedAt := time.Date(2024, 3, 1, 10, 59, 0, 0, time.UTC)
	finishedAt := time.Date(2024, 3, 1, 11, 0, 0, 0, time.UTC).In(time.FixedZone("plus-two", 2*60*60))
	recordFailure(t, store, feed, "boom", startedAt)

	publishedAt := time.Date(2024, 3, 1, 10, 30, 0, 0, time.UTC)
	entries := []domain.ParsedFeedEntry{
		{URL: mustURL(t, "https://example.com/a"), Title: "A", PublishedAt: &publishedAt},
		{URL: mustURL(t, "https://example.com/b"), Title: "B"},
	}

	meta := domain.FeedSyncMeta{Title: "Synced", SiteURL: ptr("https://example.com/"), IconURL: ptr("https://example.com/icon.png")}
	succeedRefresh(t, store, feed, meta, entries, finishedAt)

	synced, err := store.Feeds().GetByID(ctx, feed.ID)
	if err != nil {
		t.Fatalf("get synced feed: %v", err)
	}

	if synced.Title != "Synced" {
		t.Fatalf("synced title = %q, want Synced", synced.Title)
	}

	if synced.SiteURL == nil || *synced.SiteURL != "https://example.com/" || synced.IconURL == nil || *synced.IconURL != "https://example.com/icon.png" {
		t.Fatalf("synced site/icon = %v/%v", synced.SiteURL, synced.IconURL)
	}

	if synced.UpdatedAt == nil || !synced.UpdatedAt.Equal(finishedAt) {
		t.Fatalf("synced updated at = %v, want %v", synced.UpdatedAt, finishedAt)
	}

	if synced.FailureCount != 0 || synced.LastError != nil {
		t.Fatalf("synced feed failure state = %d/%v, want 0/nil", synced.FailureCount, synced.LastError)
	}

	stored := loadTestFeedItems(t, store, feed.ID)

	if len(stored) != 2 || stored[0].URL != entries[0].URL || stored[1].URL != entries[1].URL {
		t.Fatalf("synced items = %v, want A then B", stored)
	}

	if stored[0].PublishedAt == nil || !stored[0].PublishedAt.Equal(publishedAt) {
		t.Fatalf("stored published at = %v, want %v", stored[0].PublishedAt, publishedAt)
	}

	duplicate := []domain.ParsedFeedEntry{{URL: mustURL(t, "https://example.com/a"), Title: "A again"}}
	succeedRefresh(t, store, feed, domain.FeedSyncMeta{Title: "Synced"}, duplicate, finishedAt.Add(time.Minute))

	cleared, err := store.Feeds().GetByID(ctx, feed.ID)
	if err != nil {
		t.Fatalf("get feed after metadata-less sync: %v", err)
	}

	if cleared.SiteURL != nil || cleared.IconURL != nil {
		t.Fatalf("site/icon after sync without them = %v/%v, want both replaced by nil", cleared.SiteURL, cleared.IconURL)
	}

	afterDuplicate := loadTestFeedItems(t, store, feed.ID)

	if len(afterDuplicate) != 2 {
		t.Fatalf("items after duplicate sync = %d, want 2", len(afterDuplicate))
	}

	if got := afterDuplicate[0]; got.ID != stored[0].ID || got.Title != stored[0].Title || got.URL != stored[0].URL || got.PublishedAt == nil || !got.PublishedAt.Equal(publishedAt) {
		t.Fatalf("duplicate changed original item: %+v", got)
	}

}
