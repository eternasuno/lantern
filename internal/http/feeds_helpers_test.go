package httpserver

import (
	"context"

	"github.com/eternasuno/lantern/internal/domain"
)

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
