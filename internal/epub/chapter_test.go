package epub

import (
	"context"
	"github.com/eternasuno/lantern/internal/domain"
	"strings"
	"testing"
)

func TestBuildBooksSerializesChapterBodiesAsXML(t *testing.T) {
	t.Parallel()

	articles := []domain.KindleArticle{{
		ID:          "item-1",
		SourceTitle: "示例订阅源",
		URL:         "https://example.com/posts/1",
		Title:       "杂乱 HTML",
		HTMLBody: strings.Join([]string{
			`<p>a &amp; b &copy; &nbsp; &lt;tag&gt;</p>`,
			`<ul><li>one<li>two</ul>`,
			`<table><tr><td>cell</td></tr></table>`,
			`<pre><code>if (a < b) &amp;&amp; c</code></pre>`,
			`<!-- comment -->`,
			`<script>var x = "<b>";</script>`,
			`<svg viewBox="0 0 10 10"><circle cx="5" cy="5" r="4"/></svg>`,
			`<div data-x="1" :class="vue" @click="go()" title="line` + "\n" + `two">attrs</div>`,
			`<img src="data:image/png;base64,AAAA">`,
			`<video controls><source src="https://example.com/v.mp4" type="video/mp4"></video>`,
		}, ""),
	}}

	books, err := newTestBuilder(testConfig{}).BuildBooks(context.Background(), "2026-03-15", articles)
	if err != nil {
		t.Fatalf("BuildBooks() error = %v", err)
	}

	reader := openArchive(t, books[0].Data)
	chapter := string(entryBody(t, entryByName(t, reader, "OEBPS/chapters/chapter-0001.xhtml")))
	requireValidXML(t, "OEBPS/chapters/chapter-0001.xhtml", []byte(chapter))

	for _, want := range []string{
		`a &amp; b ©   &lt;tag&gt;`,
		`<ul><li>one</li><li>two</li></ul>`,
		`<table><tbody><tr><td>cell</td></tr></tbody></table>`,
		`<pre><code>if (a &lt; b) &amp;&amp; c</code></pre>`,
		`<script>var x = "&lt;b&gt;";</script>`,
		`<svg viewBox="0 0 10 10"><circle cx="5" cy="5" r="4"></circle></svg>`,
		`<div data-x="1" title="line&#10;two">attrs</div>`,
		`<source src="https://example.com/v.mp4" type="video/mp4"/>`,
	} {
		if !strings.Contains(chapter, want) {
			t.Fatalf("chapter missing %q:\n%s", want, chapter)
		}
	}

	for _, unwanted := range []string{"<!--", ":class", "@click", "<img"} {
		if strings.Contains(chapter, unwanted) {
			t.Fatalf("chapter still contains %q:\n%s", unwanted, chapter)
		}
	}
}

func TestChapterNavOpfUncompressedBytesMatchesRenderedDelta(t *testing.T) {
	t.Parallel()

	meta := archiveMeta{
		title:    "Lantern (1/2)",
		locale:   bookLocales[domain.KindleLanguageChinese],
		identity: newBookIdentity(fixedEPUBTime()),
	}
	before := renderedNavOpfSize(meta)
	for i, ch := range []chapterMeta{
		{title: "First", section: "Read Later", sectionNumber: 1},
		{title: "Continuation", section: "Read Later", sectionNumber: 2},
		{title: "Title & <escaped>", section: "订阅源 & <folder>", sectionNumber: 1, hasRemoteResources: true},
	} {
		var images []imageManifestItem
		if i == 2 {
			images = []imageManifestItem{{number: 1, fileName: "img-0001.png", mediaType: "image/png"}}
		}

		meta.chapters = append(meta.chapters, ch)
		meta.images = append(meta.images, images...)
		after := renderedNavOpfSize(meta)
		got := chapterNavOpfUncompressedBytes(i, ch, images)
		if want := int64(after - before); got != want {
			t.Fatalf("chapter %d: metadata estimate = %d, rendered delta = %d", i+1, got, want)
		}

		before = after
	}
}

func renderedNavOpfSize(meta archiveMeta) int {
	return len(renderNav(meta)) + len(renderNCX(meta)) + len(renderOPF(meta))
}
