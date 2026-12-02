package httpserver

import (
	"context"

	"github.com/eternasuno/lantern/internal/domain"
)

type unreadCountSpySavedPageRepo struct {
	domain.SavedPageRepository
	gotBoundary string
	onUnread    func(boundary string)
}

func (r *unreadCountSpySavedPageRepo) UnreadCount(ctx context.Context, boundary string) (int, error) {
	r.gotBoundary = boundary
	if r.onUnread != nil {
		r.onUnread(boundary)
	}

	return r.SavedPageRepository.UnreadCount(ctx, boundary)
}
