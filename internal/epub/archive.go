package epub

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"

	"github.com/eternasuno/reader/internal/domain"
)

const (
	epubMimetype        = "application/epub+zip"
	bookCreator         = "Lantern"
	chapterSourcePrefix = "chapters/"
	coverImageFileName  = "cover.jpg"
	coverPageHref       = "cover.xhtml"
	navHref             = "nav.xhtml"
	navSectionClose     = "</ol></li>\n"
	ncxNavPointClose    = "</navPoint>\n"
	oebpsPrefix         = "OEBPS/"
	imagesPrefix        = "OEBPS/images/"
	xmlDeclaration      = "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n"
	containerXML        = `<?xml version="1.0" encoding="utf-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
<rootfiles>
<rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
</rootfiles>
</container>
`
	stylesCSS = `body {
  font-family: serif;
  line-height: 1.6;
  margin: 1.5em;
}

h1 {
  font-size: 1.5em;
  line-height: 1.3;
  margin: 0 0 0.5em;
}

h2 {
  font-size: 1.25em;
  margin: 1.2em 0 0.5em;
}

p {
  margin: 0 0 0.8em;
}

pre {
  overflow-x: auto;
  white-space: pre-wrap;
  overflow-wrap: break-word;
}

code {
  font-family: monospace;
  font-size: 0.9em;
}

blockquote {
  border-left: 3px solid #cccccc;
  color: #555555;
  margin: 1em 0;
  padding: 0 1em;
}

img {
  max-width: 100%;
  height: auto;
}

.article-meta {
  color: #666666;
  font-size: 0.85em;
  margin-bottom: 1.5em;
}

.article-nav {
  margin-top: 2em;
  font-size: 0.85em;
}

body.cover {
  margin: 0;
  padding: 0;
  text-align: center;
}

body.cover img {
  max-width: 100%;
  max-height: 100%;
}

#toc ol {
  list-style-type: none;
  margin: 0;
  padding-left: 0;
}

#toc ol ol {
  padding-left: 1.5em;
}

#toc > ol > li {
  margin-top: 0.8em;
}

#toc > ol > li > a {
  font-weight: bold;
}

#landmarks {
  display: none;
}
`
	deflateStoredBlockStride = 65535
	deflateBlockHeaderBytes  = 5
	deflateFixedStreamSlack  = 256
	zipLocalFileHeaderLen    = 30
	zipCentralDirHeaderLen   = 46
	zip64EOCDOverheadLen     = 76
	zipMaxNonZip64Entries    = 65535
	zipStaticEntryCount      = 8
	maxMeasurementMargin     = 8 << 10
	minMeasurementMargin     = 1 << 10
	zipDeflateReaderVersion  = 20
	remoteResourcesAttr      = " properties=\"remote-resources\""
)

var (
	errArchiveTooLarge = errors.New("epub archive exceeds max bytes")
	zeroCopyBuf        [32 << 10]byte

	//go:embed cover.jpg
	coverJPEG []byte
)

type spooledEntry struct {
	name             string
	method           uint16
	crc32            uint32
	compressedSize   uint64
	uncompressedSize uint64
	offset           int64
}

type compressedEntry struct {
	spooled spooledEntry
	data    []byte
}

type bookIdentity struct {
	identifier string
	modifiedAt time.Time
}

func newBookIdentity(now time.Time) bookIdentity {
	return bookIdentity{
		identifier: "urn:uuid:" + uuid.NewString(),
		modifiedAt: now.UTC(),
	}
}

type archiveMeta struct {
	title      string
	locale     bookLocale
	identity   bookIdentity
	coverImage []byte
	chapters   []chapterMeta
	images     []imageManifestItem
}

type limitCountWriter struct {
	limit int64
	count int64
	w     io.Writer
}

func (l *limitCountWriter) Write(p []byte) (int, error) {
	next := l.count + int64(len(p))
	if next > l.limit {
		l.count = next

		return 0, errArchiveTooLarge
	}

	if l.w != nil {
		n, err := l.w.Write(p)
		l.count += int64(n)

		return n, err
	}

	l.count = next

	return len(p), nil
}

func compressDeflateBoundedWith(fw *flate.Writer, name string, raw []byte, maxBytes int64) (compressedEntry, error) {
	var buf bytes.Buffer
	lw := &limitCountWriter{limit: maxBytes, w: &buf}
	fw.Reset(lw)

	if _, err := fw.Write(raw); err != nil {
		_ = fw.Close()

		return compressedEntry{}, err
	}

	if err := fw.Close(); err != nil {
		return compressedEntry{}, err
	}

	compressed := buf.Bytes()

	return compressedEntry{
		spooled: spooledEntry{
			name:             name,
			method:           zip.Deflate,
			crc32:            crc32.ChecksumIEEE(raw),
			compressedSize:   uint64(len(compressed)),
			uncompressedSize: uint64(len(raw)),
		},
		data: compressed,
	}, nil
}

func writeFinalArchive(
	ctx context.Context,
	meta archiveMeta,
	spoolPath string,
	entries []spooledEntry,
	maxBytes int64,
) ([]byte, error) {
	var buf bytes.Buffer
	lw := &limitCountWriter{limit: maxBytes, w: &buf}
	writer := zip.NewWriter(lw)

	if err := writeStaticAndNavEntries(ctx, writer, meta); err != nil {
		return nil, err
	}

	if err := copySpooledEntries(ctx, writer, spoolPath, entries); err != nil {
		return nil, err
	}

	if err := writeStreamedZipEntry(writer, "OEBPS/content.opf", zip.Deflate, func(w io.Writer) error {
		return writeOPF(w, meta)
	}); err != nil {
		return nil, err
	}

	if err := writer.Close(); err != nil {
		return nil, wrapArchiveWriteError(err)
	}

	return buf.Bytes(), nil
}

func writeStaticAndNavEntries(ctx context.Context, writer *zip.Writer, meta archiveMeta) error {
	staticEntries := []struct {
		name    string
		method  uint16
		body    []byte
		writeFn func(io.Writer) error
	}{
		{name: "mimetype", method: zip.Store, body: []byte(epubMimetype)},
		{name: "META-INF/container.xml", method: zip.Deflate, body: []byte(containerXML)},
		{name: "OEBPS/styles.css", method: zip.Deflate, body: []byte(stylesCSS)},
		{name: imagesPrefix + coverImageFileName, method: zip.Store, body: meta.coverImage},
		{name: oebpsPrefix + coverPageHref, method: zip.Deflate, body: meta.locale.coverPage()},
		{name: oebpsPrefix + navHref, method: zip.Deflate, writeFn: func(w io.Writer) error { return writeNav(w, meta) }},
		{name: "OEBPS/toc.ncx", method: zip.Deflate, writeFn: func(w io.Writer) error { return writeNCX(w, meta) }},
	}

	for _, entry := range staticEntries {
		if err := ctx.Err(); err != nil {
			return err
		}

		if entry.writeFn != nil {
			if err := writeStreamedZipEntry(writer, entry.name, entry.method, entry.writeFn); err != nil {
				return err
			}

			continue
		}

		if err := writeZipEntry(writer, entry.name, entry.method, entry.body); err != nil {
			return err
		}
	}

	return nil
}

func copySpooledEntries(ctx context.Context, writer *zip.Writer, spoolPath string, entries []spooledEntry) error {
	if len(entries) == 0 {
		return nil
	}

	root, err := os.OpenRoot(filepath.Dir(spoolPath))
	if err != nil {
		return fmt.Errorf("open epub spool dir: %s", domain.SanitizeErrorText(err.Error()))
	}

	defer func() { _ = root.Close() }()

	spoolFile, err := root.Open(filepath.Base(spoolPath))
	if err != nil {
		return fmt.Errorf("open epub spool: %s", domain.SanitizeErrorText(err.Error()))
	}

	defer func() { _ = spoolFile.Close() }()

	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}

		fw, err := createRawEntry(writer, entry)
		if err != nil {
			return err
		}

		reader := io.NewSectionReader(spoolFile, entry.offset, int64(entry.compressedSize))
		if _, err := io.CopyN(fw, reader, int64(entry.compressedSize)); err != nil {
			return wrapArchiveWriteError(err)
		}
	}

	return nil
}

func createRawEntry(writer *zip.Writer, entry spooledEntry) (io.Writer, error) {
	fh := &zip.FileHeader{
		Name:               entry.name,
		Method:             entry.method,
		ReaderVersion:      zipDeflateReaderVersion,
		CRC32:              entry.crc32,
		CompressedSize64:   entry.compressedSize,
		UncompressedSize64: entry.uncompressedSize,
	}

	fw, err := writer.CreateRaw(fh)
	if err != nil {
		return nil, wrapArchiveWriteError(err)
	}

	return fw, nil
}

func writeZipEntry(writer *zip.Writer, name string, method uint16, body []byte) error {
	entry, err := writer.CreateHeader(&zip.FileHeader{Name: name, Method: method})
	if err != nil {
		return wrapArchiveWriteError(err)
	}

	if _, err := entry.Write(body); err != nil {
		return wrapArchiveWriteError(err)
	}

	return nil
}

func writeStreamedZipEntry(writer *zip.Writer, name string, method uint16, writeFn func(io.Writer) error) error {
	entry, err := writer.CreateHeader(&zip.FileHeader{Name: name, Method: method})
	if err != nil {
		return wrapArchiveWriteError(err)
	}

	if err := writeFn(entry); err != nil {
		return wrapArchiveWriteError(err)
	}

	return nil
}

func wrapArchiveWriteError(err error) error {
	if errors.Is(err, errArchiveTooLarge) {
		return errArchiveTooLarge
	}

	return fmt.Errorf("write epub archive: %s", domain.SanitizeErrorText(err.Error()))
}
