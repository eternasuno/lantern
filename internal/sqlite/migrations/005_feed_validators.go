package migrations

import (
	"context"
	"database/sql"
)

const schemaV5 = `
ALTER TABLE feed_schedule ADD COLUMN etag TEXT;
ALTER TABLE feed_schedule ADD COLUMN last_modified TEXT;
`

func feedValidatorsUp(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, schemaV5)

	return err
}
