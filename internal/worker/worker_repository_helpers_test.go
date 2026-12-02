package worker

import (
	"context"
	"github.com/eternasuno/lantern/internal/domain"
	"strings"
	"sync"
	"time"
)

type savedExtraction struct {
	id      string
	content string
}

type fakeFeedItemRepository struct {
	mu      sync.Mutex
	saveErr error
	// extracted holds the content already persisted per item ID; a non-blank
	// entry is a winner that SaveExtractedContentIfEmpty must preserve.
	extracted map[string]string
	saved     []savedExtraction
}

func (r *fakeFeedItemRepository) SnapshotAll(ctx context.Context, params domain.SnapshotParams) ([]domain.FeedItemGroup, error) {
	return nil, nil
}

func (r *fakeFeedItemRepository) SnapshotByFolder(ctx context.Context, folderID string, params domain.SnapshotParams) ([]domain.FeedItemGroup, error) {
	return nil, nil
}

func (r *fakeFeedItemRepository) SnapshotByFeed(ctx context.Context, feedID string, order domain.SortOrder, params domain.SnapshotParams) ([]domain.FeedItemGroup, error) {
	return nil, nil
}

func (r *fakeFeedItemRepository) GetByIDs(ctx context.Context, ids []string) ([]domain.FeedItem, error) {
	return nil, nil
}

func (r *fakeFeedItemRepository) GetByID(ctx context.Context, id string) (*domain.FeedItem, error) {
	return nil, nil
}

func (r *fakeFeedItemRepository) UnreadCounts(ctx context.Context, _ string) ([]domain.FeedUnreadCount, error) {
	return nil, nil
}

func (r *fakeFeedItemRepository) SetRead(ctx context.Context, id string, read bool) error {
	return nil
}

func (r *fakeFeedItemRepository) MarkIDsRead(ctx context.Context, ids []string) error {
	return nil
}

func (r *fakeFeedItemRepository) MarkAllRead(ctx context.Context, _ string) error {
	return nil
}

func (r *fakeFeedItemRepository) MarkFeedRead(ctx context.Context, feedID, _ string) error {
	return nil
}

func (r *fakeFeedItemRepository) MarkFolderRead(ctx context.Context, folderID, _ string) error {
	return nil
}

// SaveExtractedContentIfEmpty mirrors the repository contract: the first
// non-blank content wins and later writers receive it with wrote == false.
func (r *fakeFeedItemRepository) SaveExtractedContentIfEmpty(ctx context.Context, id string, content string) (*domain.FeedItem, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.saveErr != nil {
		return nil, false, r.saveErr
	}

	if existing := r.extracted[id]; strings.TrimSpace(existing) != "" {
		return &domain.FeedItem{ID: id, ExtractedContent: &existing}, false, nil
	}

	if r.extracted == nil {
		r.extracted = make(map[string]string)
	}

	r.extracted[id] = content
	r.saved = append(r.saved, savedExtraction{id: id, content: content})

	stored := content

	return &domain.FeedItem{ID: id, ExtractedContent: &stored}, true, nil
}

func (r *fakeFeedItemRepository) extractedFor(id string) string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.extracted[id]
}

func (r *fakeFeedItemRepository) savedList() []savedExtraction {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]savedExtraction(nil), r.saved...)
}

type fakeSettingRepository struct {
	mu       sync.Mutex
	settings domain.Settings
	getErr   error
	gets     int
}

func (r *fakeSettingRepository) Get(ctx context.Context) (domain.Settings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.gets++
	if r.getErr != nil {
		return domain.Settings{}, r.getErr
	}

	return r.settings, nil
}

func (r *fakeSettingRepository) UpdateRetention(ctx context.Context, retention int) error {
	return nil
}

func (r *fakeSettingRepository) UpdateBrowserless(ctx context.Context, browserless domain.BrowserlessSettings) error {
	return nil
}

func (r *fakeSettingRepository) DeleteBrowserlessToken(ctx context.Context) error {
	return nil
}

func (r *fakeSettingRepository) DeleteBrowserless(ctx context.Context) error {
	return nil
}

func (r *fakeSettingRepository) UpdateSMTP(ctx context.Context, smtp domain.SMTPSettings) error {
	return nil
}

func (r *fakeSettingRepository) DeleteSMTPPassword(ctx context.Context) error {
	return nil
}

func (r *fakeSettingRepository) DeleteSMTP(ctx context.Context) error {
	return nil
}

func (r *fakeSettingRepository) UpdateKindle(ctx context.Context, kindle domain.KindleSettings, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Mirrors the sqlite repository: NextSendAt is repository-owned, recomputed
	// when the schedule is enabled or changed, kept when unchanged, cleared when off.
	copied := kindle
	copied.NextSendAt = nil

	if copied.Schedule != nil {
		previous := r.settings.Kindle
		if previous != nil && previous.Schedule != nil && *previous.Schedule == *copied.Schedule {
			copied.NextSendAt = previous.NextSendAt
		} else {
			loc, err := domain.LoadKindleLocation(copied.Schedule.Timezone)
			if err != nil {
				return err
			}

			next := domain.NextKindleOccurrence(*copied.Schedule, loc, now)
			copied.NextSendAt = &next
		}
	}

	r.settings.Kindle = &copied

	return nil
}
