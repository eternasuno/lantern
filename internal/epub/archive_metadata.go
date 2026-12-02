package epub

import (
	"bufio"
	"fmt"
	"io"
)

type chapterMeta struct {
	title              string
	section            string
	sectionNumber      int
	hasRemoteResources bool
}

type imageManifestItem struct {
	number    int
	fileName  string
	mediaType string
}

type stickyXMLWriter struct {
	bw  *bufio.Writer
	err error
}

func newStickyXMLWriter(w io.Writer) *stickyXMLWriter {
	return &stickyXMLWriter{bw: bufio.NewWriter(w)}
}

func (w *stickyXMLWriter) ok() bool {
	return w.err == nil
}

func (w *stickyXMLWriter) writeString(s string) {
	if w.err != nil {
		return
	}

	if _, err := w.bw.WriteString(s); err != nil {
		w.err = err
	}
}

func (w *stickyXMLWriter) writeRune(r rune) {
	if w.err != nil {
		return
	}

	if _, err := w.bw.WriteRune(r); err != nil {
		w.err = err
	}
}

func (w *stickyXMLWriter) printf(format string, args ...any) {
	if w.err != nil {
		return
	}

	if _, err := fmt.Fprintf(w.bw, format, args...); err != nil {
		w.err = err
	}
}

func (w *stickyXMLWriter) flush() error {
	if w.err != nil {
		return w.err
	}

	return w.bw.Flush()
}

func writeNav(w io.Writer, meta archiveMeta) error {
	sw := newStickyXMLWriter(w)
	sw.writeString(xmlDeclaration)
	sw.writeString("<!DOCTYPE html>\n")
	sw.writeString(meta.locale.htmlOpenTag())
	sw.writeString("<head>\n<meta charset=\"utf-8\"/>\n<title>")
	writeEscapedText(sw, meta.title)
	sw.writeString("</title>\n<link rel=\"stylesheet\" type=\"text/css\" href=\"styles.css\"/>\n</head>\n<body>\n")
	sw.writeString("<nav epub:type=\"toc\" id=\"toc\">\n<h1>" + meta.locale.toc + "</h1>\n<ol>\n")

	for i, ch := range meta.chapters {
		if !sw.ok() {
			break
		}

		startsSection := opensSection(meta.chapters, i)
		if startsSection && i > 0 {
			sw.writeString(navSectionClose)
		}

		writeNavChapter(sw, i, ch, startsSection)
	}

	if len(meta.chapters) > 0 {
		sw.writeString(navSectionClose)
	}

	sw.writeString("</ol>\n</nav>\n")
	writeNavLandmarks(sw, meta.locale)
	sw.writeString("</body>\n</html>\n")

	return sw.flush()
}

func writeNavChapter(sw *stickyXMLWriter, i int, ch chapterMeta, startsSection bool) {
	href := chapterHref(i)
	if startsSection {
		sw.printf("<li><a href=\"%s\">", href)
		writeEscapedText(sw, ch.section)
		sw.writeString("</a>\n<ol>\n")
	}

	sw.printf("<li id=\"%s\"><a href=\"%s\">%d. ", tocEntryID(i), href, ch.sectionNumber)
	writeEscapedText(sw, ch.title)
	sw.writeString("</a></li>\n")
}

func writeNavLandmarks(sw *stickyXMLWriter, locale bookLocale) {
	sw.writeString("<nav epub:type=\"landmarks\" id=\"landmarks\" hidden=\"\">\n<ol>\n")
	sw.writeString("<li><a epub:type=\"cover\" href=\"" + coverPageHref + "\">" + locale.cover + "</a></li>\n")
	sw.writeString("<li><a epub:type=\"toc\" href=\"" + navHref + "#toc\">" + locale.toc + "</a></li>\n")
	sw.writeString("<li><a epub:type=\"bodymatter\" href=\"" + chapterHref(0) + "\">" + locale.start + "</a></li>\n")
	sw.writeString("</ol>\n</nav>\n")
}

func writeNCX(w io.Writer, meta archiveMeta) error {
	sw := newStickyXMLWriter(w)
	sw.writeString(xmlDeclaration)
	sw.writeString("<ncx xmlns=\"http://www.daisy.org/z3986/2005/ncx/\" version=\"2005-1\">\n")
	sw.writeString("<head>\n<meta name=\"dtb:uid\" content=\"")
	writeEscapedAttr(sw, meta.identity.identifier)
	sw.writeString("\"/>\n<meta name=\"dtb:depth\" content=\"2\"/>\n")
	sw.writeString("<meta name=\"dtb:totalPageCount\" content=\"0\"/>\n")
	sw.writeString("<meta name=\"dtb:maxPageNumber\" content=\"0\"/>\n</head>\n")
	sw.writeString("<docTitle><text>")
	writeEscapedText(sw, meta.title)
	sw.writeString("</text></docTitle>\n<navMap>\n")

	for i, ch := range meta.chapters {
		if !sw.ok() {
			break
		}

		startsSection := opensSection(meta.chapters, i)
		if startsSection && i > 0 {
			sw.writeString(ncxNavPointClose)
		}

		writeNCXChapter(sw, i, ch, startsSection)
	}

	if len(meta.chapters) > 0 {
		sw.writeString(ncxNavPointClose)
	}

	sw.writeString("</navMap>\n</ncx>\n")

	return sw.flush()
}

func writeNCXChapter(sw *stickyXMLWriter, i int, ch chapterMeta, startsSection bool) {
	href := chapterHref(i)
	// A section shares its first chapter's target, so it shares that playOrder.
	if startsSection {
		sw.printf("<navPoint id=\"section-%04d\" playOrder=\"%d\">\n<navLabel><text>", i+1, i+1)
		writeEscapedText(sw, ch.section)
		sw.printf("</text></navLabel>\n<content src=\"%s\"/>\n", href)
	}

	sw.printf("<navPoint id=\"navPoint-%04d\" playOrder=\"%d\">\n<navLabel><text>%d. ", i+1, i+1, ch.sectionNumber)
	writeEscapedText(sw, ch.title)
	sw.printf("</text></navLabel>\n<content src=\"%s\"/>\n"+ncxNavPointClose, href)
}

func writeOPF(w io.Writer, meta archiveMeta) error {
	sw := newStickyXMLWriter(w)
	sw.writeString(xmlDeclaration)
	sw.writeString("<package xmlns=\"http://www.idpf.org/2007/opf\" version=\"3.0\" unique-identifier=\"book-id\">\n")
	sw.writeString("<metadata xmlns:dc=\"http://purl.org/dc/elements/1.1/\">\n")
	sw.writeString("<dc:identifier id=\"book-id\">")
	writeEscapedText(sw, meta.identity.identifier)
	sw.writeString("</dc:identifier>\n<dc:title>")
	writeEscapedText(sw, meta.title)
	sw.writeString("</dc:title>\n<dc:language>" + string(meta.locale.language) + "</dc:language>\n<dc:creator>")
	writeEscapedText(sw, bookCreator)
	sw.writeString("</dc:creator>\n<meta property=\"dcterms:modified\">" + meta.identity.modifiedAt.UTC().Format("2006-01-02T15:04:05Z") + "</meta>\n")
	sw.writeString("<meta name=\"cover\" content=\"cover-image\"/>\n")
	sw.writeString("</metadata>\n<manifest>\n")
	sw.writeString("<item id=\"nav\" href=\"" + navHref + "\" media-type=\"application/xhtml+xml\" properties=\"nav\"/>\n")
	sw.writeString("<item id=\"ncx\" href=\"toc.ncx\" media-type=\"application/x-dtbncx+xml\"/>\n")
	sw.writeString("<item id=\"css\" href=\"styles.css\" media-type=\"text/css\"/>\n")
	sw.writeString("<item id=\"cover-image\" href=\"images/" + coverImageFileName + "\" media-type=\"image/jpeg\" properties=\"cover-image\"/>\n")
	sw.writeString("<item id=\"cover\" href=\"" + coverPageHref + "\" media-type=\"application/xhtml+xml\"/>\n")

	writeOPFManifest(sw, meta)
	writeOPFSpine(sw, meta.chapters)
	sw.writeString("<guide>\n")
	sw.writeString("<reference type=\"cover\" title=\"" + meta.locale.cover + "\" href=\"" + coverPageHref + "\"/>\n")
	sw.writeString("<reference type=\"toc\" title=\"" + meta.locale.toc + "\" href=\"" + navHref + "\"/>\n")
	sw.writeString("<reference type=\"text\" title=\"" + meta.locale.start + "\" href=\"" + chapterHref(0) + "\"/>\n")
	sw.writeString("</guide>\n</package>\n")

	return sw.flush()
}

func writeOPFManifest(sw *stickyXMLWriter, meta archiveMeta) {
	for i, ch := range meta.chapters {
		if !sw.ok() {
			return
		}

		writeOPFChapterItem(sw, i, ch)
	}

	for _, img := range meta.images {
		if !sw.ok() {
			return
		}

		writeOPFImageItem(sw, img)
	}

	sw.writeString("</manifest>\n")
}

func writeOPFChapterItem(sw *stickyXMLWriter, i int, ch chapterMeta) {
	props := ""
	if ch.hasRemoteResources {
		props = remoteResourcesAttr
	}

	sw.printf("<item id=\"chapter-%04d\" href=\"%s\" media-type=\"application/xhtml+xml\"%s/>\n", i+1, chapterHref(i), props)
}

func writeOPFImageItem(sw *stickyXMLWriter, img imageManifestItem) {
	sw.printf("<item id=\"img-%04d\" href=\"images/%s\" media-type=\"%s\"/>\n", img.number, img.fileName, img.mediaType)
}

func writeOPFSpine(sw *stickyXMLWriter, chapters []chapterMeta) {
	sw.writeString("<spine toc=\"ncx\">\n<itemref idref=\"cover\"/>\n<itemref idref=\"nav\"/>\n")

	for i := range chapters {
		if !sw.ok() {
			return
		}

		writeOPFChapterRef(sw, i)
	}

	sw.writeString("</spine>\n")
}

func writeOPFChapterRef(sw *stickyXMLWriter, i int) {
	sw.printf("<itemref idref=\"chapter-%04d\"/>\n", i+1)
}

// opensSection reports whether chapter i starts a new TOC section; the packer
// keeps each section's chapters contiguous.
func opensSection(chapters []chapterMeta, i int) bool {
	return i == 0 || chapters[i-1].section != chapters[i].section
}

func chapterHref(index int) string {
	return fmt.Sprintf("%schapter-%04d.xhtml", chapterSourcePrefix, index+1)
}

func tocEntryID(index int) string {
	return fmt.Sprintf("toc-%04d", index+1)
}
