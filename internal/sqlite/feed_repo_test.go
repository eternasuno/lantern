package sqlite

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/eternasuno/reader/internal/domain"
)

func TestFeedRepoCreate(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := refreshAt(7)

	created, err := store.Feeds().Create(ctx, domain.Feed{
		ID:         domain.NewID(),
		URL:        mustURL(t, "https://user:secret@example.com/feed.xml"),
		Title:      "Example",
		ReaderMode: domain.ReaderModeDefault,
		Order:      domain.SortOrderNewest,
	}, now)
	if err != nil {
		t.Fatalf("create feed: %v", err)
	}

	if created.ReaderMode != domain.ReaderModeDefault || created.Order != domain.SortOrderNewest {
		t.Fatalf("created feed defaults = %+v", created)
	}

	if created.FolderID != nil || created.UpdatedAt != nil || created.LastError != nil || created.FailureCount != 0 {
		t.Fatalf("created feed carries unexpected values: %+v", created)
	}

	requireNextRefreshAt(t, store, created, now)
	requireFeedState(t, store, created, nil, 0, nil)

	_, err = store.Feeds().Create(ctx, domain.Feed{
		ID:         domain.NewID(),
		URL:        mustURL(t, "https://user:secret@example.com/feed.xml"),
		Title:      "Duplicate",
		ReaderMode: domain.ReaderModeDefault,
		Order:      domain.SortOrderNewest,
	}, now)
	conflict := requireCode(t, err, domain.ErrFeedAlreadyExists)
	if conflict.URL != "https://example.com/feed.xml" {
		t.Fatalf("conflict url = %q, want %q", conflict.URL, "https://example.com/feed.xml")
	}

	if strings.Contains(err.Error(), "secret") {
		t.Fatalf("conflict error leaks credentials: %v", err)
	}

	missingFolder := "missing-folder"
	_, err = store.Feeds().Create(ctx, domain.Feed{
		ID:         domain.NewID(),
		URL:        mustURL(t, "https://example.com/other.xml"),
		Title:      "Other",
		FolderID:   &missingFolder,
		ReaderMode: domain.ReaderModeDefault,
		Order:      domain.SortOrderNewest,
	}, now)
	requireCode(t, err, domain.ErrFolderNotFound)

	if feeds, schedules := countRows(t, store, `SELECT COUNT(*) FROM feed`), countRows(t, store, `SELECT COUNT(*) FROM feed_schedule`); feeds != 1 || schedules != 1 {
		t.Fatalf("feeds and schedules after rejected creates = %d/%d, want 1/1", feeds, schedules)
	}
}

func TestFeedRepoCreateAtBudgetCapacity(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if err := store.Settings().UpdateRetention(ctx, domain.FeedItemBudget); err != nil {
		t.Fatalf("update retention: %v", err)
	}

	first := createFeed(t, store, "At capacity", nil)
	for _, test := range []struct {
		name     string
		url      domain.NormalizedURL
		folderID *string
		want     domain.ErrorCode
	}{
		{name: "new feed", url: mustURL(t, "https://example.com/over-budget"), want: domain.ErrFeedItemBudgetExceeded},
		{name: "duplicate", url: first.URL, want: domain.ErrFeedAlreadyExists},
		{name: "missing folder", url: mustURL(t, "https://example.com/missing-folder"), folderID: ptr("missing"), want: domain.ErrFolderNotFound},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := store.Feeds().Create(ctx, domain.Feed{
				ID: domain.NewID(), URL: test.url, Title: test.name, FolderID: test.folderID,
				ReaderMode: domain.ReaderModeDefault, Order: domain.SortOrderNewest,
			}, refreshAt(1))
			requireCode(t, err, test.want)
			if feeds, schedules := countRows(t, store, `SELECT COUNT(*) FROM feed`), countRows(t, store, `SELECT COUNT(*) FROM feed_schedule`); feeds != 1 || schedules != 1 {
				t.Fatalf("feeds and schedules after rejected create = %d/%d, want 1/1", feeds, schedules)
			}
		})
	}
}

func TestFeedRepoCreateCountsExcessStoredItems(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if err := store.Settings().UpdateRetention(ctx, 2); err != nil {
		t.Fatalf("update retention: %v", err)
	}

	heavy := createFeed(t, store, "Excess", nil)
	tx, err := store.WriteDB().BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin seed: %v", err)
	}

	for n := range domain.FeedItemBudget - 1 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO feed_item (id, feed_id, url, title) VALUES (?, ?, ?, 'Item')`, domain.NewID(), heavy.ID, fmt.Sprintf("https://example.com/excess/%d", n)); err != nil {
			t.Fatalf("seed excess item: %v", err)
		}
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("commit seed: %v", err)
	}

	_, err = store.Feeds().Create(ctx, domain.Feed{
		ID: domain.NewID(), URL: mustURL(t, "https://example.com/second"), Title: "Second",
		ReaderMode: domain.ReaderModeDefault, Order: domain.SortOrderNewest,
	}, refreshAt(1))
	requireCode(t, err, domain.ErrFeedItemBudgetExceeded)

	if feeds := countRows(t, store, `SELECT COUNT(*) FROM feed`); feeds != 1 {
		t.Fatalf("feeds after rejected create = %d, want 1", feeds)
	}

	if err := store.Settings().UpdateRetention(ctx, 1); err != nil {
		t.Fatalf("lowering retention must prune before checking the budget: %v", err)
	}

	if items := countRows(t, store, `SELECT COUNT(*) FROM feed_item`); items != 1 {
		t.Fatalf("items after lowering retention = %d, want 1", items)
	}
}

func TestFeedRepoCreateRollsBackFeedWhenScheduleFails(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	if _, err := store.WriteDB().ExecContext(
		ctx,
		`CREATE TRIGGER fail_schedule_insert BEFORE INSERT ON feed_schedule BEGIN SELECT RAISE(ABORT, 'boom'); END;`,
	); err != nil {
		t.Fatalf("create trigger: %v", err)
	}

	_, err := store.Feeds().Create(ctx, domain.Feed{
		ID:         domain.NewID(),
		URL:        mustURL(t, "https://example.com/feed.xml"),
		Title:      "Example",
		ReaderMode: domain.ReaderModeDefault,
		Order:      domain.SortOrderNewest,
	}, refreshAt(0))
	requireCode(t, err, domain.ErrFeedRepositoryError)

	if got := countRows(t, store, `SELECT COUNT(*) FROM feed`); got != 0 {
		t.Fatalf("feeds after a failed schedule insert = %d, want the feed rolled back", got)
	}
}

func TestFeedRepoLookupAndList(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	for _, title := range []string{"beta", "Alpha", "alpha"} {
		createFeed(t, store, title, nil)
	}

	folder := createFolder(t, store, "News")
	folderFeed, err := store.Feeds().Create(ctx, domain.Feed{
		ID:         domain.NewID(),
		URL:        mustURL(t, "https://example.com/folder-feed.xml"),
		Title:      "Folder Feed",
		FolderID:   &folder.ID,
		ReaderMode: domain.ReaderModeExtracted,
		Order:      domain.SortOrderOldest,
	}, refreshAt(0))
	if err != nil {
		t.Fatalf("create folder feed: %v", err)
	}

	if folderFeed.ReaderMode != domain.ReaderModeExtracted || folderFeed.Order != domain.SortOrderOldest {
		t.Fatalf("folder feed = %+v", folderFeed)
	}

	if folderFeed.FolderID == nil || *folderFeed.FolderID != folder.ID {
		t.Fatalf("folder feed folder = %v, want %s", folderFeed.FolderID, folder.ID)
	}

	feeds, err := store.Feeds().List(ctx)
	if err != nil {
		t.Fatalf("list feeds: %v", err)
	}

	titles := make([]string, len(feeds))
	for i, feed := range feeds {
		titles[i] = feed.Title
	}

	if want := []string{"Alpha", "Folder Feed", "alpha", "beta"}; !slices.Equal(titles, want) {
		t.Fatalf("feed titles = %v, want %v", titles, want)
	}

	missing, err := store.Feeds().GetByID(ctx, "missing")
	if err != nil {
		t.Fatalf("get missing feed: %v", err)
	}

	if missing != nil {
		t.Fatalf("missing feed = %+v, want nil", missing)
	}
}

func TestFeedRepoMutations(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	folder := createFolder(t, store, "News")
	feed := createFeed(t, store, "Example", nil)

	if err := store.Feeds().UpdateReaderMode(ctx, feed.ID, domain.ReaderModeExtracted); err != nil {
		t.Fatalf("update reader mode: %v", err)
	}

	if err := store.Feeds().UpdateOrder(ctx, feed.ID, domain.SortOrderOldest); err != nil {
		t.Fatalf("update order: %v", err)
	}

	if err := store.Feeds().MoveToFolder(ctx, feed.ID, &folder.ID); err != nil {
		t.Fatalf("move feed into folder: %v", err)
	}

	updated, err := store.Feeds().GetByID(ctx, feed.ID)
	if err != nil {
		t.Fatalf("get updated feed: %v", err)
	}

	if updated.ReaderMode != domain.ReaderModeExtracted || updated.Order != domain.SortOrderOldest {
		t.Fatalf("updated feed = %+v", updated)
	}

	if updated.FolderID == nil || *updated.FolderID != folder.ID {
		t.Fatalf("updated feed folder = %v, want %s", updated.FolderID, folder.ID)
	}

	missingFolder := "missing-folder"
	if err := store.Feeds().MoveToFolder(ctx, feed.ID, &missingFolder); err == nil {
		t.Fatal("expected a missing folder error")
	} else {
		requireCode(t, err, domain.ErrFolderNotFound)
	}

	if err := store.Feeds().MoveToFolder(ctx, feed.ID, nil); err != nil {
		t.Fatalf("move feed to top level: %v", err)
	}

	topLevel, err := store.Feeds().GetByID(ctx, feed.ID)
	if err != nil {
		t.Fatalf("get top level feed: %v", err)
	}

	if topLevel.FolderID != nil {
		t.Fatalf("top level feed folder = %v, want nil", *topLevel.FolderID)
	}
}

func TestFeedRepoListRejectsStoredURLWithInvalidPort(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	if _, err := store.WriteDB().ExecContext(ctx, `INSERT INTO feed (id, url, title) VALUES ('bad', 'http://example.com:99999/feed', 'Bad')`); err != nil {
		t.Fatalf("insert feed: %v", err)
	}

	if _, err := store.WriteDB().ExecContext(ctx, `INSERT INTO feed_schedule (feed_id, next_refresh_at) VALUES ('bad', 0)`); err != nil {
		t.Fatalf("insert feed schedule: %v", err)
	}

	if _, err := store.Feeds().List(ctx); err == nil {
		t.Fatal("List() error = nil, want an error for a stored URL with an invalid port")
	}
}
