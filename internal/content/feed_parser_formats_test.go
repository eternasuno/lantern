package content

import (
	"strings"
	"testing"
)

const rssFixture = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/" xmlns:dc="http://purl.org/dc/elements/1.1/">
  <channel>
    <title>Example Feed</title>
    <description>Feed description</description>
    <link>https://example.com/</link>
    <item>
      <title>First post</title>
      <link>/posts/first</link>
      <description>Plain description</description>
      <content:encoded><![CDATA[<p>Rich <strong>content</strong><a href="/posts/first#comments">Comments</a><script>alert(1)</script></p>]]></content:encoded>
      <pubDate>Mon, 02 Jan 2006 15:04:05 GMT</pubDate>
      <dc:date>2020-05-06T07:08:09Z</dc:date>
    </item>
    <item>
      <title>Second post</title>
      <link>https://example.com/posts/second</link>
      <description>Description only</description>
    </item>
    <item>
      <title>Missing link</title>
      <description>Dropped entry</description>
    </item>
  </channel>
</rss>`

const rdfFixture = `<?xml version="1.0" encoding="UTF-8"?>
<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns="http://purl.org/rss/1.0/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:content="http://purl.org/rss/1.0/modules/content/">
  <channel rdf:about="https://example.com/feed.rdf">
    <title>RDF Feed</title>
    <description>RDF description</description>
    <link>https://example.com/</link>
    <items>
      <rdf:Seq>
        <rdf:li rdf:resource="https://example.com/rdf/one"/>
      </rdf:Seq>
    </items>
  </channel>
  <item rdf:about="https://example.com/rdf/one">
    <title>RDF entry</title>
    <link>/rdf/one</link>
    <description>RDF entry description</description>
    <content:encoded><![CDATA[<p>RDF rich content</p>]]></content:encoded>
    <dc:date>2021-03-04T05:06:07Z</dc:date>
  </item>
</rdf:RDF>`

const atomFixture = `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Atom Feed</title>
  <subtitle>Atom subtitle</subtitle>
  <link rel="self" href="https://example.com/atom.xml"/>
  <entry>
    <title>Typed alternate</title>
    <link rel="self" href="https://example.com/self/one"/>
    <link rel="enclosure" href="https://example.com/audio/one.mp3" type="audio/mpeg"/>
    <link rel="alternate" href="/entries/untyped"/>
    <link rel="alternate" type="text/html" href="/entries/typed"/>
    <link rel="alternate" type="text/html" href="/entries/typed-later"/>
    <summary type="text">Tom &amp; Jerry &lt;b&gt;bold&lt;/b&gt;</summary>
    <content type="html">&lt;p&gt;Atom content &amp;amp; more&lt;/p&gt;</content>
    <published>2022-01-02T03:04:05Z</published>
    <updated>2023-01-02T03:04:05Z</updated>
  </entry>
  <entry>
    <title>Untyped alternate</title>
    <link rel="related" href="https://example.com/related/two"/>
    <link rel="alternate" type="application/json" href="/entries/other-before-untyped"/>
    <link rel="alternate" href="/entries/two"/>
    <link rel="alternate" href="/entries/untyped-later"/>
    <summary>Plain &amp; untyped summary</summary>
    <content type="html" src="https://example.com/external-content"/>
    <updated>2023-05-06T07:08:09Z</updated>
  </entry>
  <entry>
    <title>Other alternate</title>
    <link rel="alternate" type="application/json" href="https://example.com/entries/three"/>
    <link rel="alternate" type="application/xml" href="/entries/other-later"/>
    <content type="text">Text &lt;i&gt;content&lt;/i&gt;</content>
  </entry>
</feed>`

const atomSummarySlotsFixture = `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Atom Summary Slots</title>
  <entry><title>No summary</title><link rel="alternate" href="https://example.com/slots/one"/></entry>
  <entry><title>Rich summary</title><link rel="alternate" href="https://example.com/slots/two"/><summary type="html">&lt;p&gt;Rich&lt;/p&gt;</summary></entry>
  <entry><title>Text summary</title><link rel="alternate" href="https://example.com/slots/three"/><summary type="text">1 &lt; 2</summary></entry>
</feed>`

const jsonFixture = `{
  "version": "https://jsonfeed.org/version/1.1",
  "title": "JSON Feed",
  "description": "JSON description",
  "items": [
    {
      "id": "1",
      "url": "/json/one",
      "external_url": "https://external.example/one",
      "title": "JSON one",
      "summary": "Summary & <b>bold</b>",
      "content_html": "<p>HTML content</p>",
      "content_text": "ignored text",
      "date_published": "2024-05-06T07:08:09Z",
      "date_modified": "2025-05-06T07:08:09Z"
    },
    {
      "id": "2",
      "url": "https://example.com/json/two",
      "title": "JSON two",
      "content_text": "Plain & <i>text</i>",
      "date_published": "not a date"
    },
    {
      "id": "3",
      "external_url": "https://example.com/external-only",
      "title": "Missing url"
    }
  ]
}`

func TestParseRSSEntries(t *testing.T) {
	t.Parallel()

	feed := parseFeed(t, rssFixture, "https://example.com/feed.xml")

	if feed.Title != "Example Feed" {
		t.Fatalf("expected feed title %q, got %q", "Example Feed", feed.Title)
	}

	if feed.Description == nil || *feed.Description != "Feed description" {
		t.Fatalf("expected feed description %q", "Feed description")
	}

	if len(feed.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(feed.Entries))
	}

	first := feed.Entries[0]
	if first.URL.Raw() != "https://example.com/posts/first" {
		t.Fatalf("expected resolved url, got %q", first.URL.Raw())
	}

	if first.Title != "First post" {
		t.Fatalf("expected entry title %q, got %q", "First post", first.Title)
	}

	if first.Description == nil || *first.Description != "Plain description" {
		t.Fatalf("expected entry description %q", "Plain description")
	}

	if first.Content == nil || *first.Content != `<p>Rich <strong>content</strong><a href="https://example.com/posts/first#comments" target="_blank" rel="noopener noreferrer">Comments</a></p>` {
		t.Fatalf("expected content from content:encoded, got %v", first.Content)
	}

	requireTime(t, first.PublishedAt, "2006-01-02T15:04:05Z")

	second := feed.Entries[1]
	if second.Content != nil {
		t.Fatalf("expected description to never become content, got %q", *second.Content)
	}

	if second.PublishedAt != nil {
		t.Fatalf("expected no published time, got %s", second.PublishedAt)
	}
}

func TestParseRDFEntriesUseDublinCoreDate(t *testing.T) {
	t.Parallel()

	feed := parseFeed(t, rdfFixture, "https://example.com/feed.rdf")

	if feed.Title != "RDF Feed" {
		t.Fatalf("expected feed title %q, got %q", "RDF Feed", feed.Title)
	}

	if len(feed.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(feed.Entries))
	}

	entry := feed.Entries[0]
	if entry.URL.Raw() != "https://example.com/rdf/one" {
		t.Fatalf("expected resolved url, got %q", entry.URL.Raw())
	}

	if entry.Description == nil || *entry.Description != "RDF entry description" {
		t.Fatalf("expected entry description %q", "RDF entry description")
	}

	if entry.Content == nil || *entry.Content != "<p>RDF rich content</p>" {
		t.Fatalf("expected content from content:encoded, got %v", entry.Content)
	}

	requireTime(t, entry.PublishedAt, "2021-03-04T05:06:07Z")
}

func TestParseAtomEntries(t *testing.T) {
	t.Parallel()

	feed := parseFeed(t, atomFixture, "https://example.com/atom.xml")

	if feed.Title != "Atom Feed" {
		t.Fatalf("expected feed title %q, got %q", "Atom Feed", feed.Title)
	}

	if feed.Description == nil || *feed.Description != "Atom subtitle" {
		t.Fatalf("expected feed description from subtitle")
	}

	if len(feed.Entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(feed.Entries))
	}

	first := feed.Entries[0]
	if first.URL.Raw() != "https://example.com/entries/typed" {
		t.Fatalf("expected text/html alternate link, got %q", first.URL.Raw())
	}

	if first.Description == nil || *first.Description != "Tom &amp; Jerry &lt;b&gt;bold&lt;/b&gt;" {
		t.Fatalf("expected escaped plain text summary, got %v", first.Description)
	}

	if first.Content == nil || *first.Content != "<p>Atom content &amp; more</p>" {
		t.Fatalf("expected sanitized html content, got %v", first.Content)
	}

	requireTime(t, first.PublishedAt, "2022-01-02T03:04:05Z")

	second := feed.Entries[1]
	if second.URL.Raw() != "https://example.com/entries/two" {
		t.Fatalf("expected untyped alternate link, got %q", second.URL.Raw())
	}

	if second.Description == nil || *second.Description != "Plain &amp; untyped summary" {
		t.Fatalf("expected escaped untyped summary, got %v", second.Description)
	}

	if second.Content != nil {
		t.Fatalf("expected content[src] to be ignored, got %q", *second.Content)
	}

	if second.PublishedAt != nil {
		t.Fatalf("expected updated to be ignored, got %s", second.PublishedAt)
	}

	third := feed.Entries[2]
	if third.URL.Raw() != "https://example.com/entries/three" {
		t.Fatalf("expected other alternate link, got %q", third.URL.Raw())
	}

	if third.Content == nil || *third.Content != "Text &lt;i&gt;content&lt;/i&gt;" {
		t.Fatalf("expected escaped plain text content, got %v", third.Content)
	}

	if third.Description != nil {
		t.Fatalf("expected no description, got %q", *third.Description)
	}
}

func TestParseAtomSummaryTypeSlotsAlign(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, payload          string
		descriptions, contents []*string
	}{
		{name: "summary slots", payload: atomSummarySlotsFixture, descriptions: []*string{nil, atomText("<p>Rich</p>"), atomText("1 &lt; 2")}},
		{name: "extension elements", payload: `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom" xmlns:ext="https://example.com/ext">
  <title>Ext Atom</title>
  <ext:entry>
    <ext:summary type="html">&lt;b&gt;Ext&lt;/b&gt;</ext:summary>
  </ext:entry>
  <entry>
    <title>First</title>
    <link href="https://example.com/1"/>
    <ext:summary type="html">&lt;b&gt;Ignored&lt;/b&gt;</ext:summary>
    <summary type="text">1 &lt; 2</summary>
  </entry>
  <entry>
    <title>Second</title>
    <link href="https://example.com/2"/>
    <summary type="html">&lt;p&gt;Rich&lt;/p&gt;</summary>
  </entry>
</feed>`, descriptions: []*string{atomText("1 &lt; 2"), atomText("<p>Rich</p>")}},
		{name: "namespaced type attributes", payload: `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom" xmlns:ext="https://example.com/ext">
  <title>Namespaced Type</title>
  <entry>
    <title>Namespaced only</title>
    <link href="https://example.com/1"/>
    <summary ext:type="html">&lt;b&gt;Summary&lt;/b&gt;</summary>
    <content ext:type="html">&lt;b&gt;Content&lt;/b&gt;</content>
  </entry>
  <entry>
    <title>Both present</title>
    <link href="https://example.com/2"/>
    <summary ext:type="text" type="html">&lt;p&gt;Summary&lt;/p&gt;</summary>
    <content ext:type="text" type="html">&lt;p&gt;Content&lt;/p&gt;</content>
  </entry>
</feed>`, descriptions: []*string{atomText("&lt;b&gt;Summary&lt;/b&gt;"), atomText("<p>Summary</p>")}, contents: []*string{atomText("&lt;b&gt;Content&lt;/b&gt;"), atomText("<p>Content</p>")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			feed := parseFeed(t, tc.payload, "https://example.com/feed.atom")
			if len(feed.Entries) != len(tc.descriptions) {
				t.Fatalf("got %d entries, want %d", len(feed.Entries), len(tc.descriptions))
			}
			for i, want := range tc.descriptions {
				got := feed.Entries[i].Description
				if (got == nil) != (want == nil) || got != nil && *got != *want {
					t.Fatalf("entry %d description = %v, want %v", i, got, want)
				}
				if tc.contents != nil {
					got, want = feed.Entries[i].Content, tc.contents[i]
					if got == nil || *got != *want {
						t.Fatalf("entry %d content = %v, want %v", i, got, want)
					}
				}
			}
		})
	}
}

func TestParseRSSGUIDFallback(t *testing.T) {
	t.Parallel()

	body := `<rss version="2.0"><channel><title>Feed</title>
 <item><link>/preferred</link><guid> https://example.com/other </guid></item>
 <item><guid>https://example.com/fallback</guid></item>
 <item><guid isPermaLink=" FaLsE ">https://example.com/disabled</guid></item>
 <item><guid>123</guid></item>
 </channel></rss>`
	feed := parseFeed(t, body, "https://example.com/feed.xml")
	if len(feed.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(feed.Entries))
	}

	for i, want := range []struct{ url, guid string }{
		{"https://example.com/preferred", "https://example.com/other"},
		{"https://example.com/fallback", "https://example.com/fallback"},
	} {
		entry := feed.Entries[i]
		if entry.URL.Raw() != want.url || entry.GUID == nil || *entry.GUID != want.guid {
			t.Fatalf("entry %d: expected URL %q and GUID %q, got %+v", i, want.url, want.guid, entry)
		}
	}
}

func TestParseAtomIDFallback(t *testing.T) {
	t.Parallel()

	body := `<feed xmlns="http://www.w3.org/2005/Atom"><title>Feed</title>
 <entry><id>tag:example.com,2024:one</id><link rel="alternate" href="/preferred"/></entry>
 <entry><id>tag:example.com,2024:two</id></entry>
 <entry><id>https://example.com/fallback</id></entry>
 </feed>`
	feed := parseFeed(t, body, "https://example.com/atom.xml")
	if len(feed.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(feed.Entries))
	}

	for i, want := range []struct{ url, guid string }{
		{"https://example.com/preferred", "tag:example.com,2024:one"},
		{"https://example.com/fallback", "https://example.com/fallback"},
	} {
		entry := feed.Entries[i]
		if entry.URL.Raw() != want.url || entry.GUID == nil || *entry.GUID != want.guid {
			t.Fatalf("entry %d: expected URL %q and GUID %q, got %+v", i, want.url, want.guid, entry)
		}
	}
}

func TestParseJSONFeedIDs(t *testing.T) {
	t.Parallel()

	body := `{"version":"https://jsonfeed.org/version/1.1","items":[
 {"id":"  string-id  ","url":"/string"},
 {"id":123,"url":"/number"},
 {"id":-1.20e+03,"url":"/exponent"},
 {"id":{"value":"ignored"},"url":"/object"},
 {"id":"https://example.com/fallback","url":"ftp://example.com/invalid"},
 {"external_url":"https://example.com/external-only"},
 {"id":"  ","url":"/blank"},
 {"id":"` + strings.Repeat("a", 2049) + `","url":"/oversized"}
 ]}`
	feed := parseFeed(t, body, "https://example.com/feed.json")
	expected := []struct{ path, guid string }{
		{"/string", "string-id"}, {"/number", "123"}, {"/exponent", "-1.20e+03"},
		{"/object", ""}, {"/fallback", "https://example.com/fallback"}, {"/blank", ""}, {"/oversized", ""},
	}
	if len(feed.Entries) != len(expected) {
		t.Fatalf("expected %d entries, got %d", len(expected), len(feed.Entries))
	}

	for i, want := range expected {
		entry := feed.Entries[i]
		if entry.URL.Raw() != "https://example.com"+want.path {
			t.Fatalf("entry %d: expected path %q, got URL %q", i, want.path, entry.URL.Raw())
		}

		if want.guid == "" {
			if entry.GUID != nil {
				t.Fatalf("entry %d: expected absent GUID, got %q", i, *entry.GUID)
			}

			continue
		}

		if entry.GUID == nil || *entry.GUID != want.guid {
			t.Fatalf("entry %d: expected GUID %q, got %v", i, want.guid, entry.GUID)
		}
	}
}

func atomText(value string) *string { return &value }

func TestParseJSONFeedEntries(t *testing.T) {
	t.Parallel()

	feed := parseFeed(t, jsonFixture, "https://example.com/feed.json")

	if feed.Title != "JSON Feed" {
		t.Fatalf("expected feed title %q, got %q", "JSON Feed", feed.Title)
	}

	if feed.Description == nil || *feed.Description != "JSON description" {
		t.Fatalf("expected feed description %q", "JSON description")
	}

	if len(feed.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(feed.Entries))
	}

	first := feed.Entries[0]
	if first.URL.Raw() != "https://example.com/json/one" {
		t.Fatalf("expected url resolved from url field, got %q", first.URL.Raw())
	}

	if first.Description == nil || *first.Description != "Summary &amp; &lt;b&gt;bold&lt;/b&gt;" {
		t.Fatalf("expected escaped summary, got %v", first.Description)
	}

	if first.Content == nil || *first.Content != "<p>HTML content</p>" {
		t.Fatalf("expected content_html preferred over content_text, got %v", first.Content)
	}

	requireTime(t, first.PublishedAt, "2024-05-06T07:08:09Z")

	second := feed.Entries[1]
	if second.Content == nil || *second.Content != "Plain &amp; &lt;i&gt;text&lt;/i&gt;" {
		t.Fatalf("expected escaped content_text, got %v", second.Content)
	}

	if second.PublishedAt != nil {
		t.Fatalf("expected unparseable date to stay absent, got %s", second.PublishedAt)
	}
}
