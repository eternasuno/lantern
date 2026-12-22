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
	if _, err := r.write.ExecContext(ctx, requestRefreshQuery, now.UnixMilli(), feedID, now.UnixMilli()); err != nil {
		return domain.NewError(domain.ErrFeedRepositoryError, err)
	}

	return nil
}

// ClaimDueRefresh records a running attempt for the oldest due feed that has none,
// and returns nil when no feed is due.
func (r *FeedRepo) ClaimDueRefresh(ctx context.Context, attemptID string, now time.Time) (*domain.ClaimedFeedRefresh, error) {
	var claimed *domain.ClaimedFeedRefresh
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

func claimDueRefreshInTx(ctx context.Context, tx *sql.Tx, attemptID string, now time.Time) (*domain.ClaimedFeedRefresh, error) {
	var feedID string
	err := tx.QueryRowContext(
		ctx,
		claimDueRefreshQuery,
		attemptID,
		string(domain.FeedRefreshRunning),
		now.UnixMilli(),
		now.UnixMilli(),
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

	claimed := domain.ClaimedFeedRefresh{Feed: feed}
	err = tx.QueryRowContext(ctx, feedValidatorsQuery, feedID).Scan(&claimed.Validators.ETag, &claimed.Validators.LastModified)
	if err != nil {
		return nil, err
	}

	return &claimed, nil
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

		_, err = tx.ExecContext(ctx, succeedFeedScheduleQuery, nextRefreshAt.UnixMilli(), finishedAt.UnixMilli(),
			meta.Validators.ETag, meta.Validators.LastModified, feedID)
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

// SucceedUnchangedRefresh finishes the running attempt of a feed whose source has not
// changed, keeping its items, metadata, and validators. It writes nothing when the
// attempt is not running.
func (r *FeedRepo) SucceedUnchangedRefresh(ctx context.Context, attemptID string, feedID string, finishedAt, nextRefreshAt time.Time) error {
	err := withTx(ctx, r.write, func(tx *sql.Tx) error {
		finished, err := finishFeedRefresh(ctx, tx, attemptID, feedID, domain.FeedRefreshSucceeded, nil, finishedAt)
		if err != nil || !finished {
			return err
		}

		_, err = tx.ExecContext(ctx, unchangedFeedScheduleQuery, nextRefreshAt.UnixMilli(), finishedAt.UnixMilli(), feedID)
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

		_, err = tx.ExecContext(ctx, failFeedScheduleQuery, nextRefreshAt.UnixMilli(), summary, feedID)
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

// RecoverRunningRefreshes marks attempts left running by a previous process as
// failed. The feed schedule is untouched, so those feeds stay due.
func (r *FeedRepo) RecoverRunningRefreshes(ctx context.Context, now time.Time) error {
	err := withTx(ctx, r.write, func(tx *sql.Tx) error {
		running := string(domain.FeedRefreshRunning)
		if _, err := tx.ExecContext(ctx, pruneRecoveringRefreshesQuery, running, feedRefreshLimit); err != nil {
			return err
		}

		_, err := tx.ExecContext(ctx, interruptFeedRefreshesQuery, string(domain.FeedRefreshFailed), interruptedRefreshError, now.UnixMilli(), running)

		return err
	})
	if err != nil {
		return wrapRepositoryError(err, domain.ErrFeedRepositoryError)
	}

	return nil
}

// finishFeedRefresh reports whether the attempt was still running; false means
// the feed was deleted or the outcome was already recorded.
func finishFeedRefresh(ctx context.Context, tx *sql.Tx, attemptID string, feedID string, status domain.FeedRefreshStatus, errSummary *string, finishedAt time.Time) (bool, error) {
	result, err := tx.ExecContext(
		ctx,
		finishFeedRefreshQuery,
		string(status),
		errSummary,
		finishedAt.UnixMilli(),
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

	plan := domain.PlanFeedSync(entries, storedRefs, retention)
	if err := updateFeedSyncMeta(ctx, tx, feedID, meta); err != nil {
		return err
	}

	if err := applySyncUpdates(ctx, tx, feedID, plan.Updates); err != nil {
		return err
	}

	if err := insertSyncItems(ctx, tx, feedID, plan.NewItems); err != nil {
		return err
	}

	return deleteSyncItems(ctx, tx, feedID, plan.DeleteIDs)
}

func updateFeedSyncMeta(ctx context.Context, tx *sql.Tx, feedID string, meta domain.FeedSyncMeta) error {
	_, err := tx.ExecContext(
		ctx,
		`UPDATE feed SET title = ?, site_url = ?, icon_url = ? WHERE id = ?`,
		meta.Title,
		meta.SiteURL,
		meta.IconURL,
		feedID,
	)

	return err
}

const applySyncUpdateQuery = `
UPDATE feed_item
SET guid = ?1,
    url = ?2,
    extracted_content = CASE WHEN url IS ?2 THEN extracted_content ELSE NULL END,
    title = CASE WHEN read = 0 THEN ?3 ELSE title END,
    description = CASE WHEN read = 0 THEN ?4 ELSE description END,
    content = CASE WHEN read = 0 THEN ?5 ELSE content END,
    published_at = CASE WHEN read = 0 THEN ?6 ELSE published_at END
WHERE id = ?7 AND feed_id = ?8
  AND (guid IS NOT ?1 OR url IS NOT ?2 OR (read = 0 AND (
    title IS NOT ?3 OR description IS NOT ?4 OR content IS NOT ?5 OR published_at IS NOT ?6
  )))`

func applySyncUpdates(ctx context.Context, tx *sql.Tx, feedID string, updates []domain.PlannedFeedItem) error {
	for _, update := range updates {
		_, err := tx.ExecContext(
			ctx,
			applySyncUpdateQuery,
			update.GUID,
			optionalFeedItemURL(update.URL),
			update.Title,
			update.Description,
			update.Content,
			optionalTime(update.PublishedAt),
			update.ID,
			feedID,
		)
		if err != nil {
			return err
		}
	}

	return nil
}

func insertSyncItems(ctx context.Context, tx *sql.Tx, feedID string, items []domain.PlannedFeedItem) error {
	for _, item := range items {
		_, err := tx.ExecContext(
			ctx,
			`INSERT INTO feed_item (id, feed_id, guid, url, title, description, content, published_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			item.ID,
			feedID,
			item.GUID,
			optionalFeedItemURL(item.URL),
			item.Title,
			item.Description,
			item.Content,
			optionalTime(item.PublishedAt),
		)
		if err != nil {
			return err
		}
	}

	return nil
}

func optionalFeedItemURL(url *domain.NormalizedURL) any {
	if url == nil {
		return nil
	}

	return url.Raw()
}

func deleteSyncItems(ctx context.Context, tx *sql.Tx, feedID string, deleteIDs []string) error {
	if len(deleteIDs) == 0 {
		return nil
	}

	_, err := tx.ExecContext(ctx, `DELETE FROM feed_item WHERE feed_id = ? AND id IN (SELECT value FROM json_each(?))`, feedID, encodeIDs(deleteIDs))

	return err
}
