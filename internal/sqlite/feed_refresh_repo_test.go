package sqlite

import (
	"context"
	"fmt"
	"reflect"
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
		succeededAt.UnixMilli(),
		feed.ID,
	)
	if err != nil {
		t.Fatalf("write schedule: %v", err)
	}

	requireFeedState(t, store, feed, &succeededAt, 7, new("stored"))

	listed, err := store.Feeds().List(ctx)
	if err != nil || len(listed) != 1 {
		t.Fatalf("list feeds: (%v, %v)", listed, err)
	}

	requireRefreshState(t, listed[0], &succeededAt, 7, new("stored"))

	_, exported, err := store.Feeds().ExportOPML(ctx)
	if err != nil || len(exported) != 1 {
		t.Fatalf("export feeds: (%v, %v)", exported, err)
	}

	requireRefreshState(t, exported[0], &succeededAt, 7, new("stored"))

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed_refresh`); got != 0 {
		t.Fatalf("feed_refresh rows = %d, want 0: the state must not come from history", got)
	}
}

func TestFeedRepoSucceedRefreshResetsFailuresAndSchedulesNext(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeed(t, store, "Example", nil)

	recordFailure(t, store, feed, "e1", refreshAt(1))
	recordFailure(t, store, feed, "e2", refreshAt(2))
	requireFeedState(t, store, feed, nil, 2, new("e2"))

	attemptID := startRefresh(t, store, feed, refreshAt(59))
	nextAt := refreshAt(90)
	err := store.Feeds().SucceedRefresh(ctx, attemptID, feed.ID, domain.FeedSyncMeta{Title: "Example"}, nil, refreshAt(60), nextAt)
	if err != nil {
		t.Fatalf("succeed refresh: %v", err)
	}

	requireFeedState(t, store, feed, new(refreshAt(60)), 0, nil)
	requireNextRefreshAt(t, store, feed, nextAt)

	finished := queryStrings(t, store.ReadDB(), `SELECT status || ':' || COALESCE(error, 'none') || ':' || finished_at FROM feed_refresh WHERE id = ?`, attemptID)
	if want := []string{fmt.Sprintf("succeeded:none:%d", refreshAt(60).UnixMilli())}; !slices.Equal(finished, want) {
		t.Fatalf("attempt row = %v, want %v", finished, want)
	}

	secondSuccessAt := refreshAt(91)
	recordSuccess(t, store, feed, secondSuccessAt)
	requireFeedState(t, store, feed, &secondSuccessAt, 0, nil)

	recordFailure(t, store, feed, "before latest success", refreshAt(122))
	latestSuccessAt := refreshAt(153)
	recordSuccess(t, store, feed, latestSuccessAt)
	recordFailure(t, store, feed, "after latest success", refreshAt(184))
	requireFeedState(t, store, feed, &latestSuccessAt, 1, new("after latest success"))
}

func TestFeedRepoSucceedRefreshReplacesValidators(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	feed := createFeed(t, store, "Example", nil)
	validators := domain.FeedValidators{ETag: new(`W/"v1"`), LastModified: new("Wed, 01 May 2024 08:00:00 GMT")}
	succeedRefresh(t, store, feed, domain.FeedSyncMeta{Title: feed.Title, Validators: validators}, nil, refreshAt(0))

	_, attemptID := claimWithValidators(t, store, refreshAt(30), feed, validators)
	err := store.Feeds().SucceedRefresh(context.Background(), attemptID, feed.ID, domain.FeedSyncMeta{Title: feed.Title}, nil, refreshAt(31), refreshAt(61))
	if err != nil {
		t.Fatalf("succeed without validators: %v", err)
	}

	claimWithValidators(t, store, refreshAt(61), feed, domain.FeedValidators{})
}

func TestFeedRepoUnchangedRefreshAfterFailurePreservesImportedFeed(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	feed := createFeed(t, store, "Example", nil)
	meta := domain.FeedSyncMeta{
		Title:      "Imported",
		SiteURL:    new("https://example.com/"),
		IconURL:    new("https://example.com/icon.png"),
		Validators: domain.FeedValidators{ETag: new(`"v2"`), LastModified: new("Wed, 01 May 2024 08:00:00 GMT")},
	}
	succeedRefresh(t, store, feed, meta, nil, refreshAt(0))
	seedFeedItems(t, store, feed, []domain.FeedItem{
		{ID: fixedTestID(1), Title: "Read", Read: true, Content: new("Body")},
		{ID: fixedTestID(2), Title: "Unread"},
	})
	before := loadTestFeedItems(t, store, feed.ID)
	recordFailure(t, store, feed, "timeout", refreshAt(31))
	requireFeedState(t, store, feed, new(refreshAt(0)), 1, new("timeout"))

	_, attemptID := claimWithValidators(t, store, refreshAt(61), feed, meta.Validators)
	finishedAt, nextAt := refreshAt(62), refreshAt(99)
	if err := store.Feeds().SucceedUnchangedRefresh(context.Background(), attemptID, feed.ID, finishedAt, nextAt); err != nil {
		t.Fatalf("succeed unchanged refresh: %v", err)
	}

	finished := queryStrings(t, store.ReadDB(), `SELECT id FROM feed_refresh WHERE id = ? AND status = ? AND error IS NULL AND finished_at = ?`, attemptID, domain.FeedRefreshSucceeded, finishedAt.UnixMilli())
	if !slices.Equal(finished, []string{attemptID}) {
		t.Fatalf("successful attempts at %v = %v, want [%s]", finishedAt, finished, attemptID)
	}

	requireNextRefreshAt(t, store, feed, nextAt)
	got, _ := claimWithValidators(t, store, nextAt, feed, meta.Validators)
	requireRefreshState(t, got, &finishedAt, 0, nil)
	if got.Title != meta.Title || !reflect.DeepEqual(got.SiteURL, meta.SiteURL) || !reflect.DeepEqual(got.IconURL, meta.IconURL) {
		t.Fatalf("feed metadata changed: %+v, want %+v", got, meta)
	}

	if after := loadTestFeedItems(t, store, feed.ID); !reflect.DeepEqual(after, before) {
		t.Fatalf("items after unchanged refresh = %+v, want %+v", after, before)
	}
}

func TestFeedRepoFailRefreshCountsFailureAndKeepsLastSuccess(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeed(t, store, "Example", nil)

	recordSuccess(t, store, feed, refreshAt(1))
	recordFailure(t, store, feed, "earlier failure", refreshAt(32))

	attemptID := startRefresh(t, store, feed, refreshAt(62))
	finishedAt := refreshAt(63)
	nextAt := refreshAt(93)
	if err := store.Feeds().FailRefresh(ctx, attemptID, feed.ID, "boom", finishedAt, nextAt); err != nil {
		t.Fatalf("fail refresh: %v", err)
	}

	requireFeedState(t, store, feed, new(refreshAt(1)), 2, new("boom"))
	requireNextRefreshAt(t, store, feed, nextAt)

	finished := queryStrings(t, store.ReadDB(), `SELECT status || ':' || error || ':' || finished_at FROM feed_refresh WHERE id = ?`, attemptID)
	if want := []string{fmt.Sprintf("failed:boom:%d", finishedAt.UnixMilli())}; !slices.Equal(finished, want) {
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

	items := []domain.ParsedFeedEntry{{URL: mustItemURL(t, "https://example.com/a"), Title: "A"}}
	err := store.Feeds().SucceedRefresh(ctx, attemptID, feed.ID, domain.FeedSyncMeta{Title: "Gone"}, items, refreshAt(2), refreshAt(32))
	if err != nil {
		t.Fatalf("succeed refresh for deleted feed: %v", err)
	}

	if err := store.Feeds().FailRefresh(ctx, attemptID, feed.ID, "boom", refreshAt(2), refreshAt(32)); err != nil {
		t.Fatalf("fail refresh for deleted feed: %v", err)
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

	first := []domain.ParsedFeedEntry{{URL: mustItemURL(t, "https://example.com/first"), Title: "First"}}
	err := store.Feeds().SucceedRefresh(ctx, attemptID, feed.ID, domain.FeedSyncMeta{Title: "First sync"}, first, refreshAt(2), refreshAt(32))
	if err != nil {
		t.Fatalf("succeed refresh: %v", err)
	}

	second := []domain.ParsedFeedEntry{{URL: mustItemURL(t, "https://example.com/second"), Title: "Second"}}
	err = store.Feeds().SucceedRefresh(ctx, attemptID, feed.ID, domain.FeedSyncMeta{Title: "Second sync"}, second, refreshAt(3), refreshAt(33))
	if err != nil {
		t.Fatalf("replay succeed refresh: %v", err)
	}

	if err := store.Feeds().SucceedUnchangedRefresh(ctx, attemptID, feed.ID, refreshAt(4), refreshAt(34)); err != nil {
		t.Fatalf("unchanged after succeed: %v", err)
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

	requireRefreshState(t, *got, new(refreshAt(2)), 0, nil)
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
		{URL: mustItemURL(t, "https://example.com/new-top"), Title: "New top"},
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

	items := []domain.ParsedFeedEntry{{URL: mustItemURL(t, "https://example.com/a"), Title: "A"}}
	meta := domain.FeedSyncMeta{Title: "Synced", SiteURL: new("https://example.com/")}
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

	finishedAt := time.Date(2024, 3, 1, 11, 0, 0, 0, time.UTC).In(time.FixedZone("plus-two", 2*60*60))

	publishedAt := time.Date(2024, 3, 1, 10, 30, 0, 0, time.UTC)
	entries := []domain.ParsedFeedEntry{
		{URL: mustItemURL(t, "https://example.com/a"), Title: "A", PublishedAt: &publishedAt},
		{URL: mustItemURL(t, "https://example.com/b"), Title: "B"},
	}

	meta := domain.FeedSyncMeta{Title: "Synced", SiteURL: new("https://example.com/"), IconURL: new("https://example.com/icon.png")}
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

	stored := loadTestFeedItems(t, store, feed.ID)

	if len(stored) != 2 || stored[0].URL == nil || stored[1].URL == nil || *stored[0].URL != *entries[0].URL || *stored[1].URL != *entries[1].URL {
		t.Fatalf("synced items = %v, want A then B", stored)
	}

	if stored[0].PublishedAt == nil || !stored[0].PublishedAt.Equal(publishedAt) {
		t.Fatalf("stored published at = %v, want %v", stored[0].PublishedAt, publishedAt)
	}

	duplicate := []domain.ParsedFeedEntry{{URL: mustItemURL(t, "https://example.com/a"), Title: "A again"}}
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

	if got := afterDuplicate[0]; got.ID != stored[0].ID || got.Title != "A again" || got.URL == nil || *got.URL != *stored[0].URL || got.PublishedAt != nil || got.Read {
		t.Fatalf("matched item = %+v, want the original ID and URL with the updated title, no publication time, and unread state", got)
	}
}
