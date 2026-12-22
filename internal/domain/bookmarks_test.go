package domain

import (
	"strings"
	"testing"
	"time"
)

func TestExportBookmarks(t *testing.T) {
	t.Parallel()

	pages := []SavedPageBookmark{
		{
			URL:     mustURL(t, "https://user:secret@example.com/a?x=1&y=2"),
			Title:   "</A>\n<script>alert(1)</script> & more",
			SavedAt: time.UnixMilli(1700000000123),
		},
		{URL: mustURL(t, "https://example.com/b"), Title: "Read (https://user:secret@example.com/c)", SavedAt: time.Unix(1700000001, 0), Read: true},
	}
	got := string(ExportBookmarks(pages))
	want := `<DT><A HREF="https://example.com/a?x=1&amp;y=2" ADD_DATE="1700000000" TOREAD="1">&lt;/A&gt;&#10;&lt;script&gt;alert(1)&lt;/script&gt; &amp; more</A>
<DT><A HREF="https://example.com/b" ADD_DATE="1700000001" TOREAD="0">Read (https://example.com/c)</A>`
	if !strings.Contains(got, want) || strings.Contains(got, "secret") || strings.Contains(got, "<script>") {
		t.Fatal("expected escaped, credential-free bookmarks with save times and read states")
	}
}
