package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

const (
	feedBaseColumns = `id, url, title, site_url, icon_url, folder_id, reader_mode, sort_order`
	// The trailing three columns are the feed's refresh aggregates, stored in feed_schedule.
	feedColumns    = feedBaseColumns + `, last_success_at, consecutive_failures, last_error`
	feedFrom       = `feed JOIN feed_schedule ON feed_schedule.feed_id = feed.id`
	listFeedsQuery = `SELECT ` + feedColumns + ` FROM ` + feedFrom + ` ORDER BY title ASC, id ASC`
	getFeedQuery   = `SELECT ` + feedColumns + ` FROM ` + feedFrom + ` WHERE id = ?`
	// A new feed has no refresh history, so the joined aggregates are constants.
	createFeedQuery = `INSERT INTO feed (id, url, title, folder_id, reader_mode, sort_order) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (url) DO NOTHING RETURNING ` + feedBaseColumns + `, NULL, 0, NULL`
	insertFeedScheduleQuery  = `INSERT INTO feed_schedule (feed_id, next_refresh_at) VALUES (?, ?)`
	loadFolderIDsByNameQuery = `SELECT id, name FROM folder WHERE name IN (SELECT value FROM json_each(?))`
	requestRefreshQuery      = `UPDATE feed_schedule SET next_refresh_at = ? WHERE feed_id = ? AND next_refresh_at > ?`
	// Claiming picks the oldest due feed without a running attempt and records the
	// attempt in one statement; next_refresh_at stays until the attempt finishes.
	claimDueRefreshQuery = `INSERT INTO feed_refresh (id, feed_id, status, started_at)
		SELECT ?, feed_id, ?, ? FROM feed_schedule
		WHERE next_refresh_at <= ?
			AND NOT EXISTS (SELECT 1 FROM feed_refresh WHERE feed_refresh.feed_id = feed_schedule.feed_id AND feed_refresh.status = ?)
		ORDER BY next_refresh_at, feed_id LIMIT 1
		RETURNING feed_id`
	feedValidatorsQuery           = `SELECT etag, last_modified FROM feed_schedule WHERE feed_id = ?`
	finishFeedRefreshQuery        = `UPDATE feed_refresh SET status = ?, error = ?, finished_at = ? WHERE id = ? AND feed_id = ? AND status = ?`
	pruneRecoveringRefreshesQuery = `WITH ranked AS (
		SELECT id, ROW_NUMBER() OVER (PARTITION BY feed_id ORDER BY id DESC) AS position
		FROM feed_refresh
		WHERE feed_id IN (SELECT feed_id FROM feed_refresh WHERE status = ?)
	)
	DELETE FROM feed_refresh WHERE id IN (SELECT id FROM ranked WHERE position > ?)`
	interruptFeedRefreshesQuery = `UPDATE feed_refresh SET status = ?, error = ?, finished_at = ? WHERE status = ?`
	succeedFeedScheduleQuery    = `UPDATE feed_schedule SET next_refresh_at = ?, last_success_at = ?, consecutive_failures = 0, last_error = NULL, etag = ?, last_modified = ? WHERE feed_id = ?`
	unchangedFeedScheduleQuery  = `UPDATE feed_schedule SET next_refresh_at = ?, last_success_at = ?, consecutive_failures = 0, last_error = NULL WHERE feed_id = ?`
	failFeedScheduleQuery       = `UPDATE feed_schedule SET next_refresh_at = ?, consecutive_failures = consecutive_failures + 1, last_error = ? WHERE feed_id = ?`
	pruneFeedRefreshQuery       = `DELETE FROM feed_refresh WHERE feed_id = ? AND status <> ?
		AND id NOT IN (SELECT id FROM feed_refresh WHERE feed_id = ? AND status <> ? ORDER BY id DESC LIMIT ?)`
	feedRefreshLimit        = 10
	interruptedRefreshError = "interrupted"
)

type FeedRepo struct {
	read  *sql.DB
	write *sql.DB
}

// Create inserts the feed and its schedule, due at now, in one transaction.
func (r *FeedRepo) Create(ctx context.Context, feed domain.Feed, now time.Time) (domain.Feed, error) {
	var created domain.Feed
	err := withTx(ctx, r.write, func(tx *sql.Tx) error {
		var err error
		created, err = scanFeed(tx.QueryRowContext(
			ctx,
			createFeedQuery,
			feed.ID,
			feed.URL.Raw(),
			feed.Title,
			feed.FolderID,
			string(feed.ReaderMode),
			string(feed.Order),
		))
		if err != nil {
			return err
		}

		if err := insertFeedSchedule(ctx, tx, created.ID, now); err != nil {
			return err
		}

		return checkCurrentFeedItemBudget(ctx, tx)
	})
	if err != nil {
		return domain.Feed{}, mapCreateFeedError(err, feed.URL)
	}

	return created, nil
}

func insertFeedSchedule(ctx context.Context, tx *sql.Tx, feedID string, now time.Time) error {
	_, err := tx.ExecContext(ctx, insertFeedScheduleQuery, feedID, now.UnixMilli())

	return err
}

func mapCreateFeedError(err error, url domain.NormalizedURL) error {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.NewFeedConflict(url.RedactedString())
	}

	if isForeignKeyViolation(err) {
		return domain.NewError(domain.ErrFolderNotFound, nil)
	}

	return wrapRepositoryError(err, domain.ErrFeedRepositoryError)
}

func checkCurrentFeedItemBudget(ctx context.Context, tx *sql.Tx) error {
	retention, err := loadRetention(ctx, tx)
	if err != nil {
		return err
	}

	return checkFeedItemBudget(ctx, tx, retention)
}

func checkFeedItemBudget(ctx context.Context, tx *sql.Tx, retention int) error {
	counts, err := queryRows(ctx, tx, scanValue[int], `SELECT (SELECT COUNT(*) FROM feed_item WHERE feed_item.feed_id = feed.id) FROM feed`)
	if err != nil {
		return err
	}

	if domain.ExceedsFeedItemBudget(counts, retention) {
		return domain.NewError(domain.ErrFeedItemBudgetExceeded, nil)
	}

	return nil
}

func (r *FeedRepo) Delete(ctx context.Context, id string) error {
	if _, err := r.write.ExecContext(ctx, `DELETE FROM feed WHERE id = ?`, id); err != nil {
		return domain.NewError(domain.ErrFeedRepositoryError, err)
	}

	return nil
}

func (r *FeedRepo) UpdateTitle(ctx context.Context, id string, title string) error {
	if _, err := r.write.ExecContext(ctx, `UPDATE feed SET title = ? WHERE id = ?`, title, id); err != nil {
		return domain.NewError(domain.ErrFeedRepositoryError, err)
	}

	return nil
}

func (r *FeedRepo) UpdateReaderMode(ctx context.Context, id string, mode domain.ReaderMode) error {
	if _, err := r.write.ExecContext(ctx, `UPDATE feed SET reader_mode = ? WHERE id = ?`, string(mode), id); err != nil {
		return domain.NewError(domain.ErrFeedRepositoryError, err)
	}

	return nil
}

func (r *FeedRepo) UpdateOrder(ctx context.Context, id string, order domain.SortOrder) error {
	if _, err := r.write.ExecContext(ctx, `UPDATE feed SET sort_order = ? WHERE id = ?`, string(order), id); err != nil {
		return domain.NewError(domain.ErrFeedRepositoryError, err)
	}

	return nil
}

func (r *FeedRepo) MoveToFolder(ctx context.Context, id string, folderID *string) error {
	if _, err := r.write.ExecContext(ctx, `UPDATE feed SET folder_id = ? WHERE id = ?`, folderID, id); err != nil {
		if isForeignKeyViolation(err) {
			return domain.NewError(domain.ErrFolderNotFound, nil)
		}

		return domain.NewError(domain.ErrFeedRepositoryError, err)
	}

	return nil
}
