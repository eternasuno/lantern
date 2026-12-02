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
	rows, err := querier.QueryContext(ctx, listFeedsQuery)
	if err != nil {
		return nil, err
	}

	defer closeRows(rows)

	feeds := []domain.Feed{}
	for rows.Next() {
		feed, err := scanFeed(rows)
		if err != nil {
			return nil, err
		}

		feeds = append(feeds, feed)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return feeds, nil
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

func scanFeed(row interface{ Scan(...any) error }) (domain.Feed, error) {
	var (
		id           string
		rawURL       string
		title        string
		siteURL      sql.NullString
		iconURL      sql.NullString
		folderID     sql.NullString
		readerMode   string
		sortOrder    string
		updatedAt    sql.NullInt64
		failureCount int64
		lastError    sql.NullString
	)

	err := row.Scan(&id, &rawURL, &title, &siteURL, &iconURL, &folderID, &readerMode, &sortOrder, &updatedAt, &failureCount, &lastError)
	if err != nil {
		return domain.Feed{}, err
	}

	parsedURL, err := domain.ParseNormalizedURL(rawURL, domain.ErrFeedUrlInvalid)
	if err != nil {
		return domain.Feed{}, errors.New("invalid stored feed url")
	}

	return domain.Feed{
		ID:           id,
		URL:          parsedURL,
		Title:        title,
		SiteURL:      optionalText(siteURL),
		IconURL:      optionalText(iconURL),
		FolderID:     optionalText(folderID),
		UpdatedAt:    optionalMillis(updatedAt),
		FailureCount: int(failureCount),
		LastError:    optionalText(lastError),
		ReaderMode:   domain.ReaderMode(readerMode),
		Order:        domain.SortOrder(sortOrder),
	}, nil
}
