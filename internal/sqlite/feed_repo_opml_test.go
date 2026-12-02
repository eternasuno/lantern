package sqlite

import (
	"context"
	"slices"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestStoreExportOPML(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()

	tech, err := store.Folders().Create(ctx, domain.NewID(), "Tech")
	if err != nil {
		t.Fatalf("create folder: %v", err)
	}
	emptyFolder, err := store.Folders().Create(ctx, domain.NewID(), "Empty")
	if err != nil {
		t.Fatalf("create empty folder: %v", err)
	}

	top := createFeed(t, store, "Top Feed", nil)
	inTech := createFeed(t, store, "Tech Feed", &tech.ID)

	folders, topFeeds, err := store.Feeds().ExportOPML(ctx)
	if err != nil {
		t.Fatalf("export opml: %v", err)
	}

	if len(topFeeds) != 1 || topFeeds[0].ID != top.ID {
		t.Fatalf("topFeeds = %+v, want [%s]", topFeeds, top.ID)
	}

	if len(folders) != 2 || folders[0].Name != emptyFolder.Name || len(folders[0].Feeds) != 0 {
		t.Fatalf("folders[0] = %+v", folders)
	}

	if folders[1].Name != tech.Name || len(folders[1].Feeds) != 1 || folders[1].Feeds[0].ID != inTech.ID {
		t.Fatalf("folders[1] = %+v", folders[1])
	}
}

func feedsByTitle(t *testing.T, store *Store) map[string]domain.Feed {
	t.Helper()

	feeds, err := store.Feeds().List(context.Background())
	if err != nil {
		t.Fatalf("list feeds: %v", err)
	}

	byTitle := make(map[string]domain.Feed, len(feeds))
	for _, feed := range feeds {
		byTitle[feed.Title] = feed
	}

	return byTitle
}

func TestStoreImportOPML(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	now := refreshAt(10)

	tech := createFolder(t, store, "Tech")
	existing := createFeedDueAt(t, store, "Existing", &tech.ID, refreshAt(0))

	doc := domain.OPMLDocument{
		Folders: []string{"News", "Tech"},
		Feeds: []domain.OPMLFeedInput{
			{URL: mustURL(t, "https://example.com/news-1"), Title: "News 1", FolderName: ptr("News")},
			{URL: mustURL(t, "https://example.com/news-2"), Title: "News 2", FolderName: ptr("News")},
			{URL: mustURL(t, "https://example.com/top"), Title: "Top"},
			{URL: existing.URL, Title: "Existing"},
			{URL: mustURL(t, "https://example.com/tech-1"), Title: "Tech 1", FolderName: ptr("Tech")},
		},
		SkippedInvalid: 2,
	}

	result, err := store.Feeds().ImportOPML(ctx, doc, now)
	if err != nil {
		t.Fatalf("import opml: %v", err)
	}

	if result.CreatedFolders != 1 {
		t.Fatalf("created folders = %d, want 1", result.CreatedFolders)
	}

	if result.ImportedFeeds != 4 {
		t.Fatalf("imported feeds = %d, want 4", result.ImportedFeeds)
	}

	if result.SkippedFeeds != 3 {
		t.Fatalf("skipped feeds = %d, want 3", result.SkippedFeeds)
	}

	newsFolderID := folderIDByName(t, store, "News")
	byTitle := feedsByTitle(t, store)
	if len(byTitle) != 5 {
		t.Fatalf("feeds after import = %d, want 5", len(byTitle))
	}

	for _, title := range []string{"News 1", "News 2", "Top", "Tech 1"} {
		feed := byTitle[title]
		if feed.ReaderMode != domain.ReaderModeDefault || feed.Order != domain.SortOrderNewest {
			t.Fatalf("imported feed %q defaults = %+v", title, feed)
		}

		requireFeedState(t, store, feed, nil, 0, nil)
		requireNextRefreshAt(t, store, feed, now)
	}

	requireNextRefreshAt(t, store, existing, refreshAt(0))

	if folderID := byTitle["News 1"].FolderID; folderID == nil || *folderID != newsFolderID {
		t.Fatalf("news feed folder = %v, want %s", folderID, newsFolderID)
	}

	if folderID := byTitle["Top"].FolderID; folderID != nil {
		t.Fatalf("top level feed folder = %v, want nil", *folderID)
	}

	folders, err := store.Folders().List(ctx)
	if err != nil {
		t.Fatalf("list folders: %v", err)
	}

	if len(folders) != 2 {
		t.Fatalf("folders after import = %d, want 2", len(folders))
	}

	repoResult, err := store.Feeds().ImportOPML(ctx, domain.OPMLDocument{
		Folders: []string{"Later"},
		Feeds: []domain.OPMLFeedInput{
			{URL: mustURL(t, "https://example.com/later-1"), Title: "Later 1", FolderName: ptr("Later")},
			{URL: mustURL(t, "https://example.com/top"), Title: "Top duplicate"},
		},
	}, refreshAt(20))
	if err != nil {
		t.Fatalf("import opml through feed repo: %v", err)
	}

	if repoResult.ImportedFeeds != 1 || repoResult.SkippedFeeds != 1 || repoResult.CreatedFolders != 1 {
		t.Fatalf("feed repo import result = %+v", repoResult)
	}

	later := feedsByTitle(t, store)["Later 1"]
	if later.ID == "" {
		t.Fatal("imported feed Later 1 is missing")
	}

	requireNextRefreshAt(t, store, later, refreshAt(20))
	requireNextRefreshAt(t, store, byTitle["Top"], now)
}

func TestImportOPMLDuplicateURLsCreateOneFeedAndSchedule(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	url := mustURL(t, "https://example.com/duplicate")

	result, err := store.Feeds().ImportOPML(ctx, domain.OPMLDocument{
		Feeds: []domain.OPMLFeedInput{
			{URL: url, Title: "First"},
			{URL: url, Title: "Second"},
		},
	}, refreshAt(3))
	if err != nil {
		t.Fatalf("import opml: %v", err)
	}

	if result.ImportedFeeds != 1 || result.SkippedFeeds != 1 {
		t.Fatalf("import result = %+v, want one imported and one skipped", result)
	}

	if feeds, schedules := countRows(t, store, `SELECT COUNT(*) FROM feed`), countRows(t, store, `SELECT COUNT(*) FROM feed_schedule`); feeds != 1 || schedules != 1 {
		t.Fatalf("feeds and schedules = %d/%d, want 1/1", feeds, schedules)
	}

	feed := feedsByTitle(t, store)["First"]
	if feed.ID == "" {
		t.Fatal("the first duplicate was not the one imported")
	}

	requireNextRefreshAt(t, store, feed, refreshAt(3))
}

func TestImportOPMLAtBudgetCapacity(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	if err := store.Settings().UpdateRetention(ctx, domain.FeedItemBudget); err != nil {
		t.Fatalf("update retention: %v", err)
	}

	first := createFeed(t, store, "At capacity", nil)
	duplicate := domain.OPMLFeedInput{URL: first.URL, Title: "Duplicate"}
	_, err := store.Feeds().ImportOPML(ctx, domain.OPMLDocument{
		Folders: []string{"Over budget"},
		Feeds: []domain.OPMLFeedInput{
			duplicate,
			{URL: mustURL(t, "https://example.com/new"), Title: "New", FolderName: ptr("Over budget")},
		},
	}, refreshAt(1))
	requireCode(t, err, domain.ErrFeedItemBudgetExceeded)
	if folders := countRows(t, store, `SELECT COUNT(*) FROM folder`); folders != 0 {
		t.Fatalf("folders after rejected import = %d, want 0", folders)
	}

	if feeds, schedules := countRows(t, store, `SELECT COUNT(*) FROM feed`), countRows(t, store, `SELECT COUNT(*) FROM feed_schedule`); feeds != 1 || schedules != 1 {
		t.Fatalf("feeds and schedules after rejected import = %d/%d, want 1/1", feeds, schedules)
	}

	result, err := store.Feeds().ImportOPML(ctx, domain.OPMLDocument{Feeds: []domain.OPMLFeedInput{duplicate}}, refreshAt(2))
	if err != nil || result.ImportedFeeds != 0 || result.SkippedFeeds != 1 {
		t.Fatalf("duplicate-only import = (%+v, %v), want one skipped feed", result, err)
	}
}

func TestImportOPMLIsAtomic(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()

	if _, err := store.WriteDB().ExecContext(
		ctx,
		`CREATE TRIGGER fail_second_opml_feed BEFORE INSERT ON feed WHEN NEW.url = 'https://example.com/atomic-2' BEGIN SELECT RAISE(ABORT, 'boom'); END;`,
	); err != nil {
		t.Fatalf("create trigger: %v", err)
	}

	doc := domain.OPMLDocument{
		Folders: []string{"Atomic"},
		Feeds: []domain.OPMLFeedInput{
			{URL: mustURL(t, "https://example.com/atomic-1"), Title: "Atomic 1", FolderName: ptr("Atomic")},
			{URL: mustURL(t, "https://example.com/atomic-2"), Title: "Atomic 2", FolderName: ptr("Atomic")},
		},
	}

	if _, err := store.Feeds().ImportOPML(ctx, doc, refreshAt(0)); err == nil {
		t.Fatal("expected the import to fail")
	} else {
		requireCode(t, err, domain.ErrFeedRepositoryError)
	}

	folders, err := store.Folders().List(ctx)
	if err != nil {
		t.Fatalf("list folders after failed import: %v", err)
	}

	if len(folders) != 0 {
		t.Fatalf("folders after failed import = %v, want none", folders)
	}

	if got := countRows(t, store, `SELECT (SELECT COUNT(*) FROM feed) + (SELECT COUNT(*) FROM feed_schedule)`); got != 0 {
		t.Fatalf("feed and schedule rows after failed import = %d, want none", got)
	}
}

func TestImportOPMLNoFolders(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()

	unrelated := createFolder(t, store, "Unrelated")

	topResult, err := store.Feeds().ImportOPML(ctx, domain.OPMLDocument{
		Feeds: []domain.OPMLFeedInput{
			{URL: mustURL(t, "https://example.com/no-folder"), Title: "No Folder"},
		},
	}, refreshAt(0))
	if err != nil {
		t.Fatalf("import opml without folders: %v", err)
	}

	if topResult.CreatedFolders != 0 || topResult.ImportedFeeds != 1 {
		t.Fatalf("top-level import = %+v", topResult)
	}

	folders, err := store.Folders().List(ctx)
	if err != nil {
		t.Fatalf("list folders: %v", err)
	}

	if !slices.Contains(folders, unrelated) {
		t.Fatalf("folders = %+v, want %+v intact", folders, unrelated)
	}
}
