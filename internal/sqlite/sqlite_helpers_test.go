package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/eternasuno/lantern/internal/domain"
)

func testSMTPSettings() domain.SMTPSettings {
	return domain.SMTPSettings{
		SenderEmail: "sender@example.com",
		Host:        "smtp.example.com",
		Port:        587,
		Security:    domain.SMTPSecuritySTARTTLS,
		User:        new("smtp-user"),
		Password:    new("smtp-password"),
	}
}

func configureKindleDeliveryForTest(t *testing.T, store *Store, kindle domain.KindleSettings, now time.Time) {
	t.Helper()

	ctx := context.Background()
	if err := store.Settings().UpdateSMTP(ctx, testSMTPSettings()); err != nil {
		t.Fatalf("update smtp: %v", err)
	}

	if err := store.Settings().UpdateKindle(ctx, kindle, now); err != nil {
		t.Fatalf("update kindle: %v", err)
	}
}

var corruptScheduleStatements = map[string]string{
	"missing schedule row":          `DELETE FROM kindle_schedule WHERE setting_id = 1`,
	"unexpected schedule row":       `UPDATE setting SET kindle = json_remove(kindle, '$.schedule') WHERE id = 1`,
	"hour above 23":                 `UPDATE setting SET kindle = json_set(kindle, '$.schedule.hour', 24) WHERE id = 1`,
	"minute above 55":               `UPDATE setting SET kindle = json_set(kindle, '$.schedule.minute', 60) WHERE id = 1`,
	"minute not a multiple of five": `UPDATE setting SET kindle = json_set(kindle, '$.schedule.minute', 7) WHERE id = 1`,
	"unloadable timezone":           `UPDATE setting SET kindle = json_set(kindle, '$.schedule.timezone', 'Mars/Olympus_Mons') WHERE id = 1`,
	"padded timezone":               `UPDATE setting SET kindle = json_set(kindle, '$.schedule.timezone', ' UTC') WHERE id = 1`,
	"unknown field":                 `UPDATE setting SET kindle = json_set(kindle, '$.extra', 1) WHERE id = 1`,
	"missing schedule timezone":     `UPDATE setting SET kindle = json_remove(kindle, '$.schedule.timezone') WHERE id = 1`,
	"missing language":              `UPDATE setting SET kindle = json_remove(kindle, '$.language') WHERE id = 1`,
	"invalid language":              `UPDATE setting SET kindle = json_set(kindle, '$.language', 'fr') WHERE id = 1`,
	"malformed document":            `UPDATE setting SET kindle = '{' WHERE id = 1`,
	"trailing data":                 `UPDATE setting SET kindle = kindle || ' {}' WHERE id = 1`,
}

func corruptStoredSchedule(t *testing.T, store *Store, statement string) {
	t.Helper()

	if _, err := store.WriteDB().ExecContext(context.Background(), statement); err != nil {
		t.Fatalf("corrupt stored schedule with %q: %v", statement, err)
	}
}

func configureManualKindleForTest(t *testing.T, store *Store) {
	t.Helper()

	kindle := domain.KindleSettings{Language: domain.KindleLanguageChinese, KindleEmail: "reader@kindle.com"}
	configureKindleDeliveryForTest(t, store, kindle, time.Time{})
}

var testDatabaseSequence atomic.Uint64

func testDatabaseName(t *testing.T) string {
	t.Helper()

	return fmt.Sprintf("%s-%d", t.Name(), testDatabaseSequence.Add(1))
}

func newTestStore(t *testing.T) *Store {
	t.Helper()

	store, err := OpenMemory(t.Context(), testDatabaseName(t))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}

	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})

	return store
}

func mustURL(t *testing.T, raw string) domain.NormalizedURL {
	t.Helper()

	parsed, err := domain.ParseNormalizedURL(raw, domain.ErrFeedUrlInvalid)
	if err != nil {
		t.Fatalf("parse url %q: %v", raw, err)
	}

	return parsed
}

func mustItemURL(t *testing.T, raw string) *domain.NormalizedURL {
	t.Helper()

	parsed := mustURL(t, raw)

	return &parsed
}

const maxTestBoundary = "ffffffff-ffff-7fff-8000-ffffffffffff"

func fixedTestID(seq uint64) string {
	return fmt.Sprintf("01950000-0000-7000-8000-%012x", seq)
}

func createFolder(t *testing.T, store *Store, name string) domain.Folder {
	t.Helper()

	folder, err := store.Folders().Create(context.Background(), domain.NewID(), name)
	if err != nil {
		t.Fatalf("create folder %q: %v", name, err)
	}

	return folder
}

const testRefreshInterval = 30 * time.Minute

var testFeedDueAt = time.Date(2026, 3, 15, 8, 0, 0, 0, time.UTC)

func createFeed(t *testing.T, store *Store, title string, folderID *string) domain.Feed {
	t.Helper()

	return createFeedDueAt(t, store, title, folderID, testFeedDueAt)
}

func createFeedDueAt(t *testing.T, store *Store, title string, folderID *string, dueAt time.Time) domain.Feed {
	t.Helper()

	return createFeedWithIDDueAt(t, store, domain.NewID(), title, folderID, dueAt)
}

func createFeedWithIDDueAt(t *testing.T, store *Store, id string, title string, folderID *string, dueAt time.Time) domain.Feed {
	t.Helper()

	feed, err := store.Feeds().Create(context.Background(), domain.Feed{
		ID:         id,
		URL:        mustURL(t, "https://example.com/feeds/"+domain.NewID()),
		Title:      title,
		FolderID:   folderID,
		ReaderMode: domain.ReaderModeDefault,
		Order:      domain.SortOrderNewest,
	}, dueAt)
	if err != nil {
		t.Fatalf("create feed %q: %v", title, err)
	}

	return feed
}

// startRefresh records a running attempt for the feed the way ClaimDueRefresh
// does, without choosing the feed by schedule order.
func startRefresh(t *testing.T, store *Store, feed domain.Feed, startedAt time.Time) string {
	t.Helper()

	attemptID := domain.NewID()
	_, err := store.WriteDB().ExecContext(
		context.Background(),
		`INSERT INTO feed_refresh (id, feed_id, status, started_at) VALUES (?, ?, 'running', ?)`,
		attemptID,
		feed.ID,
		startedAt.UnixMilli(),
	)
	if err != nil {
		t.Fatalf("start refresh for feed %q: %v", feed.Title, err)
	}

	return attemptID
}

// succeedRefresh runs one successful refresh attempt that finishes at finishedAt.
func succeedRefresh(t *testing.T, store *Store, feed domain.Feed, meta domain.FeedSyncMeta, entries []domain.ParsedFeedEntry, finishedAt time.Time) {
	t.Helper()

	attemptID := startRefresh(t, store, feed, finishedAt.Add(-time.Second))
	err := store.Feeds().SucceedRefresh(context.Background(), attemptID, feed.ID, meta, entries, finishedAt, finishedAt.Add(testRefreshInterval))
	if err != nil {
		t.Fatalf("succeed refresh of feed %q: %v", feed.Title, err)
	}
}

// seedFeedItems preserves explicit IDs and fields for repository fixtures.
func seedFeedItems(t *testing.T, store *Store, feed domain.Feed, items []domain.FeedItem) {
	t.Helper()

	ctx := context.Background()
	err := withTx(ctx, store.WriteDB(), func(tx *sql.Tx) error {
		for _, item := range items {
			_, err := tx.ExecContext(
				ctx,
				`INSERT INTO feed_item (id, feed_id, url, title, description, content, extracted_content, published_at, read) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				item.ID,
				feed.ID,
				optionalFeedItemURL(item.URL),
				item.Title,
				item.Description,
				item.Content,
				item.ExtractedContent,
				optionalTime(item.PublishedAt),
				item.Read,
			)
			if err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		t.Fatalf("seed feed items for %q: %v", feed.Title, err)
	}
}

func addItems(t *testing.T, store *Store, feed domain.Feed, count int) []domain.FeedItem {
	t.Helper()

	items := make([]domain.FeedItem, count)
	for i := range items {
		items[i] = domain.FeedItem{
			ID:     domain.NewID(),
			FeedID: feed.ID,
			URL:    mustItemURL(t, "https://example.com/items/"+domain.NewID()),
			Title:  fmt.Sprintf("%s item %d", feed.Title, i),
		}
	}

	seedFeedItems(t, store, feed, items)

	return items
}

func itemIDs(items []domain.FeedItem) []string {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}

	return ids
}

func savedPageIDs(pages []domain.SavedPage) []string {
	ids := make([]string, len(pages))
	for i, page := range pages {
		ids[i] = page.ID
	}

	return ids
}

func unreadCountMap(counts []domain.FeedUnreadCount) map[string]int {
	byFeed := make(map[string]int, len(counts))
	for _, count := range counts {
		byFeed[count.FeedID] = count.Count
	}

	return byFeed
}

func requireCode(t *testing.T, err error, code domain.ErrorCode) *domain.DomainError {
	t.Helper()

	var domainErr *domain.DomainError
	if !errors.As(err, &domainErr) {
		t.Fatalf("expected domain error %s, got %v", code, err)
	}

	if domainErr.Code != code {
		t.Fatalf("error code = %s, want %s", domainErr.Code, code)
	}

	return domainErr
}

func assertSMTPSettings(t *testing.T, got domain.SMTPSettings, want domain.SMTPSettings) {
	t.Helper()

	if got.SenderEmail != want.SenderEmail || got.Host != want.Host || got.Port != want.Port || got.Security != want.Security {
		t.Fatalf("smtp settings = %+v, want %+v", got, want)
	}

	if got.User == nil || *got.User != *want.User {
		t.Fatalf("smtp user = %v, want %v", got.User, want.User)
	}

	if got.Password == nil || *got.Password != *want.Password {
		t.Fatalf("smtp password was not stored")
	}
}

func assertKindleSettings(t *testing.T, got domain.KindleSettings, want domain.KindleSettings) {
	t.Helper()

	if got.KindleEmail != want.KindleEmail {
		t.Fatalf("kindle email = %q, want %q", got.KindleEmail, want.KindleEmail)
	}

	if got.Language != want.Language {
		t.Fatalf("kindle language = %q, want %q", got.Language, want.Language)
	}

	if !reflect.DeepEqual(got.Schedule, want.Schedule) {
		t.Fatalf("kindle schedule = %+v, want %+v", got.Schedule, want.Schedule)
	}
}

func countRows(t *testing.T, store *Store, query string, args ...any) int {
	t.Helper()

	var count int
	if err := store.ReadDB().QueryRowContext(context.Background(), query, args...).Scan(&count); err != nil {
		t.Fatalf("count rows %q: %v", query, err)
	}

	return count
}

func queryPlan(t *testing.T, store *Store, query string, args ...any) []string {
	t.Helper()

	rows, err := store.ReadDB().QueryContext(context.Background(), `EXPLAIN QUERY PLAN `+query, args...)
	if err != nil {
		t.Fatalf("explain query plan: %v", err)
	}

	defer rows.Close()

	details := []string{}
	for rows.Next() {
		var id int
		var parent int
		var notUsed int
		var detail string
		if err := rows.Scan(&id, &parent, &notUsed, &detail); err != nil {
			t.Fatalf("scan query plan: %v", err)
		}

		details = append(details, detail)
	}

	if err := rows.Err(); err != nil {
		t.Fatalf("read query plan: %v", err)
	}

	if len(details) == 0 {
		t.Fatalf("query plan for %q is empty", query)
	}

	return details
}

func requireIndexedPlan(t *testing.T, name string, details []string, index string, allowTempBTree bool) {
	t.Helper()

	plan := strings.Join(details, "\n")
	if !allowTempBTree && strings.Contains(plan, "USE TEMP B-TREE") {
		t.Fatalf("%s: plan uses a temporary b-tree:\n%s", name, plan)
	}

	for _, detail := range details {
		if detail == "SCAN feed_item" || detail == "SCAN saved_page" || detail == "SCAN feed_refresh" || detail == "SCAN feed_schedule" {
			t.Fatalf("%s: plan scans the table without an index:\n%s", name, plan)
		}
	}

	if index != "" && !slices.ContainsFunc(details, func(detail string) bool { return planUsesIndex(detail, index) }) {
		t.Fatalf("%s: plan does not use index %q:\n%s", name, index, plan)
	}
}

// requireRefreshLookupsIndexed checks every feed_refresh access in a plan is a
// keyed SEARCH on feed_refresh_feed_id_id, never a table or full index scan.
func requireRefreshLookupsIndexed(t *testing.T, name string, details []string) {
	t.Helper()

	for _, detail := range details {
		if !strings.Contains(detail, " feed_refresh ") {
			continue
		}

		if !strings.HasPrefix(detail, "SEARCH ") || !planUsesIndex(detail, "feed_refresh_feed_id_id") {
			t.Fatalf("%s: feed_refresh lookup is not a keyed search on feed_refresh_feed_id_id: %q", name, detail)
		}
	}
}

// requireFeedScheduleJoinedByKey checks the feed_schedule side of a feed query
// is a keyed SEARCH on feed_id, never a scan.
func requireFeedScheduleJoinedByKey(t *testing.T, name string, details []string) {
	t.Helper()

	joinedByKey := slices.ContainsFunc(details, func(detail string) bool {
		return strings.HasPrefix(detail, "SEARCH feed_schedule USING ") && strings.HasSuffix(detail, "(feed_id=?)")
	})
	if !joinedByKey {
		t.Fatalf("%s: feed_schedule is not joined by a keyed search on feed_id:\n%s", name, strings.Join(details, "\n"))
	}
}

// requireNoRefreshHistoryAccess checks a feed query reads its refresh
// aggregates from feed_schedule and never touches feed_refresh.
func requireNoRefreshHistoryAccess(t *testing.T, name string, details []string) {
	t.Helper()

	if slices.ContainsFunc(details, func(detail string) bool { return strings.Contains(detail, "feed_refresh") }) {
		t.Fatalf("%s: plan reads feed_refresh:\n%s", name, strings.Join(details, "\n"))
	}
}

func planUsesIndex(detail, index string) bool {
	tokens := strings.Fields(detail)
	position := slices.Index(tokens, "INDEX")

	return position >= 0 && position+1 < len(tokens) && tokens[position+1] == index
}
