package domain

import (
	"context"
	"time"
)

type SavedPage struct {
	ID          string
	URL         NormalizedURL
	Title       string
	Description *string
	Content     string
	PublishedAt *time.Time
	Read        bool
}

type SavedPageBookmark struct {
	URL     NormalizedURL
	Title   string
	SavedAt time.Time
	Read    bool
}

type SavedPageRepository interface {
	ListBookmarks(ctx context.Context) ([]SavedPageBookmark, error)
	Snapshot(ctx context.Context, params SnapshotParams) ([]string, error)
	GetByIDs(ctx context.Context, ids []string) ([]SavedPage, error)
	UnreadCount(ctx context.Context, boundary string) (int, error)
	GetByID(ctx context.Context, id string) (*SavedPage, error)
	GetIDByURL(ctx context.Context, url NormalizedURL) (string, bool, error)
	Create(ctx context.Context, page SavedPage) (SavedPage, error)
	UpdateTitle(ctx context.Context, id string, title string) error
	SetRead(ctx context.Context, id string, read bool) error
	MarkIDsRead(ctx context.Context, ids []string) error
	MarkAllRead(ctx context.Context, boundary string) error
	Delete(ctx context.Context, id string) error
}
