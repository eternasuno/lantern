package content

import "testing"

const credentialedRSSFixture = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/">
  <channel>
    <title>Credentialed Feed</title>
    <link>https://example.com/</link>
    <item>
      <title>Credentialed entry</title>
      <link>/posts/one</link>
      <description><![CDATA[<a href="/about">about</a>]]></description>
      <content:encoded><![CDATA[<p><a href="https://entry:pw@example.com/secret">link</a><img src="https://entry:pw@example.com/pic.png"></p>]]></content:encoded>
    </item>
  </channel>
</rss>`

func TestParseFeedStripsURLCredentials(t *testing.T) {
	t.Parallel()

	feed := parseFeed(t, credentialedRSSFixture, "https://user:secret@example.com/feed.xml")

	if len(feed.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(feed.Entries))
	}

	entry := feed.Entries[0]
	if !entry.URL.HasCredentials() {
		t.Fatalf("expected credentials to stay on the stored entry url, got %q", entry.URL.RedactedString())
	}

	if entry.URL.RedactedString() != "https://example.com/posts/one" {
		t.Fatalf("expected redacted entry url, got %q", entry.URL.RedactedString())
	}

	if entry.Description == nil {
		t.Fatalf("expected description to be sanitized")
	}

	if entry.Content == nil {
		t.Fatalf("expected content to be sanitized")
	}

	requireContains(t, *entry.Description, `href="https://example.com/about"`)
	requireContains(t, *entry.Content, `href="https://example.com/secret"`)
	requireContains(t, *entry.Content, `src="https://example.com/pic.png"`)

	for _, credential := range []string{"user:", "secret@", "entry:pw@", "@example.com"} {
		requireNotContains(t, *entry.Description, credential)
		requireNotContains(t, *entry.Content, credential)
	}
}

func TestParseFeedDropsEntriesWithoutValidURL(t *testing.T) {
	t.Parallel()

	rssBody := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Feed</title>
    <item><title>Script link</title><link>javascript:alert(1)</link></item>
    <item><title>Relative link</title><link>/kept</link></item>
    <item><title>FTP link</title><link>ftp://example.com/file</link></item>
  </channel>
</rss>`

	feed := parseFeed(t, rssBody, "https://example.com/feed.xml")
	if len(feed.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(feed.Entries))
	}

	if feed.Entries[0].URL.Raw() != "https://example.com/kept" {
		t.Fatalf("expected kept entry url, got %q", feed.Entries[0].URL.Raw())
	}

	atomBody := `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Feed</title>
  <entry><title>Self only</title><link rel="self" href="https://example.com/self"/></entry>
  <entry><title>Enclosure only</title><link rel="enclosure" href="https://example.com/audio.mp3"/></entry>
</feed>`

	atomFeed := parseFeed(t, atomBody, "https://example.com/atom.xml")
	if len(atomFeed.Entries) != 0 {
		t.Fatalf("expected non-alternate links to be ignored, got %d entries", len(atomFeed.Entries))
	}
}

func TestParseAtomEntrySkipsInvalidAlternate(t *testing.T) {
	t.Parallel()

	body := `<feed xmlns="http://www.w3.org/2005/Atom"><title>Feed</title>
  <entry>
    <id>https://example.com/link-id</id>
    <link rel="alternate" type="text/html" href="ftp://example.com/preferred"/>
    <link rel="alternate" href="/untyped"/>
  </entry>
  <entry>
    <id>https://example.com/fallback</id>
    <link rel="alternate" type="text/html" href="ftp://example.com/invalid"/>
  </entry>
</feed>`

	feed := parseFeed(t, body, "https://example.com/atom.xml")
	if len(feed.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(feed.Entries))
	}

	for i, want := range []string{"https://example.com/untyped", "https://example.com/fallback"} {
		if got := feed.Entries[i].URL.Raw(); got != want {
			t.Errorf("entry %d: expected URL %q, got %q", i, want, got)
		}
	}
}

func TestParseFeedSkipsEntryWhenSanitizeFails(t *testing.T) {
	t.Parallel()

	body := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Feed</title>
    <item><title>Broken</title><link>https://example.com/broken</link><description>boom</description></item>
    <item><title>Fine</title><link>https://example.com/fine</link><description>fine</description></item>
  </channel>
</rss>`

	parser := NewFeedParser(failingSanitizer{failOn: "boom"})
	feed, err := parser.ParseFeed([]byte(body), "https://example.com/feed.xml")
	if err != nil {
		t.Fatalf("expected feed to parse, got %v", err)
	}

	if len(feed.Entries) != 1 {
		t.Fatalf("expected 1 kept entry, got %d", len(feed.Entries))
	}

	if feed.Entries[0].Title != "Fine" {
		t.Fatalf("expected the sanitizable entry to be kept, got %q", feed.Entries[0].Title)
	}
}
