package domain

import "testing"

func opmlTestFeed(t *testing.T, id string, title string, rawURL string) Feed {
	t.Helper()

	return Feed{ID: id, Title: title, URL: mustURL(t, rawURL)}
}

func opmlTestFolderName(feed OPMLFeedInput) string {
	if feed.FolderName == nil {
		return "<top>"
	}

	return *feed.FolderName
}
