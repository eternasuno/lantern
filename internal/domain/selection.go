package domain

type entryIdentity struct {
	guid    string
	hasGUID bool
	url     string
}

// PlanFeedSync plans inserts, source updates, and pruning from refs ordered newest first.
func PlanFeedSync(feedID string, sourceEntries []ParsedFeedEntry, storedRefs []StoredRef, retention int, newID func() string) FeedSyncPlan {
	topEntries := dedupeTopEntries(sourceEntries, retention)
	retained, pending, updates := planRetainedItems(topEntries, storedRefs)
	newItems := buildNewFeedItems(feedID, pending, newID)
	deleteIDs := planPrunedIDs(storedRefs, retained, retention, len(newItems)+len(retained))

	return FeedSyncPlan{NewItems: newItems, Updates: updates, DeleteIDs: deleteIDs}
}

// feedEntryIdentity requires a GUID or a URL; the parser never yields an entry with neither.
func feedEntryIdentity(guid *string, url *NormalizedURL) entryIdentity {
	if guid != nil {
		return entryIdentity{guid: *guid, hasGUID: true}
	}

	return entryIdentity{url: url.Raw()}
}

func dedupeTopEntries(entries []ParsedFeedEntry, limit int) []ParsedFeedEntry {
	top := make([]ParsedFeedEntry, 0, min(limit, len(entries)))
	seen := make(map[entryIdentity]struct{}, min(limit, len(entries)))
	for _, entry := range entries {
		if len(top) >= limit {
			break
		}

		key := feedEntryIdentity(entry.GUID, entry.URL)
		if _, ok := seen[key]; ok {
			continue
		}

		seen[key] = struct{}{}
		top = append(top, entry)
	}

	return top
}

func planRetainedItems(topEntries []ParsedFeedEntry, storedRefs []StoredRef) (map[string]struct{}, []ParsedFeedEntry, []FeedItemSourceUpdate) {
	storedIDs := make(map[entryIdentity][]string, len(storedRefs))
	for _, ref := range storedRefs {
		key := feedEntryIdentity(ref.GUID, ref.URL)
		storedIDs[key] = append(storedIDs[key], ref.ID)
	}

	retained := make(map[string]struct{}, min(len(topEntries), len(storedRefs)))
	pending := make([]ParsedFeedEntry, 0, len(topEntries))
	updates := make([]FeedItemSourceUpdate, 0, min(len(topEntries), len(storedRefs)))
	for _, entry := range topEntries {
		storedID, ok := claimStoredItem(entry, storedIDs, retained)
		if !ok {
			pending = append(pending, entry)

			continue
		}

		retained[storedID] = struct{}{}
		title, description, content := NormalizeArticleValues(entry.Title, entry.Description, entry.Content)
		updates = append(updates, FeedItemSourceUpdate{
			ID:          storedID,
			GUID:        entry.GUID,
			URL:         entry.URL,
			Title:       title,
			Description: description,
			Content:     content,
			PublishedAt: entry.PublishedAt,
		})
	}

	return retained, pending, updates
}

func claimStoredItem(entry ParsedFeedEntry, storedIDs map[entryIdentity][]string, retained map[string]struct{}) (string, bool) {
	key := feedEntryIdentity(entry.GUID, entry.URL)
	if len(storedIDs[key]) == 0 {
		if entry.URL == nil {
			return "", false
		}

		key = feedEntryIdentity(nil, entry.URL)
	}

	for i, id := range storedIDs[key] {
		if _, claimed := retained[id]; claimed {
			continue
		}

		storedIDs[key] = storedIDs[key][i+1:]

		return id, true
	}

	return "", false
}

func buildNewFeedItems(feedID string, pending []ParsedFeedEntry, newID func() string) []NewFeedItem {
	newItems := make([]NewFeedItem, len(pending))
	for i := len(pending) - 1; i >= 0; i-- {
		entry := pending[i]
		title, description, content := NormalizeArticleValues(entry.Title, entry.Description, entry.Content)
		newItems[i] = NewFeedItem{
			ID:          newID(),
			FeedID:      feedID,
			GUID:        entry.GUID,
			URL:         entry.URL,
			Title:       title,
			Description: description,
			Content:     content,
			PublishedAt: entry.PublishedAt,
		}
	}

	return newItems
}

func planPrunedIDs(storedRefs []StoredRef, retained map[string]struct{}, limit int, total int) []string {
	deleteIDs := make([]string, 0)
	for _, ref := range storedRefs {
		if _, ok := retained[ref.ID]; ok {
			continue
		}

		if total < limit {
			total++

			continue
		}

		deleteIDs = append(deleteIDs, ref.ID)
	}

	return deleteIDs
}
