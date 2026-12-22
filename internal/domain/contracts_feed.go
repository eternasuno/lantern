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

// PlannedFeedItem carries source values for a sync insert or update.
type PlannedFeedItem struct {
	ID string
	ParsedFeedEntry
}

type FeedSyncPlan struct {
	NewItems  []PlannedFeedItem
	Updates   []PlannedFeedItem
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

// FeedValidators are the opaque HTTP cache validators of a feed's last imported response.
type FeedValidators struct {
	ETag         *string
	LastModified *string
}

// ClaimedFeedRefresh is a due feed with the validators for its conditional request.
type ClaimedFeedRefresh struct {
	Feed       Feed
	Validators FeedValidators
}

// FetchedFeed is a feed response. When NotModified is true, the other fields are empty.
type FetchedFeed struct {
	NotModified bool
	Body        []byte
	FinalURL    string
	Validators  FeedValidators
}

// RetryAfterError is a failed fetch whose server asked not to be contacted before RetryAt.
type RetryAfterError struct {
	RetryAt time.Time
	Cause   error
}

func (e *RetryAfterError) Error() string {
	return e.Cause.Error()
}

func (e *RetryAfterError) Unwrap() error {
	return e.Cause
}

type FeedSyncMeta struct {
	SiteURL    *string
	IconURL    *string
	Validators FeedValidators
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
	UpdateTitle(ctx context.Context, id string, title string) error
	UpdateReaderMode(ctx context.Context, id string, mode ReaderMode) error
	UpdateOrder(ctx context.Context, id string, order SortOrder) error
	MoveToFolder(ctx context.Context, id string, folderID *string) error
	RequestRefresh(ctx context.Context, feedID string, now time.Time) error
	RecoverRunningRefreshes(ctx context.Context, now time.Time) error
	ClaimDueRefresh(ctx context.Context, attemptID string, now time.Time) (*ClaimedFeedRefresh, error)
	SucceedRefresh(ctx context.Context, attemptID string, feedID string, meta FeedSyncMeta, entries []ParsedFeedEntry, finishedAt, nextRefreshAt time.Time) error
	SucceedUnchangedRefresh(ctx context.Context, attemptID string, feedID string, finishedAt, nextRefreshAt time.Time) error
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
	FetchFeed(ctx context.Context, url NormalizedURL, validators FeedValidators) (FetchedFeed, error)
}

type FeedParser interface {
	ParseFeed(body []byte, baseURL string) (ParsedFeed, error)
}
