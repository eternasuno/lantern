package sqlite

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"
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

func TestApplyGoMigrationsRollsBackFailedMigration(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := openRawMemoryDB(t, testDatabaseName(t))

	err := applyGoMigrations(
		ctx,
		db,
		goose.NewGoMigration(1, &goose.GoFunc{RunTx: createOKTable}, nil),
		goose.NewGoMigration(2, &goose.GoFunc{RunTx: failAfterPartialWrite}, nil),
	)
	if err == nil {
		t.Fatal("expected failing migration to return an error")
	}

	if got := tableCount(t, db, "partial_table"); got != 0 {
		t.Fatalf("partial_table count = %d, want 0 after rollback", got)
	}

	if got := tableCount(t, db, "ok_table"); got != 1 {
		t.Fatalf("ok_table count = %d, want 1 from prior committed migration", got)
	}

	requireGooseVersions(t, db, 0, 1)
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

	if got := tableCount(t, rawDB, "folder"); got != 0 {
		t.Fatalf("folder table count = %d, want 0 after rollback", got)
	}

	requireGooseVersions(t, rawDB, 0)
}

func TestOpenFreshDatabaseCreatesSchema(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)

	requireGooseVersions(t, store.ReadDB(), 0, 1)

	wantTables := []string{"feed", "feed_item", "feed_refresh", "feed_schedule", "folder", "kindle_schedule", "kindle_send", "saved_page", "setting"}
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
