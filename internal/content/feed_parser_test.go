package content

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestParseFeedStripsBOM(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		body  string
		title string
	}{
		{name: "rss", body: rssFixture, title: "Example Feed"},
		{name: "rdf", body: rdfFixture, title: "RDF Feed"},
		{name: "atom", body: atomFixture, title: "Atom Feed"},
		{name: "json", body: jsonFixture, title: "JSON Feed"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			body := "\xef\xbb\xbf \n" + testCase.body
			feed := parseFeed(t, body, "https://example.com/feed")

			if feed.Title != testCase.title {
				t.Fatalf("expected title %q, got %q", testCase.title, feed.Title)
			}

			if len(feed.Entries) == 0 {
				t.Fatalf("expected parsed entries")
			}
		})
	}
}

func TestParseFeedRejectsMalformedPayload(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		body string
	}{
		{name: "empty body", body: ""},
		{name: "whitespace only", body: "  \n\t "},
		{name: "bom only", body: "\xef\xbb\xbf"},
		{name: "unsupported payload", body: "not a feed"},
		{name: "truncated rss", body: `<rss version="2.0"><channel><title>Feed</title>`},
		{name: "rss trailing garbage", body: rssFixture + "garbage"},
		{name: "rss second root", body: rssFixture + "<rss/>"},
		{name: "truncated atom", body: `<feed xmlns="http://www.w3.org/2005/Atom"><title>Feed</title>`},
		{name: "html document", body: `<html><body><p>hello</p></body></html>`},
		{name: "truncated json", body: `{"version": "https://jsonfeed.org/version/1.1", "items": [`},
		{name: "json trailing garbage", body: jsonFixture + "{}"},
		{name: "json missing version", body: `{"title": "Feed", "items": []}`},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := NewFeedParser(NewSanitizer()).ParseFeed([]byte(testCase.body), "https://example.com/feed")
			requireErrorCode(t, err, domain.ErrFeedParserError)
		})
	}
}

func TestParseFeedTitleFallsBackToHost(t *testing.T) {
	t.Parallel()

	body := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title> </title>
    <description></description>
    <link>https://example.com/</link>
    <item><title>Entry</title><link>https://example.com/entry</link></item>
  </channel>
</rss>`

	feed := parseFeed(t, body, "https://Example.COM/feed.xml")
	if feed.Title != "example.com" {
		t.Fatalf("expected title %q, got %q", "example.com", feed.Title)
	}

	if feed.Description != nil {
		t.Fatalf("expected no description, got %q", *feed.Description)
	}

	untitled := parseFeed(t, body, "")
	if untitled.Title != "Untitled" {
		t.Fatalf("expected title %q, got %q", "Untitled", untitled.Title)
	}
}

func TestParseFeedKeepsTitleOnlyEntryWithoutBaseURL(t *testing.T) {
	t.Parallel()

	const body = `<rss version="2.0"><channel><title>Feed</title>
  <item><title>Title only</title></item>
</channel></rss>`
	feed := parseFeed(t, body, "")
	if len(feed.Entries) != 1 {
		t.Fatalf("entry count = %d, want 1", len(feed.Entries))
	}

	entry := feed.Entries[0]
	if entry.Title != "Title only" || entry.URL != nil {
		t.Fatalf("expected a title-only entry, got %+v", entry)
	}

	wantGUID := fmt.Sprintf("%x", sha256.Sum256([]byte("Title only\x00")))
	if entry.GUID == nil || *entry.GUID != wantGUID {
		t.Fatalf("expected entry GUID %q, got %+v", wantGUID, entry)
	}
}
