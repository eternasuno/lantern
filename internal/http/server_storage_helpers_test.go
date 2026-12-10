package httpserver

import (
	"context"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

func (h *harness) seedFolder(name string) domain.Folder {
	h.t.Helper()

	folder, err := h.db.Folders().Create(context.Background(), domain.NewID(), name)
	if err != nil {
		h.t.Fatalf("seed folder %q: %v", name, err)
	}

	return folder
}

func (h *harness) seedFeed(title string, rawURL string, folderID *string) domain.Feed {
	h.t.Helper()

	normalized, err := domain.ParseNormalizedURL(rawURL, domain.ErrFeedUrlInvalid)
	if err != nil {
		h.t.Fatalf("seed feed url %q: %v", rawURL, err)
	}

	created, err := h.db.Feeds().Create(context.Background(), domain.Feed{
		ID:         domain.NewID(),
		URL:        normalized,
		Title:      title,
		FolderID:   folderID,
		ReaderMode: domain.ReaderModeDefault,
		Order:      domain.SortOrderNewest,
	}, h.clock.Now())
	if err != nil {
		h.t.Fatalf("seed feed %q: %v", rawURL, err)
	}

	return created
}

// claimDueFeed claims the next feed due at the harness clock the way a refresh
// worker does, and returns nil when no feed is due.
func (h *harness) claimDueFeed() *domain.Feed {
	h.t.Helper()

	claimed, err := h.db.Feeds().ClaimDueRefresh(context.Background(), domain.NewID(), h.clock.Now())
	if err != nil {
		h.t.Fatalf("claim due refresh: %v", err)
	}

	return claimed
}

// succeedRefresh runs one successful refresh attempt for the feed that finishes
// at finishedAt and makes the feed due again testRefreshInterval later.
func (h *harness) succeedRefresh(feedID string, meta domain.FeedSyncMeta, finishedAt time.Time) {
	h.t.Helper()

	ctx := context.Background()
	attemptID := domain.NewID()

	_, err := h.db.WriteDB().ExecContext(
		ctx,
		`INSERT INTO feed_refresh (id, feed_id, status, started_at) VALUES (?, ?, 'running', ?)`,
		attemptID,
		feedID,
		finishedAt.Add(-time.Second).UnixMilli(),
	)
	if err != nil {
		h.t.Fatalf("start refresh of feed %s: %v", feedID, err)
	}

	err = h.db.Feeds().SucceedRefresh(ctx, attemptID, feedID, meta, nil, finishedAt, finishedAt.Add(testRefreshInterval))
	if err != nil {
		h.t.Fatalf("succeed refresh of feed %s: %v", feedID, err)
	}
}

func (h *harness) seedItem(feedID string, rawURL string, configure func(*domain.FeedItem)) domain.FeedItem {
	h.t.Helper()

	item := domain.FeedItem{ID: domain.NewID(), FeedID: feedID, Title: "Item"}
	if rawURL != "" {
		normalized, err := domain.ParseNormalizedURL(rawURL, domain.ErrFeedUrlInvalid)
		if err != nil {
			h.t.Fatalf("seed item url %q: %v", rawURL, err)
		}

		item.URL = &normalized
	}
	if configure != nil {
		configure(&item)
	}

	var publishedAt *int64
	if item.PublishedAt != nil {
		millis := item.PublishedAt.UnixMilli()
		publishedAt = &millis
	}

	_, err := h.db.WriteDB().ExecContext(context.Background(), `
		INSERT INTO feed_item (id, feed_id, url, title, description, content, extracted_content, published_at, read)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.FeedID, toPtr(item.URL, domain.NormalizedURL.Raw), item.Title, item.Description, item.Content, item.ExtractedContent, publishedAt, item.Read,
	)
	if err != nil {
		h.t.Fatalf("seed item %q: %v", rawURL, err)
	}

	return item
}

func (h *harness) seedSavedPage(rawURL string, read bool) domain.SavedPage {
	h.t.Helper()

	normalized, err := domain.ParseNormalizedURL(rawURL, domain.ErrInvalidPageUrl)
	if err != nil {
		h.t.Fatalf("seed saved page url %q: %v", rawURL, err)
	}

	ctx := context.Background()
	created, err := h.db.SavedPages().Create(ctx, domain.SavedPage{
		ID:      domain.NewID(),
		URL:     normalized,
		Title:   "Saved",
		Content: "<p>saved</p>",
		Read:    read,
	})
	if err != nil {
		h.t.Fatalf("seed saved page %q: %v", rawURL, err)
	}

	return created
}

func (h *harness) folderByID(id string) *domain.Folder {
	h.t.Helper()

	folders, err := h.db.Folders().List(context.Background())
	if err != nil {
		h.t.Fatalf("folderByID %s: %v", id, err)
	}

	for i := range folders {
		if folders[i].ID == id {
			return &folders[i]
		}
	}

	return nil
}

func (h *harness) feedByID(id string) *domain.Feed {
	h.t.Helper()

	feed, err := h.db.Feeds().GetByID(context.Background(), id)
	if err != nil {
		h.t.Fatalf("feedByID %s: %v", id, err)
	}

	return feed
}

func (h *harness) feedItemByID(id string) *domain.FeedItem {
	h.t.Helper()

	item, err := h.db.FeedItems().GetByID(context.Background(), id)
	if err != nil {
		h.t.Fatalf("feedItemByID %s: %v", id, err)
	}

	return item
}

func (h *harness) savedByID(id string) *domain.SavedPage {
	h.t.Helper()

	page, err := h.db.SavedPages().GetByID(context.Background(), id)
	if err != nil {
		h.t.Fatalf("savedByID %s: %v", id, err)
	}

	return page
}

func (h *harness) allSavedPageIDs() []string {
	h.t.Helper()

	ids, err := h.db.SavedPages().Snapshot(context.Background(), domain.NewSnapshotParams(false, ""))
	if err != nil {
		h.t.Fatalf("snapshot saved pages: %v", err)
	}

	return ids
}

func (h *harness) allFeeds() []domain.Feed {
	h.t.Helper()

	feeds, err := h.db.Feeds().List(context.Background())
	if err != nil {
		h.t.Fatalf("list feeds: %v", err)
	}

	return feeds
}

func (h *harness) allFolders() []domain.Folder {
	h.t.Helper()

	folders, err := h.db.Folders().List(context.Background())
	if err != nil {
		h.t.Fatalf("list folders: %v", err)
	}

	return folders
}

func (h *harness) loadSettings() domain.Settings {
	h.t.Helper()

	s, err := h.db.Settings().Get(context.Background())
	if err != nil {
		h.t.Fatalf("get settings: %v", err)
	}

	return s
}
