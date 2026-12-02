package sqlite

import (
	"context"
	"database/sql"
	"slices"
	"testing"
)

// Keep an idle connection so the seeded memdb survives while OpenMemory migrates it.
func openRawMemoryDB(t *testing.T, name string) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite", memoryDSN(name, true))
	if err != nil {
		t.Fatalf("open raw memory database: %v", err)
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close raw memory database: %v", err)
		}
	})

	return db
}

func createOKTable(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `CREATE TABLE ok_table (id TEXT PRIMARY KEY) STRICT`)

	return err
}

func failAfterPartialWrite(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(
		ctx,
		`CREATE TABLE partial_table (id TEXT PRIMARY KEY) STRICT;
		INSERT INTO partial_table (id) VALUES ('one');
		INSERT INTO missing_table (id) VALUES ('boom');`,
	)

	return err
}

func tableCount(t *testing.T, db *sql.DB, name string) int {
	t.Helper()

	var count int
	if err := db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&count); err != nil {
		t.Fatalf("count table %s: %v", name, err)
	}

	return count
}

func requireBrowserlessColumns(t *testing.T, db *sql.DB) {
	t.Helper()

	removed := queryStrings(t, db, `SELECT name FROM pragma_table_info('setting') WHERE name IN ('provider', 'jina_key', 'browser_endpoint')`)
	if len(removed) != 0 {
		t.Fatalf("setting columns %v still exist, want them dropped", removed)
	}

	want := []string{"browserless_residential_proxy:1:0", "browserless_token:0:", "browserless_url:0:"}
	query := `SELECT name || ':' || "notnull" || ':' || COALESCE(dflt_value, '') FROM pragma_table_info('setting') WHERE name LIKE 'browserless_%' ORDER BY name`
	if got := queryStrings(t, db, query); !slices.Equal(got, want) {
		t.Fatalf("browserless columns = %v, want %v", got, want)
	}
}

func seedFeedItemRows(t *testing.T, db *sql.DB, feedID string, count int) {
	t.Helper()

	seedFeedItemRange(t, db, feedID, 1, count)
}

func seedFeedItemRange(t *testing.T, db *sql.DB, feedID string, first, count int) {
	t.Helper()

	_, err := db.ExecContext(t.Context(), `
		WITH RECURSIVE seq(n) AS (SELECT ? WHERE ? > 0 UNION ALL SELECT n + 1 FROM seq WHERE n < ?)
		INSERT INTO feed_item (id, feed_id, url, title)
		SELECT printf('01950000-0000-7000-8000-%012x', n), ?, 'https://example.com/item/' || n, 'Item' FROM seq`, first, count, first+count-1, feedID)
	if err != nil {
		t.Fatalf("seed feed items: %v", err)
	}
}

func seedSavedPageRows(t *testing.T, db *sql.DB, count int) {
	t.Helper()

	_, err := db.ExecContext(context.Background(), `
		WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < ?)
		INSERT INTO saved_page (id, url, title, content)
		SELECT printf('01950000-0000-7000-8000-%012x', n), 'https://example.com/page/' || n, 'Page', 'Body' FROM seq`, count)
	if err != nil {
		t.Fatalf("seed saved pages: %v", err)
	}
}

func queryStrings(t *testing.T, db *sql.DB, query string, args ...any) []string {
	t.Helper()

	rows, err := db.QueryContext(context.Background(), query, args...)
	if err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	defer rows.Close()

	values := []string{}
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			t.Fatalf("scan %q: %v", query, err)
		}

		values = append(values, value)
	}

	if err := rows.Err(); err != nil {
		t.Fatalf("iterate %q: %v", query, err)
	}

	return values
}

func requireGooseVersions(t *testing.T, db *sql.DB, want ...int64) {
	t.Helper()

	rows, err := db.QueryContext(
		context.Background(),
		`SELECT version_id, is_applied FROM goose_db_version ORDER BY id`,
	)
	if err != nil {
		t.Fatalf("query goose_db_version: %v", err)
	}
	defer rows.Close()

	var got []int64
	for rows.Next() {
		var version int64
		var applied bool
		if err := rows.Scan(&version, &applied); err != nil {
			t.Fatalf("scan goose_db_version: %v", err)
		}
		if !applied {
			t.Fatalf("goose version %d has is_applied = false", version)
		}
		got = append(got, version)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate goose_db_version: %v", err)
	}

	if !slices.Equal(got, want) {
		t.Fatalf("goose versions = %v, want %v", got, want)
	}
}
