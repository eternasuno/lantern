package domain

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func selectionTestID(value int) string {
	return fmt.Sprintf("id-%03d", value)
}

func mustSelectionURL(t *testing.T, raw string) *NormalizedURL {
	t.Helper()

	parsed := mustURL(t, raw)

	return &parsed
}

func selectionStoredRefs(t *testing.T, letters []string) []StoredRef {
	t.Helper()

	refs := make([]StoredRef, len(letters))
	for i, letter := range letters {
		refs[i] = StoredRef{
			ID:  selectionTestID(len(letters) - i),
			URL: mustSelectionURL(t, "https://example.com/"+letter),
		}
	}

	return refs
}

func selectionEntries(t *testing.T, letters []string) []ParsedFeedEntry {
	t.Helper()

	entries := make([]ParsedFeedEntry, len(letters))
	for i, letter := range letters {
		entries[i] = ParsedFeedEntry{
			URL:   mustSelectionURL(t, "https://example.com/"+letter),
			Title: letter,
		}
	}

	return entries
}

func selectionCounter(start int) func() string {
	value := start

	return func() string {
		value++

		return selectionTestID(value)
	}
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
		{name: "newer source entry", stored: "d c b", source: "e d c b", retention: 3, wantNew: "e", wantUpdates: []string{"id-003", "id-002"}, wantDelete: []string{"id-001"}},
		{name: "single source entry", stored: "e d c", source: "f", retention: 3, wantNew: "f", wantDelete: []string{"id-001"}},
		{name: "reordered source", stored: "e d c", source: "c e d", retention: 3, wantUpdates: []string{"id-001", "id-003", "id-002"}},
		{name: "inserted source entry", stored: "e d c", source: "e x d c", retention: 3, wantNew: "x", wantUpdates: []string{"id-003", "id-002"}, wantDelete: []string{"id-001"}},
		{name: "all listed entries already stored below retention", stored: "e d", source: "e d", retention: 5, wantUpdates: []string{"id-002", "id-001"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			refs := selectionStoredRefs(t, strings.Fields(tc.stored))
			entries := selectionEntries(t, strings.Fields(tc.source))
			plan := PlanFeedSync("feed-1", entries, refs, tc.retention, selectionCounter(100))
			newItems := plan.NewItems

			wantNew := selectionEntries(t, strings.Fields(tc.wantNew))
			if !slices.EqualFunc(newItems, wantNew, func(item NewFeedItem, entry ParsedFeedEntry) bool {
				return item.URL.Raw() == entry.URL.Raw()
			}) {
				t.Fatalf("new items = %v, want entries %q", newItems, tc.wantNew)
			}

			if len(refs) > 0 && len(newItems) > 0 && newItems[len(newItems)-1].ID <= refs[0].ID {
				t.Fatalf("new items must sort ahead of stored items: %v", newItems)
			}

			if !slices.EqualFunc(plan.Updates, tc.wantUpdates, func(update FeedItemSourceUpdate, id string) bool {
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
	description := "  keep me  "
	blank := "   "
	entries := []ParsedFeedEntry{
		{URL: mustSelectionURL(t, "https://example.com/a"), Title: "  Alpha  ", Description: &description, Content: &blank, PublishedAt: &published},
		{URL: mustSelectionURL(t, "https://example.com/b"), Title: "   ", Description: &blank},
		{URL: mustSelectionURL(t, "https://example.com/c"), Title: "Gamma"},
	}

	plan := PlanFeedSync("feed-7", entries, nil, 5, selectionCounter(500))
	newItems := plan.NewItems
	if len(plan.DeleteIDs) != 0 {
		t.Fatalf("deleteIDs = %v, want empty", plan.DeleteIDs)
	}

	if len(newItems) != 3 {
		t.Fatalf("got %d new items, want 3", len(newItems))
	}

	wantTitles := []string{"Alpha", "Untitled", "Gamma"}
	for i, item := range newItems {
		if item.Title != wantTitles[i] {
			t.Fatalf("newItems[%d].Title = %q, want %q", i, item.Title, wantTitles[i])
		}

		if item.FeedID != "feed-7" {
			t.Fatalf("newItems[%d].FeedID = %q, want %q", i, item.FeedID, "feed-7")
		}
	}

	for i := 1; i < len(newItems); i++ {
		if newItems[i-1].ID <= newItems[i].ID {
			t.Fatalf("ids are not newest first: %q then %q", newItems[i-1].ID, newItems[i].ID)
		}
	}

	if newItems[0].Description == nil || *newItems[0].Description != "keep me" {
		t.Fatalf("description = %v, want %q", newItems[0].Description, "keep me")
	}

	if newItems[0].Content != nil {
		t.Fatalf("content = %v, want nil", newItems[0].Content)
	}

	if newItems[0].PublishedAt == nil || !newItems[0].PublishedAt.Equal(published) {
		t.Fatalf("publishedAt = %v, want %v", newItems[0].PublishedAt, published)
	}

	if newItems[1].Description != nil {
		t.Fatalf("blank description = %v, want nil", newItems[1].Description)
	}

	if newItems[2].Content != nil || newItems[2].PublishedAt != nil {
		t.Fatalf("unexpected content/publishedAt on the last new item")
	}
}

func TestPlanFeedSyncKeepsFirstDuplicateSourceEntry(t *testing.T) {
	entries := []ParsedFeedEntry{
		{URL: mustSelectionURL(t, "https://example.com/d"), Title: "d-first"},
		{URL: mustSelectionURL(t, "https://example.com/d"), Title: "d-second"},
		{URL: mustSelectionURL(t, "https://example.com/c"), Title: "c"},
		{URL: mustSelectionURL(t, "https://example.com/b"), Title: "b"},
		{URL: mustSelectionURL(t, "https://example.com/a"), Title: "a"},
	}

	plan := PlanFeedSync("feed-1", entries, nil, 3, selectionCounter(100))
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

func TestPlanFeedSyncPrunesUnlistedStoredItems(t *testing.T) {
	stored := selectionStoredRefs(t, []string{"e", "d", "c", "b", "a"})
	entries := selectionEntries(t, []string{"e", "d"})

	plan := PlanFeedSync("feed-1", entries, stored, 2, selectionCounter(100))
	if len(plan.NewItems) != 0 {
		t.Fatalf("got %d new items, want none", len(plan.NewItems))
	}

	wantDeleted := []string{selectionTestID(3), selectionTestID(2), selectionTestID(1)}
	if !slices.Equal(plan.DeleteIDs, wantDeleted) {
		t.Fatalf("deleteIDs = %v, want %v", plan.DeleteIDs, wantDeleted)
	}
}

func TestPlanFeedSyncMatchesGUIDAndNormalizesUpdates(t *testing.T) {
	oldURL := mustSelectionURL(t, "https://example.com/old")
	newURL := mustSelectionURL(t, "https://example.com/new")
	published := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	stored := []StoredRef{{ID: "id-001", GUID: strPtr("g1"), URL: oldURL}}
	entries := []ParsedFeedEntry{{
		GUID: strPtr("g1"), URL: newURL, Title: "  ", Description: strPtr("  Summary  "),
		Content: strPtr("  "), PublishedAt: &published,
	}}

	plan := PlanFeedSync("feed-1", entries, stored, 1, selectionCounter(100))
	if len(plan.NewItems) != 0 || len(plan.DeleteIDs) != 0 || len(plan.Updates) != 1 {
		t.Fatalf("plan = %+v, want only one update", plan)
	}

	update := plan.Updates[0]
	if update.ID != stored[0].ID || update.GUID == nil || *update.GUID != "g1" || update.URL.Raw() != newURL.Raw() {
		t.Fatalf("update = %+v, want stored ID %q, GUID g1 and new URL", update, stored[0].ID)
	}

	if update.Title != "Untitled" || update.Description == nil || *update.Description != "Summary" || update.Content != nil {
		t.Fatalf("update = %+v, want normalized title, description and content", update)
	}

	if update.PublishedAt == nil || !update.PublishedAt.Equal(published) {
		t.Fatalf("publishedAt = %v, want %v", update.PublishedAt, published)
	}
}

func TestPlanFeedSyncDeduplicatesByIdentity(t *testing.T) {
	sharedURL := mustSelectionURL(t, "https://example.com/shared")
	otherURL := mustSelectionURL(t, "https://example.com/other")
	entries := []ParsedFeedEntry{
		{GUID: strPtr("g1"), URL: sharedURL, Title: "first g1"},
		{GUID: strPtr("g1"), URL: otherURL, Title: "duplicate g1"},
		{GUID: strPtr(sharedURL.Raw()), URL: sharedURL, Title: "URL as GUID"},
		{URL: sharedURL, Title: "no GUID"},
	}
	want := []ParsedFeedEntry{entries[0], entries[2], entries[3]}

	plan := PlanFeedSync("feed-1", entries, nil, 3, selectionCounter(100))
	if !slices.EqualFunc(plan.NewItems, want, func(item NewFeedItem, entry ParsedFeedEntry) bool {
		return item.Title == entry.Title && item.URL.Raw() == entry.URL.Raw() && equalSelectionGUID(item.GUID, entry.GUID)
	}) {
		t.Fatalf("new items = %+v, want entries %+v", plan.NewItems, want)
	}
}

func TestPlanFeedSyncMatchesGUIDOrUnclaimedLegacyURL(t *testing.T) {
	url := mustSelectionURL(t, "https://example.com/shared")
	legacy := StoredRef{ID: "id-003", URL: url}
	olderLegacy := StoredRef{ID: "id-001", URL: url}
	withGUID := StoredRef{ID: "id-002", GUID: strPtr("g1"), URL: url}
	g1 := ParsedFeedEntry{GUID: strPtr("g1"), URL: url, Title: "one"}
	g2 := ParsedFeedEntry{GUID: strPtr("g2"), URL: url, Title: "two"}
	withoutGUID := ParsedFeedEntry{URL: url, Title: "no GUID"}
	cases := []struct {
		name        string
		entries     []ParsedFeedEntry
		stored      []StoredRef
		wantUpdates []FeedItemSourceUpdate
		wantNew     []ParsedFeedEntry
		wantDelete  []string
	}{
		{
			name: "assign GUID to legacy item", entries: []ParsedFeedEntry{g1}, stored: []StoredRef{legacy},
			wantUpdates: []FeedItemSourceUpdate{{ID: legacy.ID, GUID: g1.GUID}},
		},
		{
			name: "first GUID claims sole legacy item", entries: []ParsedFeedEntry{g1, g2}, stored: []StoredRef{legacy},
			wantUpdates: []FeedItemSourceUpdate{{ID: legacy.ID, GUID: g1.GUID}}, wantNew: []ParsedFeedEntry{g2},
		},
		{
			name: "legacy items are claimed newest first", entries: []ParsedFeedEntry{g1, g2}, stored: []StoredRef{legacy, olderLegacy},
			wantUpdates: []FeedItemSourceUpdate{{ID: legacy.ID, GUID: g1.GUID}, {ID: olderLegacy.ID, GUID: g2.GUID}},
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
			wantUpdates: []FeedItemSourceUpdate{{ID: withGUID.ID, GUID: g1.GUID}}, wantDelete: []string{legacy.ID},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := PlanFeedSync("feed-1", tc.entries, tc.stored, len(tc.entries), selectionCounter(100))
			if !slices.EqualFunc(plan.Updates, tc.wantUpdates, func(update, want FeedItemSourceUpdate) bool {
				return update.ID == want.ID && equalSelectionGUID(update.GUID, want.GUID)
			}) {
				t.Fatalf("updates = %+v, want %+v", plan.Updates, tc.wantUpdates)
			}

			if !slices.EqualFunc(plan.NewItems, tc.wantNew, func(item NewFeedItem, entry ParsedFeedEntry) bool {
				return item.Title == entry.Title && equalSelectionGUID(item.GUID, entry.GUID)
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
	entry := ParsedFeedEntry{GUID: strPtr("g1"), Title: "one"}
	for _, tc := range []struct {
		name string
		url  *NormalizedURL
	}{
		{name: "stored URL present", url: mustSelectionURL(t, "https://example.com/old")},
		{name: "stored URL absent"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stored := []StoredRef{{ID: "id-001", GUID: strPtr("g1"), URL: tc.url}}
			plan := PlanFeedSync("feed-1", []ParsedFeedEntry{entry}, stored, 1, selectionCounter(100))
			if len(plan.NewItems) != 0 || len(plan.DeleteIDs) != 0 || len(plan.Updates) != 1 {
				t.Fatalf("plan = %+v, want only one update", plan)
			}

			update := plan.Updates[0]
			if update.ID != stored[0].ID || !equalSelectionGUID(update.GUID, entry.GUID) || update.URL != nil {
				t.Fatalf("update = %+v, want stored ID %q, GUID g1 and nil URL", update, stored[0].ID)
			}
		})
	}
}

func TestPlanFeedSyncDoesNotMatchURLLessEntryToLegacyItem(t *testing.T) {
	entry := ParsedFeedEntry{GUID: strPtr("g1"), Title: "one"}
	stored := []StoredRef{{ID: "id-001", URL: mustSelectionURL(t, "https://example.com/old")}}
	plan := PlanFeedSync("feed-1", []ParsedFeedEntry{entry}, stored, 2, selectionCounter(100))
	if len(plan.Updates) != 0 || len(plan.DeleteIDs) != 0 || len(plan.NewItems) != 1 {
		t.Fatalf("plan = %+v, want only one insertion", plan)
	}

	item := plan.NewItems[0]
	if !equalSelectionGUID(item.GUID, entry.GUID) || item.URL != nil {
		t.Fatalf("new item = %+v, want GUID g1 and nil URL", item)
	}
}

func equalSelectionGUID(got, want *string) bool {
	if got == nil || want == nil {
		return got == want
	}

	return *got == *want
}
