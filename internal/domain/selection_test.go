package domain

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func selectionTestID(value int) string {
	return fmt.Sprintf("00000000-0000-7000-8000-%012d", value)
}

func selectionStoredRefs(t *testing.T, letters []string) []StoredRef {
	t.Helper()

	refs := make([]StoredRef, len(letters))
	for i, letter := range letters {
		refs[i] = StoredRef{
			ID:  selectionTestID(len(letters) - i),
			URL: new(mustURL(t, "https://example.com/"+letter)),
		}
	}

	return refs
}

func selectionEntries(t *testing.T, letters []string) []ParsedFeedEntry {
	t.Helper()

	entries := make([]ParsedFeedEntry, len(letters))
	for i, letter := range letters {
		entries[i] = ParsedFeedEntry{
			URL:   new(mustURL(t, "https://example.com/"+letter)),
			Title: letter,
		}
	}

	return entries
}

func TestPlanFeedSyncSelectionKeepsPositionsAndPrunesOldest(t *testing.T) {
	cases := []struct {
		name        string
		stored      string
		source      string
		retention   int
		wantNew     string
		wantUpdates []string
		wantDelete  []string
	}{
		{name: "empty stored", source: "d c b a", retention: 3, wantNew: "d c b"},
		{name: "newer source entry", stored: "d c b", source: "e d c b", retention: 3, wantNew: "e", wantUpdates: []string{selectionTestID(3), selectionTestID(2)}, wantDelete: []string{selectionTestID(1)}},
		{name: "single source entry", stored: "e d c", source: "f", retention: 3, wantNew: "f", wantDelete: []string{selectionTestID(1)}},
		{name: "reordered source", stored: "e d c", source: "c e d", retention: 3, wantUpdates: []string{selectionTestID(1), selectionTestID(3), selectionTestID(2)}},
		{name: "inserted source entry", stored: "e d c", source: "e x d c", retention: 3, wantNew: "x", wantUpdates: []string{selectionTestID(3), selectionTestID(2)}, wantDelete: []string{selectionTestID(1)}},
		{name: "all listed entries already stored below retention", stored: "e d", source: "e d", retention: 5, wantUpdates: []string{selectionTestID(2), selectionTestID(1)}},
		{name: "prune unlisted stored items", stored: "e d c b a", source: "e d", retention: 2, wantUpdates: []string{selectionTestID(5), selectionTestID(4)}, wantDelete: []string{selectionTestID(3), selectionTestID(2), selectionTestID(1)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			refs := selectionStoredRefs(t, strings.Fields(tc.stored))
			entries := selectionEntries(t, strings.Fields(tc.source))
			plan := PlanFeedSync(entries, refs, tc.retention)
			newItems := plan.NewItems

			wantNew := selectionEntries(t, strings.Fields(tc.wantNew))
			if !slices.EqualFunc(newItems, wantNew, func(item PlannedFeedItem, entry ParsedFeedEntry) bool {
				return item.URL.Raw() == entry.URL.Raw()
			}) {
				t.Fatalf("new items = %v, want entries %q", newItems, tc.wantNew)
			}

			if len(refs) > 0 && len(newItems) > 0 && newItems[len(newItems)-1].ID <= refs[0].ID {
				t.Fatalf("new items must sort ahead of stored items: %v", newItems)
			}

			if !slices.EqualFunc(plan.Updates, tc.wantUpdates, func(update PlannedFeedItem, id string) bool {
				return update.ID == id
			}) {
				t.Fatalf("updates = %v, want IDs %v", plan.Updates, tc.wantUpdates)
			}

			if !slices.Equal(plan.DeleteIDs, tc.wantDelete) {
				t.Fatalf("deleted IDs = %v, want %v", plan.DeleteIDs, tc.wantDelete)
			}
		})
	}
}

func TestPlanFeedSyncAssignsNewestFirstLargestIDs(t *testing.T) {
	published := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	entries := []ParsedFeedEntry{
		{URL: new(mustURL(t, "https://example.com/a")), Title: "Alpha", Description: new("keep me"), PublishedAt: &published},
		{URL: new(mustURL(t, "https://example.com/b")), Title: "Untitled"},
		{URL: new(mustURL(t, "https://example.com/c")), Title: "Gamma"},
	}

	plan := PlanFeedSync(entries, nil, 5)
	newItems := plan.NewItems
	if len(plan.DeleteIDs) != 0 {
		t.Fatalf("deleteIDs = %v, want empty", plan.DeleteIDs)
	}

	if len(newItems) != 3 {
		t.Fatalf("got %d new items, want 3", len(newItems))
	}

	for i, item := range newItems {
		if item.ParsedFeedEntry != entries[i] {
			t.Fatalf("newItems[%d] = %+v, want entry %+v", i, item, entries[i])
		}

		if i > 0 && newItems[i-1].ID <= item.ID {
			t.Fatalf("ids are not newest first: %q then %q", newItems[i-1].ID, item.ID)
		}
	}
}

func TestPlanFeedSyncKeepsFirstDuplicateSourceEntry(t *testing.T) {
	entries := []ParsedFeedEntry{
		{URL: new(mustURL(t, "https://example.com/d")), Title: "d-first"},
		{URL: new(mustURL(t, "https://example.com/d")), Title: "d-second"},
		{URL: new(mustURL(t, "https://example.com/c")), Title: "c"},
		{URL: new(mustURL(t, "https://example.com/b")), Title: "b"},
		{URL: new(mustURL(t, "https://example.com/a")), Title: "a"},
	}

	plan := PlanFeedSync(entries, nil, 3)
	newItems := plan.NewItems
	if len(plan.DeleteIDs) != 0 {
		t.Fatalf("deleteIDs = %v, want empty", plan.DeleteIDs)
	}

	wantTitles := []string{"d-first", "c", "b"}
	if len(newItems) != len(wantTitles) {
		t.Fatalf("got %d new items, want %d", len(newItems), len(wantTitles))
	}

	for i, item := range newItems {
		if item.Title != wantTitles[i] {
			t.Fatalf("newItems[%d].Title = %q, want %q", i, item.Title, wantTitles[i])
		}
	}
}

func TestPlanFeedSyncMatchesGUIDAndPreservesEntry(t *testing.T) {
	oldURL := new(mustURL(t, "https://example.com/old"))
	newURL := new(mustURL(t, "https://example.com/new"))
	published := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	stored := []StoredRef{{ID: selectionTestID(1), GUID: new("g1"), URL: oldURL}}
	entries := []ParsedFeedEntry{{
		GUID: new("g1"), URL: newURL, Title: "Untitled", Description: new("Summary"), PublishedAt: &published,
	}}

	plan := PlanFeedSync(entries, stored, 1)
	if len(plan.NewItems) != 0 || len(plan.DeleteIDs) != 0 || len(plan.Updates) != 1 {
		t.Fatalf("plan = %+v, want only one update", plan)
	}

	want := PlannedFeedItem{ID: stored[0].ID, ParsedFeedEntry: entries[0]}
	if plan.Updates[0] != want {
		t.Fatalf("update = %+v, want %+v", plan.Updates[0], want)
	}
}

func TestPlanFeedSyncDeduplicatesByIdentity(t *testing.T) {
	sharedURL := new(mustURL(t, "https://example.com/shared"))
	otherURL := new(mustURL(t, "https://example.com/other"))
	entries := []ParsedFeedEntry{
		{GUID: new("g1"), URL: sharedURL, Title: "first g1"},
		{GUID: new("g1"), URL: otherURL, Title: "duplicate g1"},
		{GUID: new(sharedURL.Raw()), URL: sharedURL, Title: "URL as GUID"},
		{URL: sharedURL, Title: "no GUID"},
	}
	want := []ParsedFeedEntry{entries[0], entries[2], entries[3]}

	plan := PlanFeedSync(entries, nil, 3)
	if !slices.EqualFunc(plan.NewItems, want, func(item PlannedFeedItem, entry ParsedFeedEntry) bool {
		return item.Title == entry.Title && item.URL.Raw() == entry.URL.Raw() && equalOptional(item.GUID, entry.GUID)
	}) {
		t.Fatalf("new items = %+v, want entries %+v", plan.NewItems, want)
	}
}

func TestPlanFeedSyncMatchesGUIDOrUnclaimedLegacyURL(t *testing.T) {
	url := new(mustURL(t, "https://example.com/shared"))
	legacy := StoredRef{ID: selectionTestID(3), URL: url}
	olderLegacy := StoredRef{ID: selectionTestID(1), URL: url}
	withGUID := StoredRef{ID: selectionTestID(2), GUID: new("g1"), URL: url}
	g1 := ParsedFeedEntry{GUID: new("g1"), URL: url, Title: "one"}
	g2 := ParsedFeedEntry{GUID: new("g2"), URL: url, Title: "two"}
	withoutGUID := ParsedFeedEntry{URL: url, Title: "no GUID"}
	cases := []struct {
		name        string
		entries     []ParsedFeedEntry
		stored      []StoredRef
		wantUpdates []PlannedFeedItem
		wantNew     []ParsedFeedEntry
		wantDelete  []string
	}{
		{
			name: "assign GUID to legacy item", entries: []ParsedFeedEntry{g1}, stored: []StoredRef{legacy},
			wantUpdates: []PlannedFeedItem{{ID: legacy.ID, ParsedFeedEntry: g1}},
		},
		{
			name: "first GUID claims sole legacy item", entries: []ParsedFeedEntry{g1, g2}, stored: []StoredRef{legacy},
			wantUpdates: []PlannedFeedItem{{ID: legacy.ID, ParsedFeedEntry: g1}}, wantNew: []ParsedFeedEntry{g2},
		},
		{
			name: "legacy items are claimed newest first", entries: []ParsedFeedEntry{g1, g2}, stored: []StoredRef{legacy, olderLegacy},
			wantUpdates: []PlannedFeedItem{{ID: legacy.ID, ParsedFeedEntry: g1}, {ID: olderLegacy.ID, ParsedFeedEntry: g2}},
		},
		{
			name: "URL-only entry skips stored GUID", entries: []ParsedFeedEntry{withoutGUID}, stored: []StoredRef{withGUID},
			wantNew: []ParsedFeedEntry{withoutGUID}, wantDelete: []string{withGUID.ID},
		},
		{
			name: "GUID entry skips a different GUID", entries: []ParsedFeedEntry{g2}, stored: []StoredRef{withGUID},
			wantNew: []ParsedFeedEntry{g2}, wantDelete: []string{withGUID.ID},
		},
		{
			name: "exact GUID takes precedence over legacy URL", entries: []ParsedFeedEntry{g1}, stored: []StoredRef{legacy, withGUID},
			wantUpdates: []PlannedFeedItem{{ID: withGUID.ID, ParsedFeedEntry: g1}}, wantDelete: []string{legacy.ID},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := PlanFeedSync(tc.entries, tc.stored, len(tc.entries))
			if !slices.Equal(plan.Updates, tc.wantUpdates) {
				t.Fatalf("updates = %+v, want %+v", plan.Updates, tc.wantUpdates)
			}

			if !slices.EqualFunc(plan.NewItems, tc.wantNew, func(item PlannedFeedItem, entry ParsedFeedEntry) bool {
				return item.Title == entry.Title && equalOptional(item.GUID, entry.GUID)
			}) {
				t.Fatalf("new items = %+v, want entries %+v", plan.NewItems, tc.wantNew)
			}

			if !slices.Equal(plan.DeleteIDs, tc.wantDelete) {
				t.Fatalf("deleteIDs = %v, want %v", plan.DeleteIDs, tc.wantDelete)
			}
		})
	}
}

func TestPlanFeedSyncMatchesURLLessEntryByGUID(t *testing.T) {
	entry := ParsedFeedEntry{GUID: new("g1"), Title: "one"}
	for _, tc := range []struct {
		name string
		url  *NormalizedURL
	}{
		{name: "stored URL present", url: new(mustURL(t, "https://example.com/old"))},
		{name: "stored URL absent"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stored := []StoredRef{{ID: selectionTestID(1), GUID: new("g1"), URL: tc.url}}
			plan := PlanFeedSync([]ParsedFeedEntry{entry}, stored, 1)
			if len(plan.NewItems) != 0 || len(plan.DeleteIDs) != 0 || len(plan.Updates) != 1 {
				t.Fatalf("plan = %+v, want only one update", plan)
			}

			update := plan.Updates[0]
			if update.ID != stored[0].ID || !equalOptional(update.GUID, entry.GUID) || update.URL != nil {
				t.Fatalf("update = %+v, want stored ID %q, GUID g1 and nil URL", update, stored[0].ID)
			}
		})
	}
}

func TestPlanFeedSyncDoesNotMatchURLLessEntryToLegacyItem(t *testing.T) {
	entry := ParsedFeedEntry{GUID: new("g1"), Title: "one"}
	stored := []StoredRef{{ID: selectionTestID(1), URL: new(mustURL(t, "https://example.com/old"))}}
	plan := PlanFeedSync([]ParsedFeedEntry{entry}, stored, 2)
	if len(plan.Updates) != 0 || len(plan.DeleteIDs) != 0 || len(plan.NewItems) != 1 {
		t.Fatalf("plan = %+v, want only one insertion", plan)
	}

	item := plan.NewItems[0]
	if !equalOptional(item.GUID, entry.GUID) || item.URL != nil {
		t.Fatalf("new item = %+v, want GUID g1 and nil URL", item)
	}
}
