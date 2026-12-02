package httpserver

import (
	"context"

	"github.com/eternasuno/lantern/internal/domain"
)

type failingFeedItemRepo struct {
	domain.FeedItemRepository
	err error
}

func (r *failingFeedItemRepo) SnapshotAll(context.Context, domain.SnapshotParams) ([]domain.FeedItemGroup, error) {
	return nil, r.err
}

func (r *failingFeedItemRepo) GetByIDs(context.Context, []string) ([]domain.FeedItem, error) {
	return nil, r.err
}

type unreadCountsSpyFeedItemRepo struct {
	domain.FeedItemRepository
	gotBoundary string
	onUnread    func(boundary string)
}

func (r *unreadCountsSpyFeedItemRepo) UnreadCounts(ctx context.Context, boundary string) ([]domain.FeedUnreadCount, error) {
	r.gotBoundary = boundary
	if r.onUnread != nil {
		r.onUnread(boundary)
	}

	return r.FeedItemRepository.UnreadCounts(ctx, boundary)
}
