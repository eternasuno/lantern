package epub

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestBuildBooksRetriesTextOnlyForOversizedImage(t *testing.T) {
	t.Parallel()

	const maxBytes = 64 * 1024

	// Each 95x95 uncompressed PNG is ~36 KiB (<= 128 KiB, <= 1200x1600), so
	// both keep original size and together exceed maxBytes.
	fetcher := newFakeImageFetcher(map[string]fakeImage{
		"https://example.com/huge-1.png": {data: encodeTestPNG(t, 95, 95), mediaType: "image/png"},
		"https://example.com/huge-2.png": {data: encodeTestPNG(t, 95, 95), mediaType: "image/png"},
	})
	articles := []domain.KindleArticle{{
		ID:          "saved-1",
		IsSavedPage: true,
		SourceTitle: "稍后阅读",
		URL:         "https://example.com/posts/1",
		Title:       "大图文章",
		HTMLBody:    `<p>before</p><img src="https://example.com/huge-1.png"><img src="https://example.com/huge-2.png"><p>after</p>`,
	}}

	books, err := newTestBuilder(Config{ImageFetcher: fetcher, MaxEPUBBytes: maxBytes}).BuildBooks(context.Background(), "2026-03-15", articles)
	if err != nil {
		t.Fatalf("BuildBooks() error = %v", err)
	}

	if len(books) != 1 {
		t.Fatalf("BuildBooks() returned %d books, want 1", len(books))
	}

	book := books[0]
	if book.Title != "Lantern 2026-03-15" {
		t.Fatalf("Title = %q, want %q", book.Title, "Lantern 2026-03-15")
	}

	if book.Filename != "lantern-2026-03-15.epub" {
		t.Fatalf("Filename = %q, want %q", book.Filename, "lantern-2026-03-15.epub")
	}

	if len(book.Data) > maxBytes {
		t.Fatalf("text-only book is %d bytes, want at most %d", len(book.Data), maxBytes)
	}

	reader := openArchive(t, book.Data)
	for _, file := range reader.File {
		if strings.HasPrefix(file.Name, "OEBPS/images/img-") {
			t.Fatalf("text-only book still embeds %q", file.Name)
		}
	}

	chapter := string(entryBody(t, entryByName(t, reader, "OEBPS/chapters/chapter-0001.xhtml")))
	requireValidXML(t, "OEBPS/chapters/chapter-0001.xhtml", []byte(chapter))

	if strings.Contains(chapter, "<img") {
		t.Fatalf("text-only chapter still contains an img element:\n%s", chapter)
	}

	for _, want := range []string{"<p>before</p>", "<p>after</p>"} {
		if !strings.Contains(chapter, want) {
			t.Fatalf("text-only chapter missing %q:\n%s", want, chapter)
		}
	}

	if got := strings.Count(chapter, `href="../nav.xhtml#toc-0001"`); got != 2 {
		t.Fatalf("text-only chapter has %d TOC backlinks to toc-0001, want 2:\n%s", got, chapter)
	}

	nav := string(entryBody(t, entryByName(t, reader, "OEBPS/nav.xhtml")))
	if !strings.Contains(nav, `<li id="toc-0001"><a href="chapters/chapter-0001.xhtml">1. `) {
		t.Fatalf("text-only nav.xhtml should number the retried chapter 1:\n%s", nav)
	}

	ncx := string(entryBody(t, entryByName(t, reader, "OEBPS/toc.ncx")))
	if !strings.Contains(ncx, "<navPoint id=\"navPoint-0001\" playOrder=\"1\">\n<navLabel><text>1. ") {
		t.Fatalf("text-only toc.ncx should number the retried chapter 1:\n%s", ncx)
	}

	opf := string(entryBody(t, entryByName(t, reader, "OEBPS/content.opf")))
	if strings.Contains(opf, `id="img-`) {
		t.Fatalf("text-only content.opf still lists images:\n%s", opf)
	}
}

func TestBuildBooksFetchesFailedImageOnceAcrossSplits(t *testing.T) {
	t.Parallel()

	const (
		articleBytes = 100 * 1024
		maxBytes     = 200 * 1024
		failingURL   = "https://example.com/missing.png"
		okURL        = "https://example.com/ok.png"
	)

	fetcher := newFakeImageFetcher(map[string]fakeImage{
		okURL: {data: encodeTestPNG(t, 16, 16), mediaType: "image/png"},
	})

	articles := make([]domain.KindleArticle, 4)
	for i := range articles {
		htmlBody := "<p>" + randomText(t, articleBytes) + "</p>"
		if i == 0 || i == 2 {
			htmlBody += `<img src="` + failingURL + `">`
		}

		if i == 1 {
			htmlBody += `<img src="` + okURL + `">`
		}

		articles[i] = domain.KindleArticle{
			ID:       fmt.Sprintf("article-%d", i+1),
			URL:      fmt.Sprintf("https://example.com/posts/%d", i+1),
			Title:    fmt.Sprintf("第%d篇", i+1),
			HTMLBody: htmlBody,
		}
	}

	books, err := newTestBuilder(Config{ImageFetcher: fetcher, MaxEPUBBytes: maxBytes}).BuildBooks(context.Background(), "2026-03-15", articles)
	if err != nil {
		t.Fatalf("BuildBooks() error = %v", err)
	}

	if len(books) != 2 {
		t.Fatalf("BuildBooks() returned %d books, want 2", len(books))
	}

	if calls := fetcher.callCount(failingURL); calls != 1 {
		t.Fatalf("%s fetched %d times, want 1", failingURL, calls)
	}

	if calls := fetcher.callCount(okURL); calls != 1 {
		t.Fatalf("%s fetched %d times, want 1", okURL, calls)
	}

	for i, book := range books {
		if len(book.Data) > maxBytes {
			t.Fatalf("books[%d] is %d bytes, want at most %d", i, len(book.Data), maxBytes)
		}
	}
}

func TestBuildBooksRejectsOversizedSingleImageInFirstDraft(t *testing.T) {
	t.Parallel()

	const (
		maxBytes = 32 * 1024
		bigURL   = "https://example.com/huge.png"
	)

	bigImage := encodeTestPNG(t, 140, 140)
	fetcher := newFakeImageFetcher(map[string]fakeImage{
		bigURL: {data: bigImage, mediaType: "image/png"},
	})

	articles := []domain.KindleArticle{
		{
			ID:       "article-1",
			URL:      "https://example.com/posts/1",
			Title:    "第一篇",
			HTMLBody: `<p>正文</p><img src="` + bigURL + `">`,
		},
	}

	books, err := newTestBuilder(Config{ImageFetcher: fetcher, MaxEPUBBytes: maxBytes}).BuildBooks(context.Background(), "2026-03-15", articles)
	if err != nil {
		t.Fatalf("BuildBooks() error = %v", err)
	}

	if len(books) != 1 {
		t.Fatalf("got %d books, want 1", len(books))
	}

	if calls := fetcher.callCount(bigURL); calls != 1 {
		t.Fatalf("bigURL fetched %d times, want 1", calls)
	}

	reader := openArchive(t, books[0].Data)
	chapter := string(entryBody(t, entryByName(t, reader, "OEBPS/chapters/chapter-0001.xhtml")))
	if strings.Contains(chapter, "<img") {
		t.Fatalf("expected oversized image to be stripped in first draft, got:\n%s", chapter)
	}
}
