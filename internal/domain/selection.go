package domain

type entryIdentity struct {
	guid    string
	hasGUID bool
	url     string
}

// PlanFeedSync plans inserts, source updates, and pruning from refs ordered newest first.
func PlanFeedSync(sourceEntries []ParsedFeedEntry, storedRefs []StoredRef, retention int, newID func() string) FeedSyncPlan {
	topEntries := dedupeTopEntries(sourceEntries, retention)
	retained, pending, updates := planRetainedItems(topEntries, storedRefs)
	newItems := buildNewFeedItems(pending, newID)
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

func planRetainedItems(topEntries []ParsedFeedEntry, storedRefs []StoredRef) (map[string]struct{}, []ParsedFeedEntry, []PlannedFeedItem) {
	storedIDs := make(map[entryIdentity][]string, len(storedRefs))
	for _, ref := range storedRefs {
		key := feedEntryIdentity(ref.GUID, ref.URL)
		storedIDs[key] = append(storedIDs[key], ref.ID)
	}

	retained := make(map[string]struct{}, min(len(topEntries), len(storedRefs)))
	pending := make([]ParsedFeedEntry, 0, len(topEntries))
	updates := make([]PlannedFeedItem, 0, min(len(topEntries), len(storedRefs)))
	for _, entry := range topEntries {
		storedID, ok := claimStoredItem(entry, storedIDs)
		if !ok {
			pending = append(pending, entry)

			continue
		}

		retained[storedID] = struct{}{}
		updates = append(updates, planFeedItem(storedID, entry))
	}

	return retained, pending, updates
}

func claimStoredItem(entry ParsedFeedEntry, storedIDs map[entryIdentity][]string) (string, bool) {
	key := feedEntryIdentity(entry.GUID, entry.URL)
	ids := storedIDs[key]
	if len(ids) == 0 && entry.GUID != nil && entry.URL != nil {
		key = feedEntryIdentity(nil, entry.URL)
		ids = storedIDs[key]
	}

	if len(ids) == 0 {
		return "", false
	}

	storedIDs[key] = ids[1:]

	return ids[0], true
}

func buildNewFeedItems(pending []ParsedFeedEntry, newID func() string) []PlannedFeedItem {
	newItems := make([]PlannedFeedItem, len(pending))
	for i := len(pending) - 1; i >= 0; i-- {
		newItems[i] = planFeedItem(newID(), pending[i])
	}

	return newItems
}

func planFeedItem(id string, entry ParsedFeedEntry) PlannedFeedItem {
	title, description, content := NormalizeArticleValues(entry.Title, entry.Description, entry.Content)

	return PlannedFeedItem{
		ID:          id,
		GUID:        entry.GUID,
		URL:         entry.URL,
		Title:       title,
		Description: description,
		Content:     content,
		PublishedAt: entry.PublishedAt,
	}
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
