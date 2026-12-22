package epub

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"github.com/eternasuno/lantern/internal/domain"
	"image/jpeg"
	"path"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestNewBuilderDefaultsToEmbeddedCover(t *testing.T) {
	t.Parallel()

	builder := NewBuilder(Config{Now: fixedEPUBTime})
	if !bytes.Equal(builder.coverImage, coverJPEG) {
		t.Fatal("NewBuilder() cover image is not the embedded cover")
	}

	cfg, err := jpeg.DecodeConfig(bytes.NewReader(coverJPEG))
	if err != nil {
		t.Fatalf("embedded cover is not a JPEG: %v", err)
	}

	if cfg.Width != 1200 || cfg.Height != 1600 {
		t.Fatalf("embedded cover is %dx%d, want 1200x1600", cfg.Width, cfg.Height)
	}
}

func TestBuildBooksAddsCoverAndReadableTOC(t *testing.T) {
	t.Parallel()

	books, err := newTestBuilder(testConfig{}).BuildBooks(context.Background(), "2026-03-15", []domain.KindleArticle{
		{ID: "saved-1", IsSavedPage: true, Section: "Read Later", Title: "第一篇", HTMLBody: "<p>one</p>"},
	})
	if err != nil {
		t.Fatalf("BuildBooks() error = %v", err)
	}

	reader := openArchive(t, books[0].Data)

	cover := entryByName(t, reader, "OEBPS/images/cover.jpg")
	if cover.Method != zip.Store {
		t.Fatalf("cover.jpg method = %d, want %d", cover.Method, zip.Store)
	}

	if !bytes.Equal(entryBody(t, cover), testCoverImage) {
		t.Fatal("cover.jpg body differs from the configured cover image")
	}

	coverPage := entryBody(t, entryByName(t, reader, "OEBPS/cover.xhtml"))
	requireValidXML(t, "OEBPS/cover.xhtml", coverPage)
	if !strings.Contains(string(coverPage), `<img src="images/cover.jpg" alt="Lantern"/>`) {
		t.Fatalf("cover.xhtml missing cover image:\n%s", coverPage)
	}

	opf := string(entryBody(t, entryByName(t, reader, "OEBPS/content.opf")))
	wantOPF := []string{
		`<meta name="cover" content="cover-image"/>`,
		`<item id="cover-image" href="images/cover.jpg" media-type="image/jpeg" properties="cover-image"/>`,
		`<spine toc="ncx">` + "\n" + `<itemref idref="cover"/>` + "\n" + `<itemref idref="nav"/>` + "\n" + `<itemref idref="chapter-0001"/>`,
		`<reference type="text" title="正文" href="chapters/chapter-0001.xhtml"/>`,
	}
	for _, want := range wantOPF {
		if !strings.Contains(opf, want) {
			t.Fatalf("content.opf missing %q:\n%s", want, opf)
		}
	}

	nav := string(entryBody(t, entryByName(t, reader, "OEBPS/nav.xhtml")))
	if !strings.Contains(nav, `<nav epub:type="landmarks" id="landmarks" hidden="">`) {
		t.Fatalf("nav.xhtml missing landmarks:\n%s", nav)
	}
}

func TestBuildBooksGroupsChaptersIntoSections(t *testing.T) {
	t.Parallel()

	articles := []domain.KindleArticle{
		{ID: "saved-1", IsSavedPage: true, Section: "Read Later", Title: "稍后一", HTMLBody: "<p>a</p>"},
		{ID: "item-1", SectionID: "folder", Section: "Tech & <News>", Title: "目录一", HTMLBody: "<p>b</p>"},
		{ID: "item-2", SectionID: "folder", Section: "Tech & <News>", Title: "目录二", HTMLBody: "<p>c</p>"},
		{ID: "item-3", SectionID: "feed", Section: "Tech & <News>", Title: "订阅一", HTMLBody: "<p>d</p>"},
	}

	books, err := newTestBuilder(testConfig{}).BuildBooks(context.Background(), "2026-03-15", articles)
	if err != nil {
		t.Fatalf("BuildBooks() error = %v", err)
	}

	reader := openArchive(t, books[0].Data)
	navBytes := entryBody(t, entryByName(t, reader, "OEBPS/nav.xhtml"))
	requireValidXML(t, "OEBPS/nav.xhtml", navBytes)

	wantNav := `<ol>
<li><a href="chapters/chapter-0001.xhtml">Read Later</a>
<ol>
<li id="toc-0001"><a href="chapters/chapter-0001.xhtml">1. 稍后一</a></li>
</ol></li>
<li><a href="chapters/chapter-0002.xhtml">Tech &amp; &lt;News&gt;</a>
<ol>
<li id="toc-0002"><a href="chapters/chapter-0002.xhtml">1. 目录一</a></li>
<li id="toc-0003"><a href="chapters/chapter-0003.xhtml">2. 目录二</a></li>
</ol></li>
<li><a href="chapters/chapter-0004.xhtml">Tech &amp; &lt;News&gt;</a>
<ol>
<li id="toc-0004"><a href="chapters/chapter-0004.xhtml">1. 订阅一</a></li>
</ol></li>
</ol>`
	if !strings.Contains(string(navBytes), wantNav) {
		t.Fatalf("nav.xhtml sections = \n%s\nwant to contain\n%s", navBytes, wantNav)
	}

	ncxBytes := entryBody(t, entryByName(t, reader, "OEBPS/toc.ncx"))
	requireValidXML(t, "OEBPS/toc.ncx", ncxBytes)

	ncx := string(ncxBytes)
	wantNCX := `<navPoint id="section-0001" playOrder="1">
<navLabel><text>Read Later</text></navLabel>
<content src="chapters/chapter-0001.xhtml"/>
<navPoint id="navPoint-0001" playOrder="1">
<navLabel><text>1. 稍后一</text></navLabel>
<content src="chapters/chapter-0001.xhtml"/>
</navPoint>
</navPoint>
<navPoint id="section-0002" playOrder="2">
<navLabel><text>Tech &amp; &lt;News&gt;</text></navLabel>
<content src="chapters/chapter-0002.xhtml"/>
<navPoint id="navPoint-0002" playOrder="2">
<navLabel><text>1. 目录一</text></navLabel>
<content src="chapters/chapter-0002.xhtml"/>
</navPoint>
<navPoint id="navPoint-0003" playOrder="3">
<navLabel><text>2. 目录二</text></navLabel>
<content src="chapters/chapter-0003.xhtml"/>
</navPoint>
</navPoint>
<navPoint id="section-0004" playOrder="4">
<navLabel><text>Tech &amp; &lt;News&gt;</text></navLabel>
<content src="chapters/chapter-0004.xhtml"/>
<navPoint id="navPoint-0004" playOrder="4">
<navLabel><text>1. 订阅一</text></navLabel>
<content src="chapters/chapter-0004.xhtml"/>
</navPoint>
</navPoint>
`
	if !strings.Contains(ncx, wantNCX) || !strings.Contains(ncx, `<meta name="dtb:depth" content="2"/>`) {
		t.Fatalf("toc.ncx sections = \n%s\nwant to contain\n%s", ncx, wantNCX)
	}

	if got := strings.Count(ncx, `<navPoint id="section-`); got != 3 {
		t.Fatalf("toc.ncx section count = %d, want 3", got)
	}
}

func TestBuildBooksRepeatsSplitSectionInNextBook(t *testing.T) {
	t.Parallel()

	const (
		articleBytes = 100 * 1024
		maxBytes     = 200 * 1024
	)

	articles := make([]domain.KindleArticle, 3)
	for i := range articles {
		articles[i] = domain.KindleArticle{
			ID:        fmt.Sprintf("item-%d", i+1),
			SectionID: "tech",
			Section:   "Tech",
			Title:     fmt.Sprintf("文章%d", i+1),
			HTMLBody:  "<p>" + randomText(t, articleBytes) + "</p>",
		}
	}

	books, err := newTestBuilder(testConfig{MaxEPUBBytes: maxBytes}).BuildBooks(context.Background(), "2026-03-15", articles)
	if err != nil {
		t.Fatalf("BuildBooks() error = %v", err)
	}

	if len(books) != 2 {
		t.Fatalf("BuildBooks() returned %d books, want 2", len(books))
	}

	for i, book := range books {
		reader := openArchive(t, book.Data)
		nav := string(entryBody(t, entryByName(t, reader, "OEBPS/nav.xhtml")))
		want := `<li><a href="chapters/chapter-0001.xhtml">Tech</a>`
		if strings.Count(nav, want) != 1 || strings.Count(nav, ">Tech</a>") != 1 {
			t.Fatalf("books[%d] nav.xhtml should open section Tech once:\n%s", i, nav)
		}

		if !strings.Contains(nav, `<li id="toc-0001"><a href="chapters/chapter-0001.xhtml">1. `) {
			t.Fatalf("books[%d] nav.xhtml should start article numbering at 1:\n%s", i, nav)
		}

		ncx := string(entryBody(t, entryByName(t, reader, "OEBPS/toc.ncx")))
		if !strings.Contains(ncx, "<navPoint id=\"navPoint-0001\" playOrder=\"1\">\n<navLabel><text>1. ") {
			t.Fatalf("books[%d] toc.ncx should start article numbering at 1:\n%s", i, ncx)
		}
	}
}

func TestBuildBooksChapterTOCBacklinksRoundTrip(t *testing.T) {
	t.Parallel()

	articles := []domain.KindleArticle{
		{ID: "a-1", SectionID: "a", Section: "A", Title: "One", HTMLBody: "<p>" + randomText(t, 100*1024) + "</p>"},
		{ID: "a-2", SectionID: "a", Section: "A", Title: "Two", HTMLBody: "<p>" + randomText(t, 100*1024) + "</p>"},
		{ID: "a-3", SectionID: "b", Section: "B", Title: "Three", HTMLBody: "<p>" + randomText(t, 100*1024) + "</p>"},
	}

	for _, tc := range []struct {
		name     string
		maxBytes int
		books    int
	}{
		{name: "single", books: 1},
		{name: "split", maxBytes: 200 * 1024, books: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			books, err := newTestBuilder(testConfig{MaxEPUBBytes: tc.maxBytes}).BuildBooks(t.Context(), "", articles)
			if err != nil {
				t.Fatalf("BuildBooks() error = %v", err)
			}

			if len(books) != tc.books {
				t.Fatalf("BuildBooks() returned %d books, want %d", len(books), tc.books)
			}

			chapterCount := 0
			for i, book := range books {
				t.Run(fmt.Sprintf("book-%d", i+1), func(t *testing.T) {
					chapterCount += requireChapterTOCBacklinks(t, openArchive(t, book.Data))
				})
			}

			if chapterCount != len(articles) {
				t.Fatalf("checked %d chapters, want %d", chapterCount, len(articles))
			}
		})
	}
}

func requireChapterTOCBacklinks(t *testing.T, reader *zip.Reader) int {
	t.Helper()

	const navName = "OEBPS/nav.xhtml"
	entries := make(map[string][]*html.Node)
	nav := parseXHTML(t, entryByName(t, reader, navName))
	for node := range nav.Descendants() {
		if id := nodeAttr(node, "id"); node.Data == "li" && id != "" {
			entries[id] = append(entries[id], node)
		}
	}

	chapterCount := 0
	for _, file := range reader.File {
		if !strings.HasPrefix(file.Name, "OEBPS/chapters/chapter-") || !strings.HasSuffix(file.Name, ".xhtml") {
			continue
		}

		chapterCount++
		chapter := parseXHTML(t, file)
		for _, class := range []string{"article-meta", "article-nav"} {
			link := requireChapterTOCLink(t, chapter, file.Name, class)
			target, fragment, ok := strings.Cut(link, "#")
			if !ok || path.Join(path.Dir(file.Name), target) != navName || len(entries[fragment]) != 1 {
				t.Fatalf("%s %s link %q resolves to %d matching TOC entries", file.Name, class, link, len(entries[fragment]))
			}

			entryLink := entries[fragment][0].FirstChild
			if entryLink == nil || entryLink.Data != "a" || path.Join(path.Dir(navName), nodeAttr(entryLink, "href")) != file.Name {
				t.Fatalf("%s %s link %q does not lead back to the chapter", file.Name, class, link)
			}
		}
	}

	return chapterCount
}

func parseXHTML(t *testing.T, file *zip.File) *html.Node {
	t.Helper()

	doc, err := html.Parse(bytes.NewReader(entryBody(t, file)))
	if err != nil {
		t.Fatalf("parse %s: %v", file.Name, err)
	}

	return doc
}

func requireChapterTOCLink(t *testing.T, chapter *html.Node, name string, class string) string {
	t.Helper()

	for node := range chapter.Descendants() {
		if node.Data != "p" || nodeAttr(node, "class") != class {
			continue
		}

		link := node.FirstChild
		if class == "article-meta" {
			link = node.LastChild
		}

		if link == nil || link.Type != html.ElementNode || link.Data != "a" {
			t.Fatalf("%s %s missing its TOC anchor at the expected position", name, class)
		}

		if class == "article-nav" && link.NextSibling != nil {
			t.Fatalf("%s %s should contain only its TOC link for an article without a URL", name, class)
		}

		return nodeAttr(link, "href")
	}

	t.Fatalf("%s missing %s", name, class)

	return ""
}

func TestPackerWritesFixedTextInPrimaryLanguage(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		language     domain.KindleLanguage
		wantTOC      string
		wantOriginal string
		wantText     []string
	}{
		{language: domain.KindleLanguageChinese, wantTOC: "目录", wantOriginal: "原文链接", wantText: []string{"<h1>目录</h1>", ">无标题<", `title="正文"`}},
		{language: domain.KindleLanguageEnglish, wantTOC: "Contents", wantOriginal: "Original article", wantText: []string{"<h1>Contents</h1>", ">Untitled<", `title="Start"`}},
		{language: domain.KindleLanguageJapanese, wantTOC: "目次", wantOriginal: "元の記事", wantText: []string{"<h1>目次</h1>", ">無題<", `title="本文"`}},
	}

	for _, tc := range testCases {
		t.Run(string(tc.language), func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			raw, err := newTestBuilder(testConfig{}).NewPacker(ctx, "", tc.language)
			if err != nil {
				t.Fatalf("NewPacker() error = %v", err)
			}
			defer func() { _ = raw.Close() }()

			if err := raw.AddArticle(ctx, domain.KindleArticle{ID: "a-1", SectionID: "s", Section: "S", URL: "https://example.com/a", HTMLBody: "<p>x</p>"}); err != nil {
				t.Fatalf("AddArticle() error = %v", err)
			}

			if _, err := raw.Finish(ctx); err != nil {
				t.Fatalf("Finish() error = %v", err)
			}

			book, err := raw.ReadBook(ctx, 0)
			if err != nil {
				t.Fatalf("ReadBook() error = %v", err)
			}

			reader := openArchive(t, book.Data)
			var all strings.Builder
			wantLang := `xml:lang="` + string(tc.language) + `" lang="` + string(tc.language) + `"`
			for _, name := range []string{"OEBPS/cover.xhtml", "OEBPS/nav.xhtml", "OEBPS/chapters/chapter-0001.xhtml"} {
				body := string(entryBody(t, entryByName(t, reader, name)))
				if !strings.Contains(body, wantLang) {
					t.Fatalf("%s missing %s:\n%s", name, wantLang, body)
				}

				all.WriteString(body)
			}

			opf := string(entryBody(t, entryByName(t, reader, "OEBPS/content.opf")))
			all.WriteString(opf)
			if !strings.Contains(opf, "<dc:language>"+string(tc.language)+"</dc:language>") {
				t.Fatalf("content.opf has wrong language:\n%s", opf)
			}

			chapter := string(entryBody(t, entryByName(t, reader, "OEBPS/chapters/chapter-0001.xhtml")))
			backlink := `<a href="../nav.xhtml#toc-0001">` + tc.wantTOC + `</a>`
			wantMeta := `<p class="article-meta">` + backlink + `</p>`
			originalLink := `<a href="https://example.com/a">` + tc.wantOriginal + `</a>`
			wantFooter := `<p class="article-nav">` + backlink + ` · ` + originalLink + `</p>`
			if !strings.Contains(chapter, wantMeta) || !strings.Contains(chapter, wantFooter) {
				t.Fatalf("chapter missing %q in its metadata line or footer:\n%s", backlink, chapter)
			}

			for _, want := range tc.wantText {
				if !strings.Contains(all.String(), want) {
					t.Fatalf("book missing fixed text %q", want)
				}
			}
		})
	}
}

func TestNewPackerRejectsUnsupportedLanguage(t *testing.T) {
	t.Parallel()

	if _, err := newTestBuilder(testConfig{}).NewPacker(context.Background(), "", "fr"); err == nil {
		t.Fatal("NewPacker(fr) error = nil, want unsupported language error")
	}
}
