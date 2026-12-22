package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/eternasuno/lantern/internal/domain"
)

func (r *FeedRepo) List(ctx context.Context) ([]domain.Feed, error) {
	feeds, err := queryFeeds(ctx, r.read)
	if err != nil {
		return nil, domain.NewError(domain.ErrFeedRepositoryError, err)
	}

	return feeds, nil
}

func queryFeeds(ctx context.Context, querier rowsQuerier) ([]domain.Feed, error) {
	return queryRows(ctx, querier, scanFeed, listFeedsQuery)
}

func (r *FeedRepo) GetByID(ctx context.Context, id string) (*domain.Feed, error) {
	feed, err := scanFeed(r.read.QueryRowContext(ctx, getFeedQuery, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, domain.NewError(domain.ErrFeedRepositoryError, err)
	}

	return &feed, nil
}

func scanFeed(row rowScanner) (domain.Feed, error) {
	var (
		feed      domain.Feed
		rawURL    string
		updatedAt sql.NullInt64
	)

	err := row.Scan(&feed.ID, &rawURL, &feed.Title, &feed.SiteURL, &feed.IconURL, &feed.FolderID, &feed.ReaderMode, &feed.Order, &updatedAt, &feed.FailureCount, &feed.LastError)
	if err != nil {
		return domain.Feed{}, err
	}

	feed.URL, err = domain.ParseNormalizedURL(rawURL, domain.ErrFeedUrlInvalid)
	if err != nil {
		return domain.Feed{}, errors.New("invalid stored feed url")
	}

	feed.UpdatedAt = optionalMillis(updatedAt)

	return feed, nil
}
