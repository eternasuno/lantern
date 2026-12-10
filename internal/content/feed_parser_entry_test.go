package content

import (
	"crypto/sha256"
	"fmt"
	"testing"
)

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
	if entry.URL == nil || !entry.URL.HasCredentials() {
		t.Fatal("expected credentials to stay on the stored entry URL")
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

func TestParseFeedKeepsEntriesWithoutValidURL(t *testing.T) {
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
	if len(feed.Entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(feed.Entries))
	}

	if feed.Entries[0].URL != nil || feed.Entries[2].URL != nil {
		t.Fatal("expected invalid RSS links to leave entries without URLs")
	}

	if got := feed.Entries[1].URL; got == nil || got.Raw() != "https://example.com/kept" {
		t.Fatalf("expected relative entry URL to resolve, got %v", got)
	}

	atomBody := `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Feed</title>
  <entry><title>Self only</title><link rel="self" href="https://example.com/self"/></entry>
  <entry><title>Enclosure only</title><link rel="enclosure" href="https://example.com/audio.mp3"/></entry>
</feed>`

	atomFeed := parseFeed(t, atomBody, "https://example.com/atom.xml")
	if len(atomFeed.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(atomFeed.Entries))
	}

	for _, entry := range atomFeed.Entries {
		if entry.URL != nil {
			t.Fatalf("expected non-alternate links to be ignored, got URL %v", entry.URL)
		}
	}
}

func TestParseFeedFingerprintsEntriesWithoutURLOrGUID(t *testing.T) {
	t.Parallel()

	const body = `<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/"><channel><title>Feed</title>
  <item><title>  With content  </title><description>Ignored</description><content:encoded><![CDATA[ <p>Content</p> ]]></content:encoded></item>
  <item><title>  With description  </title><description>  Description  </description></item>
  <item><description>  No title  </description></item>
  <item><title>Untitled</title></item>
  <item><title>   </title><description>   </description><content:encoded><![CDATA[<script>discard</script>]]></content:encoded></item>
  </channel></rss>`
	feed := parseFeed(t, body, "https://example.com/feed.xml")
	fingerprintInputs := []string{
		"With content\x00<p>Content</p>",
		"With description\x00Description",
		"Untitled\x00No title",
		"Untitled\x00",
	}
	if len(feed.Entries) != len(fingerprintInputs) {
		t.Fatalf("expected %d entries, got %d", len(fingerprintInputs), len(feed.Entries))
	}

	for i, input := range fingerprintInputs {
		entry := feed.Entries[i]
		want := fmt.Sprintf("%x", sha256.Sum256([]byte(input)))
		if entry.URL != nil || entry.GUID == nil || *entry.GUID != want {
			t.Fatalf("entry %d: expected nil URL and fingerprint %s, got %+v", i, want, entry)
		}
	}
}

func TestParseFeedResolvesURLLessEntryHTMLAgainstFeedURL(t *testing.T) {
	t.Parallel()

	const body = `{"version":"https://jsonfeed.org/version/1.1","items":[
  {"id":"opaque-id","content_html":"<a href='article'>Read</a><img src='cover.png'>"}
  ]}`
	feed := parseFeed(t, body, "https://user:pass@example.com/feeds/final.json")
	if len(feed.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(feed.Entries))
	}

	entry := feed.Entries[0]
	if entry.URL != nil || entry.GUID == nil || *entry.GUID != "opaque-id" || entry.Content == nil {
		t.Fatalf("expected URL-less entry with original GUID and content, got %+v", entry)
	}

	requireContains(t, *entry.Content, `href="https://example.com/feeds/article"`)
	requireContains(t, *entry.Content, `src="https://example.com/feeds/cover.png"`)
	requireNotContains(t, *entry.Content, "user:pass@")
}

func TestParseRSSGUIDWithOptionalURL(t *testing.T) {
	t.Parallel()

	body := `<rss version="2.0"><channel><title>Feed</title>
 <item><link>/preferred</link><guid> https://example.com/other </guid></item>
 <item><guid>https://example.com/fallback</guid></item>
 <item><guid isPermaLink=" FaLsE ">https://example.com/disabled</guid></item>
 <item><guid>123</guid></item>
 </channel></rss>`
	feed := parseFeed(t, body, "https://example.com/feed.xml")
	if len(feed.Entries) != 4 {
		t.Fatalf("expected 4 entries, got %d", len(feed.Entries))
	}

	for i, want := range []struct{ url, guid string }{
		{"https://example.com/preferred", "https://example.com/other"},
		{"https://example.com/fallback", "https://example.com/fallback"},
		{"", "https://example.com/disabled"},
		{"", "123"},
	} {
		entry := feed.Entries[i]
		if want.url == "" && entry.URL != nil {
			t.Fatalf("entry %d: expected nil URL, got %v", i, entry.URL)
		}

		if want.url != "" && (entry.URL == nil || entry.URL.Raw() != want.url) {
			t.Fatalf("entry %d: expected URL %q, got %v", i, want.url, entry.URL)
		}

		if entry.GUID == nil || *entry.GUID != want.guid {
			t.Fatalf("entry %d: expected URL %q and GUID %q, got %+v", i, want.url, want.guid, entry)
		}
	}
}

func TestParseAtomIDWithOptionalURL(t *testing.T) {
	t.Parallel()

	body := `<feed xmlns="http://www.w3.org/2005/Atom"><title>Feed</title>
 <entry><id>tag:example.com,2024:one</id><link rel="alternate" href="/preferred"/></entry>
 <entry><id>tag:example.com,2024:two</id></entry>
 <entry><id>https://example.com/fallback</id></entry>
 </feed>`
	feed := parseFeed(t, body, "https://example.com/atom.xml")
	if len(feed.Entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(feed.Entries))
	}

	for i, want := range []struct{ url, guid string }{
		{"https://example.com/preferred", "tag:example.com,2024:one"},
		{"", "tag:example.com,2024:two"},
		{"https://example.com/fallback", "https://example.com/fallback"},
	} {
		entry := feed.Entries[i]
		if want.url == "" && entry.URL != nil {
			t.Fatalf("entry %d: expected nil URL, got %v", i, entry.URL)
		}

		if want.url != "" && (entry.URL == nil || entry.URL.Raw() != want.url) {
			t.Fatalf("entry %d: expected URL %q, got %v", i, want.url, entry.URL)
		}

		if entry.GUID == nil || *entry.GUID != want.guid {
			t.Fatalf("entry %d: expected URL %q and GUID %q, got %+v", i, want.url, want.guid, entry)
		}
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
