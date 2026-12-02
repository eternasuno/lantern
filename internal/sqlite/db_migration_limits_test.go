package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eternasuno/reader/internal/domain"
	"github.com/eternasuno/reader/internal/sqlite/migrations"
)

func TestSnapshotLimitMigration(t *testing.T) {
	for _, test := range []struct {
		name      string
		feedItems int
		saved     int
		overflow  string
	}{
		{name: "small database", feedItems: 2, saved: 3},
		{name: "feed item overflow", feedItems: 10001, saved: 3, overflow: "feed_item"},
		{name: "saved page overflow", feedItems: 2, saved: 10001, overflow: "saved_page"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			db, err := sql.Open("sqlite", sqliteDSN(filepath.Join(t.TempDir(), "v3.db"), true))
			if err != nil {
				t.Fatalf("open v3 db: %v", err)
			}
			defer db.Close()

			if err := applyGoMigrations(ctx, db, migrations.All()[:3]...); err != nil {
				t.Fatalf("apply v1 through v3: %v", err)
			}

			if _, err := db.ExecContext(ctx, `INSERT INTO feed (id, url, title) VALUES ('feed', 'https://example.com/feed', 'Feed')`); err != nil {
				t.Fatalf("seed feed: %v", err)
			}

			seedFeedItemRows(t, db, "feed", test.feedItems)
			seedSavedPageRows(t, db, test.saved)

			err = applyGoMigrations(ctx, db, migrations.All()[:4]...)
			if test.overflow == "" {
				if err != nil {
					t.Fatalf("apply v4: %v", err)
				}

				requireGooseVersions(t, db, 0, 1, 2, 3, 4)
			} else {
				want := test.overflow + " has 10001 rows, exceeding the snapshot limit of 10000"
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("apply v4 = %v, want %q", err, want)
				}

				requireGooseVersions(t, db, 0, 1, 2, 3)
			}

			requireSnapshotRowCount(t, db, "feed_item", test.feedItems)
			requireSnapshotRowCount(t, db, "saved_page", test.saved)
		})
	}
}

func TestFeedItemBudgetMigration(t *testing.T) {
	for _, test := range []struct {
		name      string
		stored    []int
		retention int
		wantError string
	}{
		{name: "small database", stored: []int{1, 1}, retention: 2},
		{name: "at capacity", stored: []int{1, 1}, retention: 5000},
		{name: "budget exceeded", stored: []int{1, 1}, retention: 5001, wantError: "feeds may hold 10002 items with retention 5001, exceeding the feed item budget of 10000"},
		{name: "excess stored items at capacity", stored: []int{9998, 0}, retention: 2},
		{name: "excess stored items let other feeds overflow", stored: []int{9999, 0}, retention: 2, wantError: "feeds may hold 10001 items with retention 2, exceeding the feed item budget of 10000"},
		{name: "retention exceeded", retention: 10001, wantError: "retention 10001 is outside 1..10000"},
		{name: "zero retention", retention: 0, wantError: "retention 0 is outside 1..10000"},
		{name: "negative retention", retention: -1, wantError: "retention -1 is outside 1..10000"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			db, err := sql.Open("sqlite", sqliteDSN(filepath.Join(t.TempDir(), "v4.db"), true))
			if err != nil {
				t.Fatalf("open v4 db: %v", err)
			}
			defer db.Close()

			if err := applyGoMigrations(ctx, db, migrations.All()[:4]...); err != nil {
				t.Fatalf("apply v1 through v4: %v", err)
			}

			seedBudgetMigrationFeeds(ctx, t, db, test.stored)

			if _, err := db.ExecContext(ctx, `UPDATE setting SET retention = ? WHERE id = 1`, test.retention); err != nil {
				t.Fatalf("seed retention: %v", err)
			}

			err = applyGoMigrations(ctx, db, migrations.All()...)
			if test.wantError == "" {
				if err != nil {
					t.Fatalf("apply v5: %v", err)
				}

				requireGooseVersions(t, db, 0, 1, 2, 3, 4, 5)
			} else {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("apply v5 = %v, want %q", err, test.wantError)
				}

				requireGooseVersions(t, db, 0, 1, 2, 3, 4)
			}

			total := 0
			for _, n := range test.stored {
				total += n
			}

			requireSnapshotRowCount(t, db, "feed", len(test.stored))
			requireSnapshotRowCount(t, db, "feed_item", total)

			var retention int
			if err := db.QueryRowContext(ctx, `SELECT retention FROM setting WHERE id = 1`).Scan(&retention); err != nil || retention != test.retention {
				t.Fatalf("retention after migration = %d, err %v, want %d", retention, err, test.retention)
			}
		})
	}
}

func requireSnapshotRowCount(t *testing.T, db *sql.DB, table string, want int) {
	t.Helper()

	var count int
	if err := db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM `+table).Scan(&count); err != nil || count != want {
		t.Fatalf("%s row count = %d, err %v, want %d", table, count, err, want)
	}
}

func seedBudgetMigrationFeeds(ctx context.Context, t *testing.T, db *sql.DB, stored []int) {
	t.Helper()

	next := uint64(1)
	for _, n := range stored {
		feedID := domain.NewID()
		if _, err := db.ExecContext(ctx, `INSERT INTO feed (id, url, title) VALUES (?, ?, 'Feed')`, feedID, "https://example.com/"+feedID); err != nil {
			t.Fatalf("seed feed: %v", err)
		}

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatalf("begin seed: %v", err)
		}

		for range n {
			if _, err := tx.ExecContext(ctx, `INSERT INTO feed_item (id, feed_id, url, title) VALUES (?, ?, ?, 'Item')`, fixedTestID(next), feedID, fmt.Sprintf("https://example.com/item/%d", next)); err != nil {
				t.Fatalf("seed feed item: %v", err)
			}

			next++
		}

		if err := tx.Commit(); err != nil {
			t.Fatalf("commit seed: %v", err)
		}
	}
}
