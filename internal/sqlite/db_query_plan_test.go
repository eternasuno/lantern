package sqlite

import (
	"slices"
	"strings"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestQueryPlansUseIndexes(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	boundary := fixedTestID(20)
	checkSnapshotQueryPlans(t, store, boundary)

	statementPlans := []struct {
		name                string
		query               string
		args                []any
		index               string
		allowTempBTree      bool
		keyedRefreshLookups bool
	}{
		{name: "unread counts", query: unreadCountsQuery, args: []any{boundary}, index: "feed_item_read_id", allowTempBTree: true},
		{name: "saved page unread count", query: savedPageUnreadCountQuery, args: []any{boundary}, index: "saved_page_read_id"},
		{name: "mark all feed items read", query: markAllItemsReadQuery, args: []any{boundary}, index: "feed_item_read_id"},
		{name: "mark feed read", query: markFeedReadQuery, args: []any{"feed", boundary}, index: "feed_item_feed_read_id"},
		{name: "mark folder read", query: markFolderReadQuery, args: []any{boundary, "folder"}, index: "feed_item_feed_read_id"},
		{name: "mark all saved pages read", query: markAllSavedPagesReadQuery, args: []any{boundary}, index: "saved_page_read_id"},
		{name: "prune feed refresh history", query: pruneFeedRefreshQuery, args: []any{"feed", string(domain.FeedRefreshRunning), "feed", string(domain.FeedRefreshRunning), feedRefreshLimit}, index: "feed_refresh_feed_id_id", keyedRefreshLookups: true},
		{name: "claim due feed refresh", query: claimDueRefreshQuery, args: []any{"attempt", string(domain.FeedRefreshRunning), 1, 1, string(domain.FeedRefreshRunning)}, index: "feed_schedule_next", keyedRefreshLookups: true},
	}
	for _, test := range statementPlans {
		plan := queryPlan(t, store, test.query, test.args...)
		requireIndexedPlan(t, test.name, plan, test.index, test.allowTempBTree)

		if test.keyedRefreshLookups {
			requireRefreshLookupsIndexed(t, test.name, plan)
		}
	}

	for _, test := range []struct {
		name  string
		query string
		args  []any
	}{
		{name: "list feeds with refresh state", query: listFeedsQuery},
		{name: "get feed with refresh state", query: getFeedQuery, args: []any{"feed"}},
	} {
		plan := queryPlan(t, store, test.query, test.args...)
		requireIndexedPlan(t, test.name, plan, "", false)
		requireFeedScheduleJoinedByKey(t, test.name, plan)
		requireNoRefreshHistoryAccess(t, test.name, plan)
	}

	storedRefsPlan := queryPlan(t, store, listStoredRefsByFeedQuery, "feed")
	requireIndexedPlan(t, "list stored refs by feed", storedRefsPlan, "feed_item_feed_id_url", false)
	if !slices.ContainsFunc(storedRefsPlan, func(detail string) bool {
		return strings.Contains(detail, "USING COVERING INDEX feed_item_feed_id_url")
	}) {
		t.Fatalf("stored refs plan is not a covering index:\n%s", strings.Join(storedRefsPlan, "\n"))
	}

	opmlFolderPlan := queryPlan(t, store, loadFolderIDsByNameQuery, encodeIDs([]string{"Tech"}))
	requireIndexedPlan(t, "opml folder lookup", opmlFolderPlan, "", false)
	if slices.ContainsFunc(opmlFolderPlan, func(detail string) bool {
		return strings.Contains(detail, "SCAN folder")
	}) {
		t.Fatalf("opml folder lookup scans folder table:\n%s", strings.Join(opmlFolderPlan, "\n"))
	}
}

func checkSnapshotQueryPlans(t *testing.T, store *Store, boundary string) {
	t.Helper()

	folder := "folder"
	for _, unread := range []bool{false, true} {
		allItemIndex := "sqlite_autoindex_feed_item_1"
		folderFeedIndex, folderItemIndex := "feed_folder", "feed_item_feed_id_url"
		if unread {
			allItemIndex = "feed_item_read_id"
			folderFeedIndex, folderItemIndex = "sqlite_autoindex_feed_1", "feed_item_read_id"
		}

		params := domain.SnapshotParams{Boundary: boundary, Unread: unread}
		query, args := groupedFeedItemSnapshotQuery(nil, params)
		allPlan := queryPlan(t, store, query, args...)
		requireIndexedPlan(t, "snapshot all", allPlan, allItemIndex, true)
		requireIndexedPlan(t, "snapshot all", allPlan, "sqlite_autoindex_feed_1", true)
		query, args = groupedFeedItemSnapshotQuery(&folder, params)
		folderPlan := queryPlan(t, store, query, args...)
		requireIndexedPlan(t, "snapshot folder", folderPlan, folderItemIndex, true)
		requireIndexedPlan(t, "snapshot folder", folderPlan, folderFeedIndex, true)

		feedIndex, savedIndex := "feed_item_feed_id_url", "sqlite_autoindex_saved_page_1"
		if unread {
			feedIndex, savedIndex = "feed_item_feed_read_id", "saved_page_read_id"
		}

		for _, order := range []domain.SortOrder{domain.SortOrderNewest, domain.SortOrderOldest} {
			query, args := singleFeedItemSnapshotQuery("feed", order, params)
			plan := queryPlan(t, store, query, args...)
			requireIndexedPlan(t, "snapshot feed", plan, feedIndex, false)
		}

		query, args = savedPageSnapshotQuery(params)
		savedPlan := queryPlan(t, store, query, args...)
		requireIndexedPlan(t, "snapshot saved pages", savedPlan, savedIndex, false)
	}

	checkKeepSnapshotQueryPlans(t, store, boundary)

	for _, test := range []struct{ table, query string }{
		{table: "feed_item", query: feedItemsByIDsQuery},
		{table: "saved_page", query: savedPagesByIDsQuery},
	} {
		plan := queryPlan(t, store, test.query, `["one","two"]`)
		index := "sqlite_autoindex_" + test.table + "_1"
		requireIndexedPlan(t, test.table+" by ids", plan, index, true)
		if !slices.ContainsFunc(plan, func(detail string) bool {
			return strings.HasPrefix(detail, "SEARCH "+test.table+" ") && planUsesIndex([]string{detail}, index)
		}) {
			t.Fatalf("%s batch plan does not look up rows by primary key: %v", test.table, plan)
		}
	}
}

// checkKeepSnapshotQueryPlans: `(read = 0 OR id = ?)` unions the unread index with a primary-key
// lookup; a single feed stays on its per-feed index.
func checkKeepSnapshotQueryPlans(t *testing.T, store *Store, boundary string) {
	t.Helper()

	folder := "folder"
	params := domain.SnapshotParams{Boundary: boundary, Unread: true, Keep: domain.NewID()}
	for name, query := range map[string]func() (string, []any){
		"keep snapshot all":    func() (string, []any) { return groupedFeedItemSnapshotQuery(nil, params) },
		"keep snapshot folder": func() (string, []any) { return groupedFeedItemSnapshotQuery(&folder, params) },
	} {
		sql, args := query()
		plan := queryPlan(t, store, sql, args...)
		requireIndexedPlan(t, name, plan, "feed_item_read_id", true)
		requireIndexedPlan(t, name, plan, "sqlite_autoindex_feed_item_1", true)
	}

	sql, args := singleFeedItemSnapshotQuery("feed", domain.SortOrderNewest, params)
	requireIndexedPlan(t, "keep snapshot feed", queryPlan(t, store, sql, args...), "feed_item_feed_id_url", false)

	sql, args = savedPageSnapshotQuery(params)
	savedPlan := queryPlan(t, store, sql, args...)
	requireIndexedPlan(t, "keep snapshot saved pages", savedPlan, "saved_page_read_id", true)
	requireIndexedPlan(t, "keep snapshot saved pages", savedPlan, "sqlite_autoindex_saved_page_1", true)
}

func TestRetentionPruneUsesIndexes(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	plan := queryPlan(t, store, pruneFeedItemsQuery, 2)
	if !slices.ContainsFunc(plan, func(detail string) bool {
		return strings.HasPrefix(detail, "SCAN feed_item USING COVERING INDEX feed_item_feed_")
	}) {
		t.Fatalf("ranking does not scan a covering per-feed index:\n%s", strings.Join(plan, "\n"))
	}

	if !slices.ContainsFunc(plan, func(detail string) bool {
		return strings.HasPrefix(detail, "SEARCH feed_item USING ") && strings.HasSuffix(detail, "(id=?)")
	}) {
		t.Fatalf("deletion does not use keyed item lookups:\n%s", strings.Join(plan, "\n"))
	}
}

func TestPlanUsesIndexMatchesWholeIndexName(t *testing.T) {
	t.Parallel()

	longer := []string{"SEARCH feed_item USING INDEX feed_item_feed_id_url (feed_id=? AND id<?)"}
	covering := []string{"SEARCH feed_item USING COVERING INDEX feed_item_feed_id (feed_id=?)"}

	if planUsesIndex(longer, "feed_item_feed_id") {
		t.Fatal("feed_item_feed_id matched feed_item_feed_id_url")
	}

	if !planUsesIndex(longer, "feed_item_feed_id_url") {
		t.Fatal("feed_item_feed_id_url did not match itself")
	}

	if !planUsesIndex(covering, "feed_item_feed_id") {
		t.Fatal("covering index line did not match its own name")
	}
}
