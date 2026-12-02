package domain

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func selectionTestURL(raw string) NormalizedURL {
	feedURL, err := ParseNormalizedURL(raw, ErrFeedUrlInvalid)
	if err != nil {
		panic(err)
	}

	return feedURL
}

func selectionTestID(value int) string {
	return fmt.Sprintf("id-%03d", value)
}

func selectionStoredRefs(letters []string) []StoredRef {
	refs := make([]StoredRef, len(letters))
	for i, letter := range letters {
		refs[i] = StoredRef{
			ID:  selectionTestID(len(letters) - i),
			URL: selectionTestURL("https://example.com/" + letter),
		}
	}

	return refs
}

func selectionEntries(letters []string) []ParsedFeedEntry {
	entries := make([]ParsedFeedEntry, len(letters))
	for i, letter := range letters {
		entries[i] = ParsedFeedEntry{
			URL:   selectionTestURL("https://example.com/" + letter),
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
		name       string
		stored     string
		source     string
		wantNew    string
		wantDelete []string
	}{
		{name: "empty stored", source: "d c b a", wantNew: "d c b"},
		{name: "newer source entry", stored: "d c b", source: "e d c b", wantNew: "e", wantDelete: []string{"id-001"}},
		{name: "single source entry", stored: "e d c", source: "f", wantNew: "f", wantDelete: []string{"id-001"}},
		{name: "reordered source", stored: "e d c", source: "c e d"},
		{name: "inserted source entry", stored: "e d c", source: "e x d c", wantNew: "x", wantDelete: []string{"id-001"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			refs := selectionStoredRefs(strings.Fields(tc.stored))
			entries := selectionEntries(strings.Fields(tc.source))
			newItems, deleteIDs := PlanFeedSync("feed-1", entries, refs, 3, selectionCounter(100))

			wantNew := selectionEntries(strings.Fields(tc.wantNew))
			if !slices.EqualFunc(newItems, wantNew, func(item FeedItem, entry ParsedFeedEntry) bool {
				return item.URL.Raw() == entry.URL.Raw()
			}) {
				t.Fatalf("new items = %v, want entries %q", newItems, tc.wantNew)
			}

			if len(refs) > 0 && len(newItems) > 0 && newItems[len(newItems)-1].ID <= refs[0].ID {
				t.Fatalf("new items must sort ahead of stored items: %v", newItems)
			}

			if !slices.Equal(deleteIDs, tc.wantDelete) {
				t.Fatalf("deleted IDs = %v, want %v", deleteIDs, tc.wantDelete)
			}
		})
	}
}

func TestPlanFeedSyncAssignsNewestFirstLargestIDs(t *testing.T) {
	published := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	description := "  keep me  "
	blank := "   "
	entries := []ParsedFeedEntry{
		{URL: selectionTestURL("https://example.com/a"), Title: "  Alpha  ", Description: &description, Content: &blank, PublishedAt: &published},
		{URL: selectionTestURL("https://example.com/b"), Title: "   ", Description: &blank},
		{URL: selectionTestURL("https://example.com/c"), Title: "Gamma"},
	}

	newItems, deleteIDs := PlanFeedSync("feed-7", entries, nil, 5, selectionCounter(500))
	if len(deleteIDs) != 0 {
		t.Fatalf("deleteIDs = %v, want empty", deleteIDs)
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

		if item.Read {
			t.Fatalf("newItems[%d].Read = true, want false", i)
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
		t.Fatalf("content = %v, want nil", *newItems[0].Content)
	}

	if newItems[0].PublishedAt == nil || !newItems[0].PublishedAt.Equal(published) {
		t.Fatalf("publishedAt = %v, want %v", newItems[0].PublishedAt, published)
	}

	if newItems[1].Description != nil {
		t.Fatalf("blank description = %v, want nil", *newItems[1].Description)
	}

	if newItems[2].Content != nil || newItems[2].PublishedAt != nil {
		t.Fatalf("unexpected content/publishedAt on the last new item")
	}
}

func TestPlanFeedSyncKeepsFirstDuplicateSourceEntry(t *testing.T) {
	entries := []ParsedFeedEntry{
		{URL: selectionTestURL("https://example.com/d"), Title: "d-first"},
		{URL: selectionTestURL("https://example.com/d"), Title: "d-second"},
		{URL: selectionTestURL("https://example.com/c"), Title: "c"},
		{URL: selectionTestURL("https://example.com/b"), Title: "b"},
		{URL: selectionTestURL("https://example.com/a"), Title: "a"},
	}

	newItems, deleteIDs := PlanFeedSync("feed-1", entries, nil, 3, selectionCounter(100))
	if len(deleteIDs) != 0 {
		t.Fatalf("deleteIDs = %v, want empty", deleteIDs)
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

func TestPlanFeedSyncIgnoresStoredItemsWhenListed(t *testing.T) {
	stored := []StoredRef{
		{ID: selectionTestID(3), URL: selectionTestURL("https://example.com/e")},
		{ID: selectionTestID(2), URL: selectionTestURL("https://example.com/d")},
	}
	entries := []ParsedFeedEntry{
		{URL: selectionTestURL("https://example.com/e"), Title: "source e"},
		{URL: selectionTestURL("https://example.com/d"), Title: "source d"},
	}

	newItems, deleteIDs := PlanFeedSync("feed-1", entries, stored, 5, selectionCounter(100))
	if len(newItems) != 0 {
		t.Fatalf("got %d new items, want none", len(newItems))
	}

	if len(deleteIDs) != 0 {
		t.Fatalf("deleteIDs = %v, want empty", deleteIDs)
	}
}

func TestPlanFeedSyncPrunesUnlistedStoredItems(t *testing.T) {
	stored := selectionStoredRefs([]string{"e", "d", "c", "b", "a"})
	entries := selectionEntries([]string{"e", "d"})

	newItems, deleteIDs := PlanFeedSync("feed-1", entries, stored, 2, selectionCounter(100))
	if len(newItems) != 0 {
		t.Fatalf("got %d new items, want none", len(newItems))
	}

	wantDeleted := []string{selectionTestID(3), selectionTestID(2), selectionTestID(1)}
	if !slices.Equal(deleteIDs, wantDeleted) {
		t.Fatalf("deleteIDs = %v, want %v", deleteIDs, wantDeleted)
	}
}
