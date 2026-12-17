package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestKindleSendRepoRecordBookAccepted(t *testing.T) {
	t.Parallel()

	first := newReceiptFixture(t)
	ctx := context.Background()
	repo := first.store.KindleSends()

	feed := domain.Feed{ID: first.item.FeedID, Title: "Example"}
	items := addItems(t, first.store, feed, 2)
	page := createTestSavedPage(t, first.store)

	second := receiptFixture{store: first.store, sendID: first.sendID, page: page, item: items[0]}
	if err := repo.RecordBookAccepted(ctx, first.sendID, 0, []string{first.page.ID}, []string{first.item.ID}, 2); err != nil {
		t.Fatalf("record first book: %v", err)
	}

	first.requireArticlesRead(t, "after the first receipt", true)
	second.requireArticlesRead(t, "before replay", false)

	if err := repo.RecordBookAccepted(ctx, first.sendID, 0, []string{second.page.ID}, []string{second.item.ID}, 2); err != nil {
		t.Fatalf("replay first book with different IDs: %v", err)
	}

	first.requireCounters(t, "after replay", 2, 1)
	second.requireArticlesRead(t, "after replay", false)

	if err := repo.RecordBookAccepted(ctx, first.sendID, 1, []string{second.page.ID}, []string{second.item.ID}, 2); err != nil {
		t.Fatalf("record second book: %v", err)
	}

	first.requireCounters(t, "after the second receipt", 4, 2)
	second.requireArticlesRead(t, "after the second receipt", true)

	if err := repo.RecordBookAccepted(ctx, first.sendID, 2, nil, []string{items[1].ID}, 1); err != nil {
		t.Fatalf("record book with only a feed item: %v", err)
	}

	first.requireCounters(t, "after the feed-only book", 5, 3)

	if err := repo.RecordBookAccepted(ctx, first.sendID, 3, nil, nil, 0); err != nil {
		t.Fatalf("record empty book: %v", err)
	}

	first.requireCounters(t, "after the empty book", 5, 4)
}

func TestKindleSendRepoRecordBookAcceptedRequiresRunningSend(t *testing.T) {
	t.Parallel()

	f := newReceiptFixture(t)
	ctx := context.Background()
	repo := f.store.KindleSends()
	pageIDs, itemIDs := []string{f.page.ID}, []string{f.item.ID}

	if err := repo.RecordBookAccepted(ctx, domain.NewID(), 0, pageIDs, itemIDs, 1); !errors.Is(err, domain.ErrKindleSendNotFound) {
		t.Fatalf("recording book on missing send: got %v, want ErrKindleSendNotFound", err)
	}

	f.requireArticlesRead(t, "missing send", false)

	if err := repo.CompleteSend(ctx, f.sendID, domain.KindleStatusSucceeded, nil, may2024(1, 8, 5)); err != nil {
		t.Fatalf("complete send: %v", err)
	}

	if err := repo.RecordBookAccepted(ctx, f.sendID, 0, pageIDs, itemIDs, 1); !errors.Is(err, domain.ErrKindleSendNotFound) {
		t.Fatalf("recording book on completed send: got %v, want ErrKindleSendNotFound", err)
	}

	f.requireArticlesRead(t, "completed send", false)
	f.requireCounters(t, "completed send", 0, 0)
}

type receiptFixture struct {
	store  *Store
	sendID string
	page   domain.SavedPage
	item   domain.FeedItem
}

// newReceiptFixture claims a running manual send beside one unread saved page
// and one unread feed item.
func newReceiptFixture(t *testing.T) receiptFixture {
	t.Helper()

	store := newTestStore(t)
	ctx := context.Background()

	feed := createFeed(t, store, "Example", nil)
	items := addItems(t, store, feed, 1)

	page := createTestSavedPage(t, store)

	configureManualKindleForTest(t, store)

	claimed, err := store.KindleSends().ClaimManualSend(ctx, domain.NewID(), time.Date(2024, 5, 1, 8, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("claim manual send: %v", err)
	}

	return receiptFixture{store: store, sendID: claimed.Record.ID, page: page, item: items[0]}
}

func createTestSavedPage(t *testing.T, store *Store) domain.SavedPage {
	t.Helper()

	page, err := store.SavedPages().Create(t.Context(), domain.SavedPage{
		ID:      domain.NewID(),
		URL:     mustURL(t, "https://example.com/saved/"+domain.NewID()),
		Title:   "Saved",
		Content: "<p>body</p>",
	})
	if err != nil {
		t.Fatalf("create saved page: %v", err)
	}

	return page
}

func (f receiptFixture) requireArticlesRead(t *testing.T, stage string, want bool) {
	t.Helper()

	ctx := context.Background()

	page, err := f.store.SavedPages().GetByID(ctx, f.page.ID)
	if err != nil || page == nil {
		t.Fatalf("%s: get saved page = (%+v, %v)", stage, page, err)
	}

	item, err := f.store.FeedItems().GetByID(ctx, f.item.ID)
	if err != nil || item == nil {
		t.Fatalf("%s: get feed item = (%+v, %v)", stage, item, err)
	}

	if page.Read != want || item.Read != want {
		t.Fatalf("%s: saved page read = %v, feed item read = %v, want both %v", stage, page.Read, item.Read, want)
	}
}

func (f receiptFixture) requireCounters(t *testing.T, stage string, wantArticles int, wantBooks int) {
	t.Helper()

	recent, err := f.store.KindleSends().ListRecent(context.Background())
	if err != nil {
		t.Fatalf("%s: list recent sends: %v", stage, err)
	}

	if len(recent) != 1 || recent[0].ArticleCount != wantArticles || recent[0].BookCount != wantBooks {
		t.Fatalf("%s: send counters = %+v, want %d articles and %d books", stage, recent, wantArticles, wantBooks)
	}
}

func TestKindleSendRepoRecordBookAcceptedAfterRetentionPrune(t *testing.T) {
	t.Parallel()

	f := newReceiptFixture(t)
	ctx := context.Background()
	feed := domain.Feed{ID: f.item.FeedID, Title: "Example"}
	newer := addItems(t, f.store, feed, 1)[0]
	if err := f.store.Settings().UpdateRetention(ctx, 1); err != nil {
		t.Fatalf("lower retention during send: %v", err)
	}

	if pruned, err := f.store.FeedItems().GetByID(ctx, f.item.ID); err != nil || pruned != nil {
		t.Fatalf("pruned feed item = (%+v, %v), want absent", pruned, err)
	}

	repo := f.store.KindleSends()
	if err := repo.RecordBookAccepted(ctx, f.sendID, 0, []string{f.page.ID}, []string{f.item.ID, newer.ID}, 3); err != nil {
		t.Fatalf("record book with pruned item: %v", err)
	}

	f.requireCounters(t, "accepted book with pruned item", 3, 1)
	if page, err := f.store.SavedPages().GetByID(ctx, f.page.ID); err != nil || page == nil || !page.Read {
		t.Fatalf("saved page after receipt = (%+v, %v), want read", page, err)
	}

	if item, err := f.store.FeedItems().GetByID(ctx, newer.ID); err != nil || item == nil || !item.Read {
		t.Fatalf("retained item after receipt = (%+v, %v), want read", item, err)
	}
}

func TestKindleSendRepoRecordBookAcceptedReplayKeepsUserUnreadMarks(t *testing.T) {
	t.Parallel()

	f := newReceiptFixture(t)
	ctx := context.Background()
	repo := f.store.KindleSends()

	if err := repo.RecordBookAccepted(ctx, f.sendID, 0, []string{f.page.ID}, []string{f.item.ID}, 2); err != nil {
		t.Fatalf("record first book: %v", err)
	}

	f.requireArticlesRead(t, "after the first receipt", true)

	// The user marks both articles unread before the receipt is replayed.
	if err := f.store.SavedPages().SetRead(ctx, f.page.ID, false); err != nil {
		t.Fatalf("mark saved page unread: %v", err)
	}

	if err := f.store.FeedItems().SetRead(ctx, f.item.ID, false); err != nil {
		t.Fatalf("mark feed item unread: %v", err)
	}

	if err := repo.RecordBookAccepted(ctx, f.sendID, 0, []string{f.page.ID}, []string{f.item.ID}, 2); err != nil {
		t.Fatalf("replay first book: %v", err)
	}

	f.requireArticlesRead(t, "after the replayed receipt", false)
	f.requireCounters(t, "after the replayed receipt", 2, 1)
}

func TestKindleSendRepoRecordBookAcceptedRejectsSkippedBookIndex(t *testing.T) {
	t.Parallel()

	f := newReceiptFixture(t)
	ctx := context.Background()
	repo := f.store.KindleSends()

	err := repo.RecordBookAccepted(ctx, f.sendID, 1, []string{f.page.ID}, []string{f.item.ID}, 2)
	requireCode(t, err, domain.ErrSettingRepositoryError)

	if errors.Is(err, domain.ErrKindleSendNotFound) {
		t.Fatalf("skipped book index reported as a missing send: %v", err)
	}

	f.requireArticlesRead(t, "after the rejected receipt", false)
	f.requireCounters(t, "after the rejected receipt", 0, 0)

	// The rejected receipt left the sequence where it was.
	if err := repo.RecordBookAccepted(ctx, f.sendID, 0, []string{f.page.ID}, []string{f.item.ID}, 2); err != nil {
		t.Fatalf("record first book after the rejected one: %v", err)
	}

	f.requireArticlesRead(t, "after the first receipt", true)
	f.requireCounters(t, "after the first receipt", 2, 1)
}
