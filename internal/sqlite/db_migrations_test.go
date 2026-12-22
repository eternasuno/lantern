package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"
	modernsqlite "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/eternasuno/lantern/internal/sqlite/migrations"
)

func TestOpenMigratesDatabase(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	name := testDatabaseName(t)
	holder := openRawMemoryDB(t, name)
	if err := holder.PingContext(ctx); err != nil {
		t.Fatalf("hold database open: %v", err)
	}

	store, err := OpenMemory(ctx, name)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}

	t.Cleanup(func() { _ = store.Close() })

	if got := store.WriteDB().Stats().MaxOpenConnections; got != 1 {
		t.Fatalf("write pool max open connections = %d, want 1", got)
	}

	if got := store.ReadDB().Stats().MaxOpenConnections; got != readPoolConnections {
		t.Fatalf("read pool max open connections = %d, want %d", got, readPoolConnections)
	}

	settings, err := store.Settings().Get(ctx)
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}

	if settings.Retention != 100 {
		t.Fatalf("default settings = %+v, want retention 100", settings)
	}

	if settings.SMTP != nil || settings.Kindle != nil || settings.Browserless != nil {
		t.Fatalf("default settings carry unexpected optional values: %+v", settings)
	}

	const updatedRetention = 99
	if err := store.Settings().UpdateRetention(ctx, updatedRetention); err != nil {
		t.Fatalf("update retention: %v", err)
	}

	if err := store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	reopened, err := OpenMemory(ctx, name)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}

	defer reopened.Close()

	reloaded, err := reopened.Settings().Get(ctx)
	if err != nil {
		t.Fatalf("get settings after reopen: %v", err)
	}

	if reloaded.Retention != updatedRetention {
		t.Fatalf("settings after reopen = %+v, want retention %d", reloaded, updatedRetention)
	}
}

func TestOpenFailsAndRollsBackWhenInitMigrationFails(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	name := testDatabaseName(t)
	rawDB := openRawMemoryDB(t, name)

	if _, err := rawDB.ExecContext(ctx, `CREATE TABLE feed (id TEXT PRIMARY KEY) STRICT`); err != nil {
		t.Fatalf("create conflicting feed table: %v", err)
	}

	store, err := OpenMemory(ctx, name)
	if err == nil {
		_ = store.Close()
		t.Fatal("expected OpenMemory to fail when migration 1 fails")
	}
	if store != nil {
		t.Fatalf("store = %v, want nil on migration failure", store)
	}
	if !strings.Contains(err.Error(), "apply migrations") {
		t.Fatalf("error = %v, want migration error", err)
	}

	if got := queryStrings(t, rawDB, `SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, "folder"); len(got) != 0 {
		t.Fatalf("folder table names = %v, want empty after rollback", got)
	}

	requireGooseVersions(t, rawDB, 0)
}

func TestOpenFreshDatabaseCreatesSchema(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)

	requireGooseVersions(t, store.ReadDB(), 0, 1, 2, 3, 4, 5)

	wantTables := []string{"api_token", "feed", "feed_item", "feed_refresh", "feed_schedule", "folder", "kindle_schedule", "kindle_send", "saved_page", "setting"}
	if got := queryStrings(t, store.ReadDB(), `SELECT name FROM pragma_table_list WHERE schema = 'main' AND strict = 1 AND name NOT LIKE 'sqlite_%' ORDER BY name`); !slices.Equal(got, wantTables) {
		t.Fatalf("strict tables = %v, want %v", got, wantTables)
	}

	if got := queryStrings(t, store.ReadDB(), `SELECT name FROM sqlite_master WHERE type = 'trigger' OR sql LIKE '%CHECK%'`); len(got) != 0 {
		t.Fatalf("schema objects with triggers or CHECK constraints = %v, want none", got)
	}

	if got := queryStrings(t, store.ReadDB(), `SELECT id || ':' || COALESCE(browserless, smtp, kindle, 'none') FROM setting`); !slices.Equal(got, []string{"1:none"}) {
		t.Fatalf("seeded setting rows = %v, want the single unconfigured row", got)
	}

	requireSettingColumns(t, store.ReadDB())

	if got := queryStrings(t, store.ReadDB(), `SELECT name FROM pragma_table_info('feed_refresh') WHERE name = 'finished_at' AND "notnull" = 0`); !slices.Equal(got, []string{"finished_at"}) {
		t.Fatalf("nullable feed_refresh columns = %v, want finished_at", got)
	}

	if got := queryStrings(t, store.ReadDB(), `SELECT name FROM sqlite_master WHERE type = 'index' AND tbl_name IN ('feed_schedule', 'kindle_schedule') AND sql IS NOT NULL ORDER BY name`); !slices.Equal(got, []string{"feed_schedule_next"}) {
		t.Fatalf("explicit schedule indexes = %v, want feed_schedule_next", got)
	}

	wantScheduleColumns := []string{"setting_id:INTEGER:1", "next_send_at:INTEGER:0"}
	if got := queryStrings(t, store.ReadDB(), `SELECT name || ':' || type || ':' || pk FROM pragma_table_info('kindle_schedule') ORDER BY cid`); !slices.Equal(got, wantScheduleColumns) {
		t.Fatalf("kindle_schedule columns = %v, want %v", got, wantScheduleColumns)
	}
}

func TestOpenFreshDatabaseCreatesAPITokenColumns(t *testing.T) {
	t.Parallel()

	db := newTestStore(t).ReadDB()
	want := []string{"id:TEXT:1:1", "name:TEXT:0:1", "token_hash:BLOB:0:1", "created_at:INTEGER:0:1"}
	got := queryStrings(t, db, `SELECT name || ':' || type || ':' || pk || ':' || "notnull" FROM pragma_table_info('api_token') ORDER BY cid`)
	if !slices.Equal(got, want) {
		t.Fatalf("api_token columns = %v, want %v", got, want)
	}
}

func openMemoryAtVersion(ctx context.Context, t *testing.T, version int) (string, *sql.DB) {
	t.Helper()

	name := testDatabaseName(t)
	db := openRawMemoryDB(t, name)
	provider, err := goose.NewProvider(
		goose.DialectSQLite3,
		db,
		nil,
		goose.WithDisableGlobalRegistry(true),
		goose.WithGoMigrations(migrations.All()[:version]...),
	)
	if err != nil {
		t.Fatalf("create version %d migration provider: %v", version, err)
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("apply migrations through version %d: %v", version, err)
	}

	return name, db
}

func TestFeedItemGUIDMigrationPreservesExistingItems(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	name, db := openMemoryAtVersion(ctx, t, 1)

	_, err := db.ExecContext(ctx, `
		INSERT INTO feed (id, url, title) VALUES ('feed', 'https://example.com/feed', 'Feed');
		INSERT INTO feed_item (id, feed_id, url, title, description, content, extracted_content, published_at, read)
		VALUES ('legacy', 'feed', 'https://example.com/item', 'Legacy', '<p>Summary</p>', '<p>Body</p>', '<p>Cached</p>', 123, 1);`)
	if err != nil {
		t.Fatalf("seed version 1 feed and item: %v", err)
	}

	store, err := OpenMemory(ctx, name)
	if err != nil {
		t.Fatalf("upgrade version 1 database: %v", err)
	}

	t.Cleanup(func() { _ = store.Close() })
	requireGooseVersions(t, db, 0, 1, 2, 3, 4, 5)

	preserved := queryStrings(t, db, `
		SELECT id FROM feed_item
		WHERE feed_id = 'feed' AND guid IS NULL AND url = 'https://example.com/item' AND title = 'Legacy'
		  AND description = '<p>Summary</p>' AND content = '<p>Body</p>' AND extracted_content = '<p>Cached</p>'
		  AND published_at = 123 AND read = 1`)
	if !slices.Equal(preserved, []string{"legacy"}) {
		t.Fatalf("preserved legacy item IDs = %v, want [legacy]", preserved)
	}

	const insertItem = `INSERT INTO feed_item (id, feed_id, guid, url, title) VALUES (?, ?, ?, 'https://example.com/item', 'Item')`
	for _, guid := range []string{"g1", "g2"} {
		if _, err := db.ExecContext(ctx, insertItem, guid, "feed", guid); err != nil {
			t.Fatalf("insert GUID %q with the shared URL: %v", guid, err)
		}
	}

	_, err = db.ExecContext(ctx, insertItem, "duplicate", "feed", "g1")
	var sqliteErr *modernsqlite.Error
	if !errors.As(err, &sqliteErr) || sqliteErr.Code() != sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		t.Fatalf("duplicate feed and GUID insert error = %v, want SQLITE_CONSTRAINT_UNIQUE", err)
	}

	if _, err := db.ExecContext(ctx, `INSERT INTO feed (id, url, title) VALUES ('second', 'https://example.com/second', 'Second')`); err != nil {
		t.Fatalf("insert second feed: %v", err)
	}

	if _, err := db.ExecContext(ctx, insertItem, "second-item", "second", "g1"); err != nil {
		t.Fatalf("insert the same GUID under the second feed: %v", err)
	}
}

func TestFeedItemOptionalURLMigrationPreservesExistingItems(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	name, db := openMemoryAtVersion(ctx, t, 2)

	requireGooseVersions(t, db, 0, 1, 2)

	_, err := db.ExecContext(ctx, `
		INSERT INTO feed (id, url, title) VALUES ('feed', 'https://example.com/feed', 'Feed');
		INSERT INTO feed_item (id, feed_id, guid, url, title, description, content, extracted_content, published_at, read)
		VALUES ('linked', 'feed', 'g1', 'https://example.com/item', 'Linked', '<p>Summary</p>', '<p>Body</p>', '<p>Cached</p>', 123, 1);`)
	if err != nil {
		t.Fatalf("seed version 2 feed and item: %v", err)
	}

	store, err := OpenMemory(ctx, name)
	if err != nil {
		t.Fatalf("upgrade version 2 database: %v", err)
	}

	t.Cleanup(func() { _ = store.Close() })
	requireGooseVersions(t, db, 0, 1, 2, 3, 4, 5)

	preserved := queryStrings(t, db, `
		SELECT id FROM feed_item
		WHERE feed_id = 'feed' AND guid = 'g1' AND url = 'https://example.com/item' AND title = 'Linked'
		  AND description = '<p>Summary</p>' AND content = '<p>Body</p>' AND extracted_content = '<p>Cached</p>'
		  AND published_at = 123 AND read = 1`)
	if !slices.Equal(preserved, []string{"linked"}) {
		t.Fatalf("preserved item IDs = %v, want [linked]", preserved)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO feed_item (id, feed_id, guid, title) VALUES ('linkless', 'feed', 'g2', 'Linkless')`); err != nil {
		t.Fatalf("insert item without URL after migration: %v", err)
	}
}

func TestFeedValidatorsMigrationPreservesExistingSchedule(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	name, db := openMemoryAtVersion(ctx, t, 4)
	requireGooseVersions(t, db, 0, 1, 2, 3, 4)

	_, err := db.ExecContext(ctx, `INSERT INTO feed (id, url, title) VALUES (?, ?, ?)`, "feed", "https://example.com/feed", "Feed")
	if err != nil {
		t.Fatalf("seed version 4 feed: %v", err)
	}

	_, err = db.ExecContext(ctx, `INSERT INTO feed_schedule (feed_id, next_refresh_at, last_success_at, consecutive_failures, last_error)
		VALUES (?, ?, ?, ?, ?)`, "feed", 456, 123, 2, "timeout")
	if err != nil {
		t.Fatalf("seed version 4 schedule: %v", err)
	}

	store, err := OpenMemory(ctx, name)
	if err != nil {
		t.Fatalf("upgrade version 4 database: %v", err)
	}

	t.Cleanup(func() { _ = store.Close() })
	requireGooseVersions(t, db, 0, 1, 2, 3, 4, 5)

	preserved := queryStrings(t, db, `SELECT feed_id FROM feed_schedule
		WHERE next_refresh_at = ? AND last_success_at = ? AND consecutive_failures = ? AND last_error = ?
		  AND etag IS NULL AND last_modified IS NULL`, 456, 123, 2, "timeout")
	if !slices.Equal(preserved, []string{"feed"}) {
		t.Fatalf("preserved schedules with null validators = %v, want [feed]", preserved)
	}
}
