package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

// settingsQuery reads the singleton setting row with its kindle_schedule row
// (absent while scheduled sending is off) in one snapshot.
const settingsQuery = `SELECT retention, browserless, smtp, kindle, kindle_schedule.next_send_at
	FROM setting LEFT JOIN kindle_schedule ON kindle_schedule.setting_id = setting.id
	WHERE setting.id = 1`

type SettingRepo struct {
	read  *sql.DB
	write *sql.DB
}

type settingsRow struct {
	retention   int64
	browserless sql.NullString
	smtp        sql.NullString
	kindle      sql.NullString
	nextSendAt  sql.NullInt64
}

func (r *SettingRepo) Get(ctx context.Context) (domain.Settings, error) {
	row, err := loadSettingsRow(ctx, r.read)
	if err != nil {
		return domain.Settings{}, domain.NewError(domain.ErrSettingRepositoryError, err)
	}

	return settingsFromRow(row)
}

func settingsFromRow(row settingsRow) (domain.Settings, error) {
	browserless, err := browserlessFromColumn(row.browserless)
	if err != nil {
		return domain.Settings{}, err
	}

	smtp, err := smtpFromColumn(row.smtp)
	if err != nil {
		return domain.Settings{}, err
	}

	kindle, err := kindleFromColumn(row.kindle)
	if err != nil {
		return domain.Settings{}, err
	}

	scheduled := kindle != nil && kindle.Schedule != nil
	if scheduled != row.nextSendAt.Valid {
		return domain.Settings{}, corruptSetting("kindle", "schedule row mismatch")
	}

	if scheduled {
		kindle.NextSendAt = optionalMillis(row.nextSendAt)
	}

	return domain.Settings{
		Retention:   int(row.retention),
		Browserless: browserless,
		SMTP:        smtp,
		Kindle:      kindle,
	}, nil
}

func loadSettingsRow(ctx context.Context, querier rowQuerier) (settingsRow, error) {
	var s settingsRow
	err := querier.QueryRowContext(ctx, settingsQuery).Scan(
		&s.retention,
		&s.browserless,
		&s.smtp,
		&s.kindle,
		&s.nextSendAt,
	)

	return s, err
}

// updateSettingsInTx loads and validates the stored settings, applies change,
// and writes the result back in the same write transaction.
func (r *SettingRepo) updateSettingsInTx(ctx context.Context, change func(tx *sql.Tx, current domain.Settings) error) error {
	err := withTx(ctx, r.write, func(tx *sql.Tx) error {
		row, err := loadSettingsRow(ctx, tx)
		if err != nil {
			return err
		}

		current, err := settingsFromRow(row)
		if err != nil {
			return err
		}

		return change(tx, current)
	})
	if err != nil {
		return wrapRepositoryError(err, domain.ErrSettingRepositoryError)
	}

	return nil
}

// Fixed per-group statements keep column names out of string concatenation.
const (
	updateBrowserlessSetting = `UPDATE setting SET browserless = ? WHERE id = 1`
	updateSMTPSetting        = `UPDATE setting SET smtp = ? WHERE id = 1`
	updateKindleSetting      = `UPDATE setting SET kindle = ? WHERE id = 1`
)

// writeSettingColumn stores one group document. Deleting a group sets its
// column to NULL directly.
func writeSettingColumn(ctx context.Context, tx *sql.Tx, statement string, value any) error {
	encoded, err := encodeSetting(value)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, statement, encoded)

	return err
}

const pruneFeedItemsQuery = `DELETE FROM feed_item WHERE id IN (
	SELECT id FROM (
		SELECT id, ROW_NUMBER() OVER (PARTITION BY feed_id ORDER BY id DESC) AS position
		FROM feed_item
	) WHERE position > ?
)`

func loadRetention(ctx context.Context, tx *sql.Tx) (int, error) {
	var retention int
	err := tx.QueryRowContext(ctx, `SELECT retention FROM setting WHERE id = 1`).Scan(&retention)

	return retention, err
}

// updateRetentionInTx prunes before checking the budget so a decrease is judged by the
// counts it leaves behind.
func updateRetentionInTx(ctx context.Context, tx *sql.Tx, retention int) error {
	previous, err := loadRetention(ctx, tx)
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `UPDATE setting SET retention = ? WHERE id = 1`, retention); err != nil {
		return err
	}

	if retention < previous {
		if _, err := tx.ExecContext(ctx, pruneFeedItemsQuery, retention); err != nil {
			return err
		}
	}

	return checkFeedItemBudget(ctx, tx, retention)
}

func (r *SettingRepo) UpdateRetention(ctx context.Context, retention int) error {
	err := withTx(ctx, r.write, func(tx *sql.Tx) error {
		return updateRetentionInTx(ctx, tx, retention)
	})
	if err != nil {
		return wrapRepositoryError(err, domain.ErrSettingRepositoryError)
	}

	return nil
}

func (r *SettingRepo) UpdateBrowserless(ctx context.Context, browserless domain.BrowserlessSettings) error {
	return r.updateSettingsInTx(ctx, func(tx *sql.Tx, current domain.Settings) error {
		if browserless.Token == nil && current.Browserless != nil {
			browserless.Token = current.Browserless.Token
		}

		return writeSettingColumn(ctx, tx, updateBrowserlessSetting, browserlessToStored(browserless))
	})
}

func (r *SettingRepo) DeleteBrowserlessToken(ctx context.Context) error {
	return r.updateSettingsInTx(ctx, func(tx *sql.Tx, current domain.Settings) error {
		if current.Browserless == nil {
			return nil
		}

		cleared := *current.Browserless
		cleared.Token = nil

		return writeSettingColumn(ctx, tx, updateBrowserlessSetting, browserlessToStored(cleared))
	})
}

func (r *SettingRepo) DeleteBrowserless(ctx context.Context) error {
	if _, err := r.write.ExecContext(ctx, `UPDATE setting SET browserless = NULL WHERE id = 1`); err != nil {
		return domain.NewError(domain.ErrSettingRepositoryError, err)
	}

	return nil
}

func (r *SettingRepo) UpdateSMTP(ctx context.Context, smtp domain.SMTPSettings) error {
	return r.updateSettingsInTx(ctx, func(tx *sql.Tx, current domain.Settings) error {
		if smtp.Password == nil && current.SMTP != nil {
			smtp.Password = current.SMTP.Password
		}

		return writeSettingColumn(ctx, tx, updateSMTPSetting, smtpToStored(smtp))
	})
}

func (r *SettingRepo) DeleteSMTPPassword(ctx context.Context) error {
	return r.updateSettingsInTx(ctx, func(tx *sql.Tx, current domain.Settings) error {
		if current.SMTP == nil {
			return nil
		}

		cleared := *current.SMTP
		cleared.Password = nil

		return writeSettingColumn(ctx, tx, updateSMTPSetting, smtpToStored(cleared))
	})
}

func (r *SettingRepo) DeleteSMTP(ctx context.Context) error {
	if _, err := r.write.ExecContext(ctx, `UPDATE setting SET smtp = NULL WHERE id = 1`); err != nil {
		return domain.NewError(domain.ErrSettingRepositoryError, err)
	}

	return nil
}

// UpdateKindle owns the kindle_schedule row: it is deleted while the schedule
// is off, and created or recomputed from now when the schedule is newly enabled
// or its hour, minute, or timezone changed. An unchanged schedule keeps its
// stored next send time; kindle.NextSendAt is ignored.
func (r *SettingRepo) UpdateKindle(ctx context.Context, kindle domain.KindleSettings, now time.Time) error {
	// An out-of-range schedule has no occurrence, and computing its next send
	// time would never return while holding the only writer.
	if kindle.Schedule != nil {
		if _, err := domain.ValidateKindleSchedule(*kindle.Schedule); err != nil {
			return err
		}
	}

	return r.updateSettingsInTx(ctx, func(tx *sql.Tx, current domain.Settings) error {
		if current.SMTP == nil {
			return domain.NewError(domain.ErrSMTPNotConfigured, nil)
		}

		if err := writeSettingColumn(ctx, tx, updateKindleSetting, kindleToStored(kindle)); err != nil {
			return err
		}

		return saveKindleScheduleInTx(ctx, tx, current.Kindle, kindle.Schedule, now)
	})
}

func saveKindleScheduleInTx(ctx context.Context, tx *sql.Tx, current *domain.KindleSettings, schedule *domain.KindleSchedule, now time.Time) error {
	if schedule == nil {
		_, err := tx.ExecContext(ctx, `DELETE FROM kindle_schedule WHERE setting_id = 1`)

		return err
	}

	if current != nil && current.Schedule != nil && *current.Schedule == *schedule {
		return nil
	}

	loc, err := domain.LoadKindleLocation(schedule.Timezone)
	if err != nil {
		return err
	}

	nextSendAt := timeToMillis(domain.NextKindleOccurrence(*schedule, loc, now))
	_, err = tx.ExecContext(ctx, `INSERT INTO kindle_schedule (setting_id, next_send_at) VALUES (1, ?)
		ON CONFLICT (setting_id) DO UPDATE SET next_send_at = excluded.next_send_at`, nextSendAt)

	return err
}
