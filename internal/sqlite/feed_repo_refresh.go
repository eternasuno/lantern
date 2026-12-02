package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

// RequestRefresh makes the feed due at now unless it is already due, and ignores a
// missing feed. A running attempt overwrites next_refresh_at when it finishes.
func (r *FeedRepo) RequestRefresh(ctx context.Context, feedID string, now time.Time) error {
	if _, err := r.write.ExecContext(ctx, requestRefreshQuery, timeToMillis(now), feedID, timeToMillis(now)); err != nil {
		return domain.NewError(domain.ErrFeedRepositoryError, err)
	}

	return nil
}

// ClaimDueRefresh records a running attempt for the oldest due feed that has none,
// and returns nil when no feed is due.
func (r *FeedRepo) ClaimDueRefresh(ctx context.Context, attemptID string, now time.Time) (*domain.Feed, error) {
	var claimed *domain.Feed
	err := withTx(ctx, r.write, func(tx *sql.Tx) error {
		var err error
		claimed, err = claimDueRefreshInTx(ctx, tx, attemptID, now)

		return err
	})
	if err != nil {
		return nil, wrapRepositoryError(err, domain.ErrFeedRepositoryError)
	}

	return claimed, nil
}

func claimDueRefreshInTx(ctx context.Context, tx *sql.Tx, attemptID string, now time.Time) (*domain.Feed, error) {
	var feedID string
	err := tx.QueryRowContext(
		ctx,
		claimDueRefreshQuery,
		attemptID,
		string(domain.FeedRefreshRunning),
		timeToMillis(now),
		timeToMillis(now),
		string(domain.FeedRefreshRunning),
	).Scan(&feedID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	feed, err := scanFeed(tx.QueryRowContext(ctx, getFeedQuery, feedID))
	if err != nil {
		return nil, err
	}

	return &feed, nil
}

// SucceedRefresh finishes the running attempt, applies the sync, and schedules the
// next refresh. It writes nothing when the attempt is not running (feed deleted or
// outcome already recorded).
func (r *FeedRepo) SucceedRefresh(ctx context.Context, attemptID string, feedID string, meta domain.FeedSyncMeta, entries []domain.ParsedFeedEntry, finishedAt, nextRefreshAt time.Time) error {
	err := withTx(ctx, r.write, func(tx *sql.Tx) error {
		finished, err := finishFeedRefresh(ctx, tx, attemptID, feedID, domain.FeedRefreshSucceeded, nil, finishedAt)
		if err != nil || !finished {
			return err
		}

		if err := applyFeedSync(ctx, tx, feedID, meta, entries); err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx, succeedFeedScheduleQuery, timeToMillis(nextRefreshAt), timeToMillis(finishedAt), feedID)
		if err != nil {
			return err
		}

		return pruneFeedRefresh(ctx, tx, feedID)
	})
	if err != nil {
		return wrapRepositoryError(err, domain.ErrFeedRepositoryError)
	}

	return nil
}

// FailRefresh finishes the running attempt as failed, counts the failure, and
// schedules the next refresh. It writes nothing when the attempt is not running.
func (r *FeedRepo) FailRefresh(ctx context.Context, attemptID string, feedID string, errSummary string, finishedAt, nextRefreshAt time.Time) error {
	summary := domain.SanitizeErrorText(errSummary)
	err := withTx(ctx, r.write, func(tx *sql.Tx) error {
		finished, err := finishFeedRefresh(ctx, tx, attemptID, feedID, domain.FeedRefreshFailed, &summary, finishedAt)
		if err != nil || !finished {
			return err
		}

		_, err = tx.ExecContext(ctx, failFeedScheduleQuery, timeToMillis(nextRefreshAt), summary, feedID)
		if err != nil {
			return err
		}

		return pruneFeedRefresh(ctx, tx, feedID)
	})
	if err != nil {
		return wrapRepositoryError(err, domain.ErrFeedRepositoryError)
	}

	return nil
}

// ReleaseRefresh drops the running attempt without an outcome, so the feed stays
// due and its aggregates are unchanged.
func (r *FeedRepo) ReleaseRefresh(ctx context.Context, attemptID string, feedID string) error {
	if _, err := r.write.ExecContext(ctx, releaseFeedRefreshQuery, attemptID, feedID, string(domain.FeedRefreshRunning)); err != nil {
		return domain.NewError(domain.ErrFeedRepositoryError, err)
	}

	return nil
}

// RecoverRunningRefreshes marks attempts left running by a previous process as
// failed. The feed schedule is untouched, so those feeds stay due.
func (r *FeedRepo) RecoverRunningRefreshes(ctx context.Context, now time.Time) error {
	err := withTx(ctx, r.write, func(tx *sql.Tx) error {
		feedIDs, err := interruptRunningRefreshes(ctx, tx, now)
		if err != nil {
			return err
		}

		for _, feedID := range feedIDs {
			if err := pruneFeedRefresh(ctx, tx, feedID); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return wrapRepositoryError(err, domain.ErrFeedRepositoryError)
	}

	return nil
}

func interruptRunningRefreshes(ctx context.Context, tx *sql.Tx, now time.Time) ([]string, error) {
	rows, err := tx.QueryContext(
		ctx,
		interruptFeedRefreshesQuery,
		string(domain.FeedRefreshFailed),
		interruptedRefreshError,
		timeToMillis(now),
		string(domain.FeedRefreshRunning),
	)
	if err != nil {
		return nil, err
	}

	defer closeRows(rows)

	feedIDs := []string{}
	for rows.Next() {
		var feedID string
		if err := rows.Scan(&feedID); err != nil {
			return nil, err
		}

		feedIDs = append(feedIDs, feedID)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return feedIDs, nil
}

// finishFeedRefresh reports whether the attempt was still running; false means
// the feed was deleted or the outcome was already recorded.
func finishFeedRefresh(ctx context.Context, tx *sql.Tx, attemptID string, feedID string, status domain.FeedRefreshStatus, errSummary *string, finishedAt time.Time) (bool, error) {
	result, err := tx.ExecContext(
		ctx,
		finishFeedRefreshQuery,
		string(status),
		optionalString(errSummary),
		timeToMillis(finishedAt),
		attemptID,
		feedID,
		string(domain.FeedRefreshRunning),
	)
	if err != nil {
		return false, err
	}

	affected, err := result.RowsAffected()

	return affected > 0, err
}

func pruneFeedRefresh(ctx context.Context, tx *sql.Tx, feedID string) error {
	running := string(domain.FeedRefreshRunning)
	_, err := tx.ExecContext(ctx, pruneFeedRefreshQuery, feedID, running, feedID, running, feedRefreshLimit)

	return err
}

func applyFeedSync(ctx context.Context, tx *sql.Tx, feedID string, meta domain.FeedSyncMeta, entries []domain.ParsedFeedEntry) error {
	retention, err := loadRetention(ctx, tx)
	if err != nil {
		return err
	}

	storedRefs, err := listStoredRefsByFeed(ctx, tx, feedID)
	if err != nil {
		return err
	}

	newItems, deleteIDs := domain.PlanFeedSync(feedID, entries, storedRefs, retention, domain.NewID)
	if err := updateFeedSyncMeta(ctx, tx, feedID, meta); err != nil {
		return err
	}

	if err := insertSyncItems(ctx, tx, feedID, newItems); err != nil {
		return err
	}

	return deleteSyncItems(ctx, tx, feedID, deleteIDs)
}

func updateFeedSyncMeta(ctx context.Context, tx *sql.Tx, feedID string, meta domain.FeedSyncMeta) error {
	_, err := tx.ExecContext(
		ctx,
		`UPDATE feed SET title = ?, site_url = ?, icon_url = ? WHERE id = ?`,
		meta.Title,
		optionalString(meta.SiteURL),
		optionalString(meta.IconURL),
		feedID,
	)

	return err
}

func insertSyncItems(ctx context.Context, tx *sql.Tx, feedID string, items []domain.FeedItem) error {
	for _, item := range items {
		_, err := tx.ExecContext(
			ctx,
			`INSERT INTO feed_item (id, feed_id, url, title, description, content, extracted_content, published_at, read) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (feed_id, url) DO NOTHING`,
			item.ID,
			feedID,
			item.URL.Raw(),
			item.Title,
			optionalString(item.Description),
			optionalString(item.Content),
			optionalString(item.ExtractedContent),
			optionalTime(item.PublishedAt),
			boolInt(item.Read),
		)
		if err != nil {
			return err
		}
	}

	return nil
}

func deleteSyncItems(ctx context.Context, tx *sql.Tx, feedID string, deleteIDs []string) error {
	if len(deleteIDs) == 0 {
		return nil
	}

	payload, err := encodeIDs(deleteIDs)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `DELETE FROM feed_item WHERE feed_id = ? AND id IN (SELECT value FROM json_each(?))`, feedID, payload)

	return err
}
