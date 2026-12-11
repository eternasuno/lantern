package migrations

import (
	"context"
	"database/sql"
)

const schemaV4 = `
CREATE TABLE api_token (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	token_hash BLOB NOT NULL UNIQUE,
	created_at INTEGER NOT NULL
) STRICT;
`

func apiTokenUp(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, schemaV4)

	return err
}
