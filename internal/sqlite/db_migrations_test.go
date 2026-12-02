package sqlite

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"

	"github.com/eternasuno/reader/internal/domain"
	"github.com/eternasuno/reader/internal/sqlite/migrations"
)

func TestOpenMigratesDatabase(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "nested", "state", "reader.db")
	ctx := context.Background()

	store, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}

	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("stat database file: %v", err)
	}

	if got := store.WriteDB().Stats().MaxOpenConnections; got != 1 {
		t.Fatalf("write pool max open connections = %d, want 1", got)
	}

	if got := store.ReadDB().Stats().MaxOpenConnections; got != readPoolConnections {
		t.Fatalf("read pool max open connections = %d, want %d", got, readPoolConnections)
	}

	for _, db := range []*sql.DB{store.WriteDB(), store.ReadDB()} {
		var journalMode string
		if err := db.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&journalMode); err != nil {
			t.Fatalf("read journal mode: %v", err)
		}

		if journalMode != "wal" {
			t.Fatalf("journal mode = %q, want wal", journalMode)
		}
	}

	for _, table := range []string{"folder", "feed", "feed_item", "saved_page", "feed_schedule", "feed_refresh", "setting", "kindle_schedule", "kindle_send"} {
		var name string
		err := store.ReadDB().
			QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, table).
			Scan(&name)
		if err != nil {
			t.Fatalf("table %q is missing: %v", table, err)
		}
	}

	if got := tableCount(t, store.ReadDB(), "kindle_send_book"); got != 0 {
		t.Fatalf("kindle_send_book tables = %d, want none", got)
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

	if err := store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	reopened, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}

	defer reopened.Close()

	reloaded, err := reopened.Settings().Get(ctx)
	if err != nil {
		t.Fatalf("get settings after reopen: %v", err)
	}

	if reloaded.Retention != 100 {
		t.Fatalf("settings after reopen = %+v, want retention 100", reloaded)
	}
}

func TestApplyGoMigrationsRollsBackFailedMigration(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "migration-rollback.db")

	db, err := sql.Open("sqlite", sqliteDSN(dbPath, true))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	db.SetMaxOpenConns(1)
	defer func() { _ = db.Close() }()

	err = applyGoMigrations(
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
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "broken.db")

	rawDB, err := sql.Open("sqlite", sqliteDSN(dbPath, true))
	if err != nil {
		t.Fatalf("open raw db: %v", err)
	}

	if _, err := rawDB.ExecContext(ctx, `CREATE TABLE feed (id TEXT PRIMARY KEY) STRICT`); err != nil {
		_ = rawDB.Close()
		t.Fatalf("create conflicting feed table: %v", err)
	}

	if err := rawDB.Close(); err != nil {
		t.Fatalf("close raw db: %v", err)
	}

	store, err := Open(ctx, dbPath)
	if err == nil {
		_ = store.Close()
		t.Fatal("expected Open to fail when migration 1 fails")
	}
	if store != nil {
		t.Fatalf("store = %v, want nil on migration failure", store)
	}
	if !strings.Contains(err.Error(), "apply migrations") {
		t.Fatalf("error = %v, want migration error", err)
	}

	checkDB, err := sql.Open("sqlite", sqliteDSN(dbPath, true))
	if err != nil {
		t.Fatalf("reopen raw db: %v", err)
	}
	defer func() { _ = checkDB.Close() }()

	var folderCount int
	if err := checkDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'folder'`).Scan(&folderCount); err != nil {
		t.Fatalf("check folder table: %v", err)
	}
	if folderCount != 0 {
		t.Fatalf("folder table count = %d, want 0 after rollback", folderCount)
	}

	requireGooseVersions(t, checkDB, 0)
}

func TestKindleLanguageMigrationDefaultsExistingSettingsToChinese(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "v1.db")

	v1, err := sql.Open("sqlite", sqliteDSN(dbPath, true))
	if err != nil {
		t.Fatalf("open v1 db: %v", err)
	}

	v1.SetMaxOpenConns(1)
	if err := applyGoMigrations(ctx, v1, migrations.All()[0]); err != nil {
		t.Fatalf("apply v1 migration: %v", err)
	}

	_, err = v1.ExecContext(ctx, `UPDATE setting SET sender_email = 'reader@example.com', smtp_host = 'smtp.example.com', smtp_port = 465, smtp_security = 'tls', kindle_email = 'reader@kindle.com' WHERE id = 1`)
	if err != nil {
		t.Fatalf("seed v1 settings: %v", err)
	}

	if err := v1.Close(); err != nil {
		t.Fatalf("close v1 db: %v", err)
	}

	store, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("open migrated store: %v", err)
	}
	defer store.Close()

	settings, err := store.Settings().Get(ctx)
	if err != nil {
		t.Fatalf("get migrated settings: %v", err)
	}

	if settings.Kindle == nil || settings.Kindle.KindleEmail != "reader@kindle.com" || settings.Kindle.Language != domain.KindleLanguageChinese {
		t.Fatalf("migrated kindle settings = %+v, want reader@kindle.com in zh", settings.Kindle)
	}
}

func TestBrowserlessMigrationDropsExtractorColumnsAndKeepsOtherSettings(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "v2.db")

	v2, err := sql.Open("sqlite", sqliteDSN(dbPath, true))
	if err != nil {
		t.Fatalf("open v2 db: %v", err)
	}

	v2.SetMaxOpenConns(1)
	if err := applyGoMigrations(ctx, v2, migrations.All()[:2]...); err != nil {
		t.Fatalf("apply v1 and v2 migrations: %v", err)
	}

	seed := `UPDATE setting SET retention = 250, provider = 'browser', jina_key = 'jina-secret', browser_endpoint = 'wss://browser.internal:3000',
		sender_email = 'sender@example.com', smtp_host = 'smtp.example.com', smtp_port = 465, smtp_security = 'tls', smtp_user = 'smtp-user', smtp_password = 'smtp-password',
		kindle_email = 'reader@kindle.com', kindle_language = 'en', send_hour = 8, send_minute = 30, timezone = 'UTC' WHERE id = 1`
	if _, err := v2.ExecContext(ctx, seed); err != nil {
		t.Fatalf("seed v2 settings: %v", err)
	}

	if _, err := v2.ExecContext(ctx, `INSERT INTO kindle_schedule (id, setting_id, next_send_at) VALUES ('schedule-1', 1, 1717230600000)`); err != nil {
		t.Fatalf("seed v2 kindle schedule: %v", err)
	}

	if err := v2.Close(); err != nil {
		t.Fatalf("close v2 db: %v", err)
	}

	store, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("open migrated store: %v", err)
	}
	defer store.Close()

	requireGooseVersions(t, store.ReadDB(), 0, 1, 2, 3, 4, 5)
	requireBrowserlessColumns(t, store.ReadDB())

	settings, err := store.Settings().Get(ctx)
	if err != nil {
		t.Fatalf("get migrated settings: %v", err)
	}

	requireMigratedV2Settings(t, settings)
}

func requireMigratedV2Settings(t *testing.T, settings domain.Settings) {
	t.Helper()

	if settings.Retention != 250 || settings.Browserless != nil {
		t.Fatalf("migrated settings = %+v, want retention 250 and no browserless", settings)
	}

	wantSMTP := domain.SMTPSettings{SenderEmail: "sender@example.com", Host: "smtp.example.com", Port: 465, Security: domain.SMTPSecurityTLS, User: ptr("smtp-user"), Password: ptr("smtp-password")}
	if settings.SMTP == nil {
		t.Fatal("migrated smtp settings are missing")
	}

	assertSMTPSettings(t, *settings.SMTP, wantSMTP)

	wantKindle := domain.KindleSettings{KindleEmail: "reader@kindle.com", Schedule: &domain.KindleSchedule{Hour: 8, Minute: 30, Timezone: "UTC"}}
	if settings.Kindle == nil {
		t.Fatal("migrated kindle settings are missing")
	}

	assertKindleSettings(t, *settings.Kindle, wantKindle)

	if settings.Kindle.Language != domain.KindleLanguageEnglish {
		t.Fatalf("migrated kindle language = %q, want en", settings.Kindle.Language)
	}

	if settings.Kindle.NextSendAt == nil || settings.Kindle.NextSendAt.UnixMilli() != 1717230600000 {
		t.Fatalf("migrated next send at = %v, want 1717230600000 ms preserved", settings.Kindle.NextSendAt)
	}
}

func TestOpenFreshDatabaseRunsAllMigrations(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "fresh.db"))
	if err != nil {
		t.Fatalf("open fresh store: %v", err)
	}
	defer store.Close()

	requireGooseVersions(t, store.ReadDB(), 0, 1, 2, 3, 4, 5)

	wantTables := []string{"feed", "feed_item", "feed_refresh", "feed_schedule", "folder", "kindle_schedule", "kindle_send", "saved_page", "setting"}
	if got := queryStrings(t, store.ReadDB(), `SELECT name FROM pragma_table_list WHERE schema = 'main' AND strict = 1 AND name NOT LIKE 'sqlite_%' ORDER BY name`); !slices.Equal(got, wantTables) {
		t.Fatalf("strict tables = %v, want %v", got, wantTables)
	}

	if got := queryStrings(t, store.ReadDB(), `SELECT name FROM sqlite_master WHERE type = 'trigger' OR sql LIKE '%CHECK%'`); len(got) != 0 {
		t.Fatalf("schema objects with triggers or CHECK constraints = %v, want none", got)
	}

	if got := queryStrings(t, store.ReadDB(), `SELECT id || ':' || COALESCE(timezone, 'none') FROM setting`); !slices.Equal(got, []string{"1:none"}) {
		t.Fatalf("seeded setting rows = %v, want the single row without a timezone", got)
	}

	if got := queryStrings(t, store.ReadDB(), `SELECT name FROM pragma_table_info('setting') WHERE name = 'schedule_updated_at'`); len(got) != 0 {
		t.Fatalf("setting columns = %v, want no schedule_updated_at", got)
	}

	requireBrowserlessColumns(t, store.ReadDB())

	if got := queryStrings(t, store.ReadDB(), `SELECT name FROM pragma_table_info('feed_refresh') WHERE name = 'finished_at' AND "notnull" = 0`); !slices.Equal(got, []string{"finished_at"}) {
		t.Fatalf("nullable feed_refresh columns = %v, want finished_at", got)
	}

	if got := queryStrings(t, store.ReadDB(), `SELECT name FROM sqlite_master WHERE type = 'index' AND name IN ('feed_schedule_next', 'kindle_schedule_setting') ORDER BY name`); !slices.Equal(got, []string{"feed_schedule_next", "kindle_schedule_setting"}) {
		t.Fatalf("schedule indexes = %v, want feed_schedule_next and kindle_schedule_setting", got)
	}
}
