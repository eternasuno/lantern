package domain

import (
	"context"
	"time"
)

type ReaderMode string

const (
	ReaderModeDefault   ReaderMode = "default"
	ReaderModeExtracted ReaderMode = "extracted"
)

type SortOrder string

const (
	SortOrderNewest SortOrder = "newest"
	SortOrderOldest SortOrder = "oldest"
)

type FeedRefreshStatus string

const (
	FeedRefreshRunning   FeedRefreshStatus = "running"
	FeedRefreshSucceeded FeedRefreshStatus = "succeeded"
	FeedRefreshFailed    FeedRefreshStatus = "failed"
)

// FeedItemGroup is one feed's ids in display order within a feed item snapshot.
type FeedItemGroup struct {
	FeedID string
	IDs    []string
}

type Feed struct {
	ID           string
	URL          NormalizedURL
	Title        string
	SiteURL      *string
	FolderID     *string
	UpdatedAt    *time.Time
	FailureCount int
	LastError    *string
	ReaderMode   ReaderMode
	Order        SortOrder
	IconURL      *string
}

type FeedUnreadCount struct {
	FeedID string
	Count  int
}

type FeedItem struct {
	ID               string
	FeedID           string
	URL              *NormalizedURL
	Title            string
	Description      *string
	Content          *string
	ExtractedContent *string
	PublishedAt      *time.Time
	Read             bool
}

// StoredRef is a stored feed item's identity: GUID when present, else URL. URL is nil for items without a link.
type StoredRef struct {
	ID   string
	GUID *string
	URL  *NormalizedURL
}

// NewFeedItem is a feed item a sync imports; it starts unread with no extracted content.
type NewFeedItem struct {
	ID          string
	FeedID      string
	GUID        *string
	URL         *NormalizedURL
	Title       string
	Description *string
	Content     *string
	PublishedAt *time.Time
}

// FeedItemSourceUpdate carries a retained item's current source values (FD-SYNC-2).
type FeedItemSourceUpdate struct {
	ID          string
	GUID        *string
	URL         *NormalizedURL
	Title       string
	Description *string
	Content     *string
	PublishedAt *time.Time
}

type FeedSyncPlan struct {
	NewItems  []NewFeedItem
	Updates   []FeedItemSourceUpdate
	DeleteIDs []string
}

type ParsedFeedEntry struct {
	GUID        *string
	URL         *NormalizedURL
	Title       string
	Description *string
	Content     *string
	PublishedAt *time.Time
}

type ParsedFeed struct {
	Title       string
	Description *string
	SiteURL     *string
	IconURL     *string
	Entries     []ParsedFeedEntry
}

type FeedSyncMeta struct {
	Title   string
	SiteURL *string
	IconURL *string
}

type OPMLFeedInput struct {
	URL        NormalizedURL
	Title      string
	FolderName *string
}

type OPMLExportFolder struct {
	Name  string
	Feeds []Feed
}

type OPMLDocument struct {
	Folders        []string
	Feeds          []OPMLFeedInput
	SkippedInvalid int
}

type OPMLImportResult struct {
	ImportedFeeds  int
	SkippedFeeds   int
	CreatedFolders int
}

type FeedRepository interface {
	List(ctx context.Context) ([]Feed, error)
	GetByID(ctx context.Context, id string) (*Feed, error)
	Create(ctx context.Context, feed Feed, now time.Time) (Feed, error)
	Delete(ctx context.Context, id string) error
	UpdateReaderMode(ctx context.Context, id string, mode ReaderMode) error
	UpdateOrder(ctx context.Context, id string, order SortOrder) error
	MoveToFolder(ctx context.Context, id string, folderID *string) error
	RequestRefresh(ctx context.Context, feedID string, now time.Time) error
	RecoverRunningRefreshes(ctx context.Context, now time.Time) error
	ClaimDueRefresh(ctx context.Context, attemptID string, now time.Time) (*Feed, error)
	SucceedRefresh(ctx context.Context, attemptID string, feedID string, meta FeedSyncMeta, entries []ParsedFeedEntry, finishedAt, nextRefreshAt time.Time) error
	FailRefresh(ctx context.Context, attemptID string, feedID string, errSummary string, finishedAt, nextRefreshAt time.Time) error
	ImportOPML(ctx context.Context, doc OPMLDocument, now time.Time) (OPMLImportResult, error)
	ExportOPML(ctx context.Context) ([]OPMLExportFolder, []Feed, error)
}

type FeedItemRepository interface {
	SnapshotAll(ctx context.Context, params SnapshotParams) ([]FeedItemGroup, error)
	SnapshotByFolder(ctx context.Context, folderID string, params SnapshotParams) ([]FeedItemGroup, error)
	SnapshotByFeed(ctx context.Context, feedID string, order SortOrder, params SnapshotParams) ([]FeedItemGroup, error)
	GetByIDs(ctx context.Context, ids []string) ([]FeedItem, error)
	GetByID(ctx context.Context, id string) (*FeedItem, error)
	UnreadCounts(ctx context.Context, boundary string) ([]FeedUnreadCount, error)
	SetRead(ctx context.Context, id string, read bool) error
	MarkIDsRead(ctx context.Context, ids []string) error
	MarkAllRead(ctx context.Context, boundary string) error
	MarkFeedRead(ctx context.Context, feedID string, boundary string) error
	MarkFolderRead(ctx context.Context, folderID string, boundary string) error
	SaveExtractedContentIfEmpty(ctx context.Context, id string, sourceURL NormalizedURL, content string) (*FeedItem, error)
}

type FeedFetcher interface {
	FetchFeed(ctx context.Context, url NormalizedURL) (body []byte, finalURL string, err error)
}

type FeedParser interface {
	ParseFeed(body []byte, baseURL string) (ParsedFeed, error)
}
