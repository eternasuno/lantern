package sqlite

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestKindleSendRepoListUnreadForKindle(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()

	savedPages := make([]domain.SavedPage, 3)
	for i := range savedPages {
		created, err := store.SavedPages().Create(ctx, domain.SavedPage{
			ID:      domain.NewID(),
			URL:     mustURL(t, "https://example.com/saved/"+domain.NewID()),
			Title:   fmt.Sprintf("Saved %d", i),
			Content: "<p>body</p>",
		})
		if err != nil {
			t.Fatalf("create saved page: %v", err)
		}

		savedPages[i] = created
	}

	if err := store.SavedPages().SetRead(ctx, savedPages[1].ID, true); err != nil {
		t.Fatalf("mark saved page read: %v", err)
	}

	alpha := createFeed(t, store, "Alpha", nil)
	zeta := createFeed(t, store, "Zeta", nil)
	empty := createFeed(t, store, "Empty", nil)
	readFeed := createFeed(t, store, "Read Feed", nil)

	if err := store.Feeds().UpdateOrder(ctx, alpha.ID, domain.SortOrderOldest); err != nil {
		t.Fatalf("update alpha order: %v", err)
	}

	if err := store.Feeds().UpdateReaderMode(ctx, alpha.ID, domain.ReaderModeExtracted); err != nil {
		t.Fatalf("update alpha reader mode: %v", err)
	}

	alphaItems := addItems(t, store, alpha, 3)
	zetaItems := addItems(t, store, zeta, 2)
	readItems := addItems(t, store, readFeed, 2)

	if err := store.FeedItems().MarkFeedRead(ctx, readFeed.ID, maxTestBoundary); err != nil {
		t.Fatalf("mark read feed read: %v", err)
	}

	refs, err := store.KindleSends().ListUnreadForKindle(ctx)
	if err != nil {
		t.Fatalf("list unread for kindle: %v", err)
	}

	wantPages := []string{savedPages[0].ID, savedPages[2].ID}
	slices.Sort(wantPages)

	wantRefs := []domain.KindleArticleRef{
		{ID: wantPages[0], IsSavedPage: true},
		{ID: wantPages[1], IsSavedPage: true},
		{ID: alphaItems[0].ID},
		{ID: alphaItems[1].ID},
		{ID: alphaItems[2].ID},
		{ID: zetaItems[1].ID},
		{ID: zetaItems[0].ID},
	}

	if !slices.Equal(refs, wantRefs) {
		t.Fatalf("unread refs = %+v, want %+v", refs, wantRefs)
	}

	_ = empty
	if len(readItems) != 2 {
		t.Fatalf("read feed items = %d, want 2", len(readItems))
	}

	gotPage, gotFeed, gotItem, err := store.KindleSends().GetKindleArticle(ctx, wantRefs[0])
	if err != nil {
		t.Fatalf("get saved page article: %v", err)
	}
	if gotPage == nil || gotPage.ID != wantPages[0] || gotPage.Content != "<p>body</p>" || gotFeed != nil || gotItem != nil {
		t.Fatalf("get saved page article = (%+v, %+v, %+v)", gotPage, gotFeed, gotItem)
	}

	gotPage, gotFeed, gotItem, err = store.KindleSends().GetKindleArticle(ctx, wantRefs[2])
	if err != nil {
		t.Fatalf("get feed item article: %v", err)
	}
	if gotPage != nil || gotFeed == nil || gotFeed.ID != alpha.ID || gotFeed.Title != "Alpha" || gotFeed.ReaderMode != domain.ReaderModeExtracted || gotItem == nil || gotItem.ID != alphaItems[0].ID {
		t.Fatalf("get feed item article = (%+v, %+v, %+v)", gotPage, gotFeed, gotItem)
	}

	missingPage, missingFeed, missingItem, err := store.KindleSends().GetKindleArticle(ctx, domain.KindleArticleRef{ID: domain.NewID(), IsSavedPage: true})
	if err != nil || missingPage != nil || missingFeed != nil || missingItem != nil {
		t.Fatalf("missing saved page = (%+v, %+v, %+v, %v), want all nil", missingPage, missingFeed, missingItem, err)
	}

	missingPage, missingFeed, missingItem, err = store.KindleSends().GetKindleArticle(ctx, domain.KindleArticleRef{ID: domain.NewID()})
	if err != nil || missingPage != nil || missingFeed != nil || missingItem != nil {
		t.Fatalf("missing feed item = (%+v, %+v, %+v, %v), want all nil", missingPage, missingFeed, missingItem, err)
	}

	if err := store.Feeds().Delete(ctx, alpha.ID); err != nil {
		t.Fatalf("delete alpha feed: %v", err)
	}

	deletedPage, deletedFeed, deletedItem, err := store.KindleSends().GetKindleArticle(ctx, wantRefs[2])
	if err != nil || deletedPage != nil || deletedFeed != nil || deletedItem != nil {
		t.Fatalf("deleted feed article = (%+v, %+v, %+v, %v), want all nil", deletedPage, deletedFeed, deletedItem, err)
	}
}

func TestKindleSendRepoListUnreadForKindleGroupsFoldersBeforeTopLevelFeeds(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()

	news := createFolder(t, store, "News")
	blog := createFolder(t, store, "Blog")
	topLevel := createFeed(t, store, "Aardvark", nil)
	zulu := createFeed(t, store, "Zulu", &news.ID)
	mike := createFeed(t, store, "Mike", &news.ID)
	yankee := createFeed(t, store, "Yankee", &blog.ID)

	topItems := addItems(t, store, topLevel, 1)
	zuluItems := addItems(t, store, zulu, 1)
	mikeItems := addItems(t, store, mike, 1)
	yankeeItems := addItems(t, store, yankee, 1)

	refs, err := store.KindleSends().ListUnreadForKindle(ctx)
	if err != nil {
		t.Fatalf("list unread for kindle: %v", err)
	}

	got := make([]string, len(refs))
	for i, ref := range refs {
		folderName := "<top>"
		if ref.FolderName != nil {
			folderName = *ref.FolderName
		}

		got[i] = ref.ID + "|" + folderName
	}

	want := []string{
		yankeeItems[0].ID + "|Blog",
		mikeItems[0].ID + "|News",
		zuluItems[0].ID + "|News",
		topItems[0].ID + "|<top>",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("unread refs = %v, want %v", got, want)
	}
}

func TestKindleSendRepoGetKindleArticleWithoutURL(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	feed := createFeed(t, store, "Example", nil)
	item := domain.FeedItem{ID: domain.NewID(), Title: "Linkless", Content: ptr("<p>Body</p>")}
	seedFeedItems(t, store, feed, []domain.FeedItem{item})

	gotPage, gotFeed, gotItem, err := store.KindleSends().GetKindleArticle(context.Background(), domain.KindleArticleRef{ID: item.ID})
	if err != nil || gotPage != nil || gotFeed == nil || gotFeed.ID != feed.ID || gotItem == nil || gotItem.ID != item.ID {
		t.Fatalf("get Kindle article = (%+v, %+v, %+v, %v), want the feed and its item", gotPage, gotFeed, gotItem, err)
	}

	if gotItem.URL != nil || gotItem.Content == nil || *gotItem.Content != *item.Content {
		t.Fatalf("Kindle item = %+v, want the original content and no URL", gotItem)
	}
}
