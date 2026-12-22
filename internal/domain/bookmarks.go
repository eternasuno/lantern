package domain

import (
	"bytes"
	"fmt"
	"html"
	"strings"
)

func ExportBookmarks(pages []SavedPageBookmark) []byte {
	var out bytes.Buffer
	out.WriteString(`<!DOCTYPE NETSCAPE-Bookmark-file-1>
<META HTTP-EQUIV="Content-Type" CONTENT="text/html; charset=UTF-8">
<TITLE>Bookmarks</TITLE>
<H1>Lantern</H1>
<DL><p>
`)
	lineBreaks := strings.NewReplacer("\r", "&#13;", "\n", "&#10;")
	for _, page := range pages {
		toRead := 1
		if page.Read {
			toRead = 0
		}

		href := html.EscapeString(page.URL.RedactedString())
		title := lineBreaks.Replace(html.EscapeString(SanitizeErrorText(page.Title)))
		fmt.Fprintf(&out, `<DT><A HREF="%s" ADD_DATE="%d" TOREAD="%d">%s</A>`+"\n", href, page.SavedAt.Unix(), toRead, title)
	}

	out.WriteString("</DL><p>\n")

	return out.Bytes()
}
