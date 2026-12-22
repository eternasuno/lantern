package epub

import (
	"bytes"
	"fmt"
)

type chapterMeta struct {
	title              string
	sectionID          string
	section            string
	sectionNumber      int
	hasRemoteResources bool
}

type imageManifestItem struct {
	number    int
	fileName  string
	mediaType string
}

func renderNav(meta archiveMeta) []byte {
	var out bytes.Buffer
	out.WriteString(xmlDeclaration)
	out.WriteString("<!DOCTYPE html>\n")
	out.WriteString(meta.locale.htmlOpenTag())
	out.WriteString("<head>\n<meta charset=\"utf-8\"/>\n<title>")
	writeEscapedText(&out, meta.title)
	out.WriteString("</title>\n<link rel=\"stylesheet\" type=\"text/css\" href=\"styles.css\"/>\n</head>\n<body>\n")
	out.WriteString("<nav epub:type=\"toc\" id=\"toc\">\n<h1>" + meta.locale.toc + "</h1>\n<ol>\n")

	for i, ch := range meta.chapters {
		if ch.sectionNumber == 1 && i > 0 {
			out.WriteString(navSectionClose)
		}

		writeNavChapter(&out, i, ch)
	}

	if len(meta.chapters) > 0 {
		out.WriteString(navSectionClose)
	}

	out.WriteString("</ol>\n</nav>\n")
	writeNavLandmarks(&out, meta.locale)
	out.WriteString("</body>\n</html>\n")

	return out.Bytes()
}

func writeNavChapter(out *bytes.Buffer, i int, ch chapterMeta) {
	href := chapterHref(i)
	if ch.sectionNumber == 1 {
		fmt.Fprintf(out, "<li><a href=\"%s\">", href)
		writeEscapedText(out, ch.section)
		out.WriteString("</a>\n<ol>\n")
	}

	fmt.Fprintf(out, "<li id=\"%s\"><a href=\"%s\">%d. ", tocEntryID(i), href, ch.sectionNumber)
	writeEscapedText(out, ch.title)
	out.WriteString("</a></li>\n")
}

func writeNavLandmarks(out *bytes.Buffer, locale bookLocale) {
	out.WriteString("<nav epub:type=\"landmarks\" id=\"landmarks\" hidden=\"\">\n<ol>\n")
	out.WriteString("<li><a epub:type=\"cover\" href=\"" + coverPageHref + "\">" + locale.cover + "</a></li>\n")
	out.WriteString("<li><a epub:type=\"toc\" href=\"" + navHref + "#toc\">" + locale.toc + "</a></li>\n")
	out.WriteString("<li><a epub:type=\"bodymatter\" href=\"" + chapterHref(0) + "\">" + locale.start + "</a></li>\n")
	out.WriteString("</ol>\n</nav>\n")
}

func renderNCX(meta archiveMeta) []byte {
	var out bytes.Buffer
	out.WriteString(xmlDeclaration)
	out.WriteString("<ncx xmlns=\"http://www.daisy.org/z3986/2005/ncx/\" version=\"2005-1\">\n")
	out.WriteString("<head>\n<meta name=\"dtb:uid\" content=\"")
	writeEscapedAttr(&out, meta.identity.identifier)
	out.WriteString("\"/>\n<meta name=\"dtb:depth\" content=\"2\"/>\n")
	out.WriteString("<meta name=\"dtb:totalPageCount\" content=\"0\"/>\n")
	out.WriteString("<meta name=\"dtb:maxPageNumber\" content=\"0\"/>\n</head>\n")
	out.WriteString("<docTitle><text>")
	writeEscapedText(&out, meta.title)
	out.WriteString("</text></docTitle>\n<navMap>\n")

	for i, ch := range meta.chapters {
		if ch.sectionNumber == 1 && i > 0 {
			out.WriteString(ncxNavPointClose)
		}

		writeNCXChapter(&out, i, ch)
	}

	if len(meta.chapters) > 0 {
		out.WriteString(ncxNavPointClose)
	}

	out.WriteString("</navMap>\n</ncx>\n")

	return out.Bytes()
}

func writeNCXChapter(out *bytes.Buffer, i int, ch chapterMeta) {
	href := chapterHref(i)
	// A section shares its first chapter's target, so it shares that playOrder.
	if ch.sectionNumber == 1 {
		fmt.Fprintf(out, "<navPoint id=\"section-%04d\" playOrder=\"%d\">\n<navLabel><text>", i+1, i+1)
		writeEscapedText(out, ch.section)
		fmt.Fprintf(out, "</text></navLabel>\n<content src=\"%s\"/>\n", href)
	}

	fmt.Fprintf(out, "<navPoint id=\"navPoint-%04d\" playOrder=\"%d\">\n<navLabel><text>%d. ", i+1, i+1, ch.sectionNumber)
	writeEscapedText(out, ch.title)
	fmt.Fprintf(out, "</text></navLabel>\n<content src=\"%s\"/>\n"+ncxNavPointClose, href)
}

func renderOPF(meta archiveMeta) []byte {
	var out bytes.Buffer
	out.WriteString(xmlDeclaration)
	out.WriteString("<package xmlns=\"http://www.idpf.org/2007/opf\" version=\"3.0\" unique-identifier=\"book-id\">\n")
	out.WriteString("<metadata xmlns:dc=\"http://purl.org/dc/elements/1.1/\">\n")
	out.WriteString("<dc:identifier id=\"book-id\">")
	writeEscapedText(&out, meta.identity.identifier)
	out.WriteString("</dc:identifier>\n<dc:title>")
	writeEscapedText(&out, meta.title)
	out.WriteString("</dc:title>\n<dc:language>" + string(meta.locale.language) + "</dc:language>\n<dc:creator>")
	writeEscapedText(&out, bookCreator)
	out.WriteString("</dc:creator>\n<meta property=\"dcterms:modified\">" + meta.identity.modifiedAt.Format("2006-01-02T15:04:05Z") + "</meta>\n")
	out.WriteString("<meta name=\"cover\" content=\"cover-image\"/>\n")
	out.WriteString("</metadata>\n<manifest>\n")
	out.WriteString("<item id=\"nav\" href=\"" + navHref + "\" media-type=\"application/xhtml+xml\" properties=\"nav\"/>\n")
	out.WriteString("<item id=\"ncx\" href=\"toc.ncx\" media-type=\"application/x-dtbncx+xml\"/>\n")
	out.WriteString("<item id=\"css\" href=\"styles.css\" media-type=\"text/css\"/>\n")
	out.WriteString("<item id=\"cover-image\" href=\"images/" + coverImageFileName + "\" media-type=\"image/jpeg\" properties=\"cover-image\"/>\n")
	out.WriteString("<item id=\"cover\" href=\"" + coverPageHref + "\" media-type=\"application/xhtml+xml\"/>\n")

	writeOPFManifest(&out, meta)
	writeOPFSpine(&out, len(meta.chapters))
	out.WriteString("<guide>\n")
	out.WriteString("<reference type=\"cover\" title=\"" + meta.locale.cover + "\" href=\"" + coverPageHref + "\"/>\n")
	out.WriteString("<reference type=\"toc\" title=\"" + meta.locale.toc + "\" href=\"" + navHref + "\"/>\n")
	out.WriteString("<reference type=\"text\" title=\"" + meta.locale.start + "\" href=\"" + chapterHref(0) + "\"/>\n")
	out.WriteString("</guide>\n</package>\n")

	return out.Bytes()
}

func writeOPFManifest(out *bytes.Buffer, meta archiveMeta) {
	for i, ch := range meta.chapters {
		writeOPFChapterItem(out, i, ch.hasRemoteResources)
	}

	for _, img := range meta.images {
		writeOPFImageItem(out, img)
	}

	out.WriteString("</manifest>\n")
}

func writeOPFChapterItem(out *bytes.Buffer, i int, hasRemoteResources bool) {
	props := ""
	if hasRemoteResources {
		props = remoteResourcesAttr
	}

	fmt.Fprintf(out, "<item id=\"chapter-%04d\" href=\"%s\" media-type=\"application/xhtml+xml\"%s/>\n", i+1, chapterHref(i), props)
}

func writeOPFImageItem(out *bytes.Buffer, img imageManifestItem) {
	fmt.Fprintf(out, "<item id=\"img-%04d\" href=\"images/%s\" media-type=\"%s\"/>\n", img.number, img.fileName, img.mediaType)
}

func writeOPFSpine(out *bytes.Buffer, chapterCount int) {
	out.WriteString("<spine toc=\"ncx\">\n<itemref idref=\"cover\"/>\n<itemref idref=\"nav\"/>\n")

	for i := range chapterCount {
		writeOPFChapterRef(out, i)
	}

	out.WriteString("</spine>\n")
}

func writeOPFChapterRef(out *bytes.Buffer, i int) {
	fmt.Fprintf(out, "<itemref idref=\"chapter-%04d\"/>\n", i+1)
}

func chapterHref(index int) string {
	return fmt.Sprintf("%schapter-%04d.xhtml", chapterSourcePrefix, index+1)
}

func tocEntryID(index int) string {
	return fmt.Sprintf("toc-%04d", index+1)
}
