package epub

import (
	"archive/zip"
	"context"
	"io"
	"unicode/utf8"
)

func measureArchiveSize(
	ctx context.Context,
	meta archiveMeta,
	existing []spooledEntry,
	added []spooledEntry,
	maxBytes int64,
) (int64, error) {
	lw := &limitCountWriter{limit: maxBytes}
	writer := zip.NewWriter(lw)

	if err := writeStaticAndNavEntries(ctx, writer, meta); err != nil {
		return lw.count, err
	}

	if err := writeZeroEntries(ctx, writer, existing); err != nil {
		return lw.count, err
	}

	if err := writeZeroEntries(ctx, writer, added); err != nil {
		return lw.count, err
	}

	if err := writeStreamedZipEntry(writer, "OEBPS/content.opf", zip.Deflate, func(w io.Writer) error {
		return writeOPF(w, meta)
	}); err != nil {
		return lw.count, err
	}

	if err := writer.Close(); err != nil {
		return lw.count, wrapArchiveWriteError(err)
	}

	return lw.count, nil
}

func spooledEntryZipBytes(entry spooledEntry) int64 {
	return zipLocalFileHeaderLen + zipCentralDirHeaderLen + 2*int64(len(entry.name)) + int64(entry.compressedSize)
}

func chapterNavOpfUncompressedBytes(chapterIndex int, chapter chapterMeta, opensSection bool, newImages []imageManifestItem) int64 {
	hrefLen := int64(len(chapterHref(chapterIndex)))
	escapedTitleLen := int64(escapedXMLTextLen(chapter.title))
	plainDigits := int64(decimalDigits(chapterIndex + 1))
	paddedDigits := max(int64(4), plainDigits)

	entryIDAttrLen := int64(len(` id="toc-"`)) + paddedDigits
	sequencePrefixLen := int64(decimalDigits(chapter.sectionNumber) + len(". "))
	navLine := int64(27) + hrefLen + escapedTitleLen + entryIDAttrLen + sequencePrefixLen
	ncxBlock := int64(102) + paddedDigits + plainDigits + escapedTitleLen + hrefLen + sequencePrefixLen
	if opensSection {
		escapedSectionLen := int64(escapedXMLTextLen(chapter.section))
		navLine += int64(38) + hrefLen + escapedSectionLen
		ncxBlock += int64(101) + paddedDigits + plainDigits + escapedSectionLen + hrefLen
	}

	opfChapter := int64(93) + 2*paddedDigits + hrefLen
	if chapter.hasRemoteResources {
		opfChapter += int64(len(remoteResourcesAttr))
	}

	var opfImages int64
	for _, img := range newImages {
		imgDigits := max(int64(4), int64(decimalDigits(img.number)))
		opfImages += int64(47) + imgDigits + int64(len(img.fileName)) + int64(len(img.mediaType))
	}

	return navLine + ncxBlock + opfChapter + opfImages
}

func estimateArchiveUpperBound(
	anchoredSize int64,
	spooledSinceAnchor int64,
	navMetaSinceAnchor int64,
	totalEntries int,
	anchoredZip64 bool,
) int64 {
	blocks := navMetaSinceAnchor/deflateStoredBlockStride + 1
	navUpperBound := navMetaSinceAnchor + blocks*deflateBlockHeaderBytes + deflateFixedStreamSlack

	var zip64Delta int64
	if totalEntries >= zipMaxNonZip64Entries && !anchoredZip64 {
		zip64Delta = zip64EOCDOverheadLen
	}

	return anchoredSize + spooledSinceAnchor + navUpperBound + zip64Delta
}

func measurementMargin(maxBytes int64) int64 {
	return min(maxMeasurementMargin, max(minMeasurementMargin, maxBytes/32))
}

func decimalDigits(n int) int {
	digits := 1
	for n >= 10 {
		n /= 10
		digits++
	}

	return digits
}

func escapedXMLTextLen(text string) int {
	n := 0
	for _, r := range text {
		switch r {
		case '&':
			n += 5
		case '<', '>':
			n += 4
		default:
			if isXMLChar(r) {
				n += utf8.RuneLen(r)
			}
		}
	}

	return n
}

func writeZeroEntries(ctx context.Context, writer *zip.Writer, entries []spooledEntry) error {
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}

		fw, err := createRawEntry(writer, entry)
		if err != nil {
			return err
		}

		if err := writeZeros(fw, entry.compressedSize); err != nil {
			return err
		}
	}

	return nil
}

func writeZeros(w io.Writer, remaining uint64) error {
	for remaining > 0 {
		chunk := min(remaining, uint64(len(zeroCopyBuf)))
		if _, err := w.Write(zeroCopyBuf[:chunk]); err != nil {
			return wrapArchiveWriteError(err)
		}

		remaining -= chunk
	}

	return nil
}
