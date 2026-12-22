package httpserver

import (
	"net/http"
	"strings"
	"testing"
)

func TestBookmarkExport(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.seedSavedPage("https://example.com/article", false)
	recorder := h.authed(http.MethodGet, "/api/saved-pages/bookmarks", nil)
	requireStatus(t, recorder, http.StatusOK)

	for name, want := range map[string]string{
		"Content-Type":            "text/html; charset=utf-8",
		"Content-Disposition":     `attachment; filename="saved-pages.html"`,
		"Content-Security-Policy": "sandbox; default-src 'none'",
	} {
		if got := recorder.Header().Get(name); got != want {
			t.Fatalf("%s = %q, want %q", name, got, want)
		}
	}

	body := recorder.Body.String()
	if !strings.Contains(body, `<DT><A HREF="https://example.com/article" ADD_DATE="`) ||
		!strings.Contains(body, `TOREAD="1">Saved</A>`) || strings.Contains(body, "<p>saved</p>") {
		t.Fatalf("unexpected bookmark export: %s", body)
	}
}

func TestBookmarkExportEmptyLibrary(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	recorder := h.authed(http.MethodGet, "/api/saved-pages/bookmarks", nil)
	requireStatus(t, recorder, http.StatusOK)
	const want = `<!DOCTYPE NETSCAPE-Bookmark-file-1>
<META HTTP-EQUIV="Content-Type" CONTENT="text/html; charset=UTF-8">
<TITLE>Bookmarks</TITLE>
<H1>Lantern</H1>
<DL><p>
</DL><p>
`
	if got := recorder.Body.String(); got != want {
		t.Fatalf("empty bookmark export = %q", got)
	}
}

func TestBookmarkExportRequiresSession(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	requireAPIError(t, h.raw(http.MethodGet, "/api/saved-pages/bookmarks", nil), http.StatusUnauthorized, "Unauthorized")
}
