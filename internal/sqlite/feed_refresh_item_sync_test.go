package sqlite

import (
	"context"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestFeedRepoSucceedRefreshPromotesLegacyUnreadItem(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	feed := createFeedDueAt(t, store, "Example", nil, refreshAt(0))
	legacy := domain.FeedItem{
		ID:               domain.NewID(),
		URL:              mustURL(t, "https://example.com/article"),
		Title:            "Old title",
		Description:      ptr("<p>Old summary</p>"),
		Content:          ptr("<p>Old body</p>"),
		ExtractedContent: ptr("<p>Cached body</p>"),
		PublishedAt:      ptrTime(refreshAt(-20)),
	}
	seedFeedItems(t, store, feed, []domain.FeedItem{legacy})

	entry := domain.ParsedFeedEntry{
		GUID:        ptr("g1"),
		URL:         legacy.URL,
		Title:       "New title",
		Description: nil,
		Content:     ptr("<p>New body</p>"),
		PublishedAt: ptrTime(refreshAt(-10)),
	}
	succeedRefresh(t, store, feed, domain.FeedSyncMeta{Title: feed.Title}, []domain.ParsedFeedEntry{entry}, refreshAt(2))

	items := loadTestFeedItems(t, store, feed.ID)
	if len(items) != 1 || items[0].ID != legacy.ID {
		t.Fatalf("items after promotion = %v, want only legacy ID %q", itemIDs(items), legacy.ID)
	}

	got := items[0]
	if got.Read || got.URL != legacy.URL || got.Title != entry.Title || got.Description != nil || got.Content == nil || *got.Content != *entry.Content {
		t.Fatalf("promoted item = %+v, want updated source fields and unread state", got)
	}

	if got.PublishedAt == nil || !got.PublishedAt.Equal(*entry.PublishedAt) {
		t.Fatalf("published at = %v, want %v", got.PublishedAt, entry.PublishedAt)
	}

	if got.ExtractedContent == nil || *got.ExtractedContent != *legacy.ExtractedContent {
		t.Fatalf("extracted content = %v, want the cache retained for the same URL", got.ExtractedContent)
	}

	if count := countRows(t, store, `SELECT COUNT(*) FROM feed_item WHERE id = ? AND guid = ?`, legacy.ID, entry.GUID); count != 1 {
		t.Fatalf("promoted GUID rows = %d, want 1", count)
	}
}

func TestFeedRepoSucceedRefreshUpdatesReadItemURLByGUID(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeedDueAt(t, store, "Example", nil, refreshAt(0))
	meta := domain.FeedSyncMeta{Title: feed.Title}
	entry := domain.ParsedFeedEntry{
		GUID:        ptr("g1"),
		URL:         mustURL(t, "https://example.com/old"),
		Title:       "Old title",
		Description: ptr("<p>Old summary</p>"),
		Content:     ptr("<p>Old body</p>"),
		PublishedAt: ptrTime(refreshAt(-20)),
	}
	succeedRefresh(t, store, feed, meta, []domain.ParsedFeedEntry{entry}, refreshAt(2))

	items := loadTestFeedItems(t, store, feed.ID)
	if len(items) != 1 {
		t.Fatalf("items before refresh = %d, want 1", len(items))
	}

	id := items[0].ID
	if err := store.FeedItems().SetRead(ctx, id, true); err != nil {
		t.Fatalf("mark item read: %v", err)
	}

	if _, err := store.FeedItems().SaveExtractedContentIfEmpty(ctx, id, entry.URL, "<p>Cached body</p>"); err != nil {
		t.Fatalf("save extracted content: %v", err)
	}

	updated := domain.ParsedFeedEntry{
		GUID:        entry.GUID,
		URL:         mustURL(t, "https://example.com/new"),
		Title:       "New title",
		Description: ptr("<p>New summary</p>"),
		Content:     ptr("<p>New body</p>"),
		PublishedAt: ptrTime(refreshAt(-10)),
	}
	succeedRefresh(t, store, feed, meta, []domain.ParsedFeedEntry{updated}, refreshAt(3))

	items = loadTestFeedItems(t, store, feed.ID)
	if len(items) != 1 || items[0].ID != id {
		t.Fatalf("items after changed URL = %v, want only original ID %q", itemIDs(items), id)
	}

	got := items[0]
	if !got.Read || got.URL != updated.URL || got.ExtractedContent != nil {
		t.Fatalf("refreshed item = %+v, want read with the new URL and cleared cache", got)
	}

	if got.Title != entry.Title || got.Description == nil || *got.Description != *entry.Description || got.Content == nil || *got.Content != *entry.Content {
		t.Fatalf("refreshed item = %+v, want the original title, description, and content", got)
	}

	if got.PublishedAt == nil || !got.PublishedAt.Equal(*entry.PublishedAt) {
		t.Fatalf("published at = %v, want original %v", got.PublishedAt, entry.PublishedAt)
	}
}

func TestFeedRepoSucceedRefreshSkipsUnchangedSourceRows(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeedDueAt(t, store, "Example", nil, refreshAt(0))
	meta := domain.FeedSyncMeta{Title: feed.Title}
	entry := domain.ParsedFeedEntry{
		GUID:  ptr("g1"),
		URL:   mustURL(t, "https://example.com/article"),
		Title: "Original title",
	}
	succeedRefresh(t, store, feed, meta, []domain.ParsedFeedEntry{entry}, refreshAt(2))

	items := loadTestFeedItems(t, store, feed.ID)
	if len(items) != 1 {
		t.Fatalf("seeded items = %d, want 1", len(items))
	}

	if _, err := store.WriteDB().ExecContext(ctx, `
		CREATE TRIGGER reject_source_update
		BEFORE UPDATE OF guid, url, title, description, content, published_at, extracted_content ON feed_item
		BEGIN SELECT RAISE(ABORT, 'unexpected source update'); END`); err != nil {
		t.Fatalf("create source update trigger: %v", err)
	}

	succeedRefresh(t, store, feed, meta, []domain.ParsedFeedEntry{entry}, refreshAt(3))

	id := items[0].ID
	if err := store.FeedItems().SetRead(ctx, id, true); err != nil {
		t.Fatalf("mark item read: %v", err)
	}

	updated := entry
	updated.Title = "Different title"
	succeedRefresh(t, store, feed, meta, []domain.ParsedFeedEntry{updated}, refreshAt(4))

	item, err := store.FeedItems().GetByID(ctx, id)
	if err != nil || item == nil || item.Title != entry.Title || !item.Read {
		t.Fatalf("stored item = %+v, err = %v, want the read item with title %q", item, err, entry.Title)
	}
}

func TestFeedRepoSucceedRefreshImportsDistinctGUIDsWithSharedURL(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	feed := createFeedDueAt(t, store, "Example", nil, refreshAt(0))
	url := mustURL(t, "https://example.com/shared")
	entries := []domain.ParsedFeedEntry{
		{GUID: ptr("g1"), URL: url, Title: "First"},
		{GUID: ptr("g2"), URL: url, Title: "Second"},
	}
	succeedRefresh(t, store, feed, domain.FeedSyncMeta{Title: feed.Title}, entries, refreshAt(2))

	items := loadTestFeedItems(t, store, feed.ID)
	if len(items) != len(entries) {
		t.Fatalf("items sharing the URL = %d, want %d", len(items), len(entries))
	}

	for i, item := range items {
		entry := entries[i]
		if item.URL != url || item.Title != entry.Title || item.Read || item.ExtractedContent != nil {
			t.Fatalf("item %d = %+v, want %q with shared URL, unread and no cache", i, item, entry.Title)
		}

		if count := countRows(t, store, `SELECT COUNT(*) FROM feed_item WHERE id = ? AND guid = ?`, item.ID, entry.GUID); count != 1 {
			t.Fatalf("rows for item %q with GUID %q = %d, want 1", item.ID, *entry.GUID, count)
		}
	}
}
