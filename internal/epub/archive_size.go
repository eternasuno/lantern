package epub

import (
	"archive/zip"
	"context"
	"io"
	"math"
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

func chapterNavOpfUncompressedBytes(chapterIndex int, chapter chapterMeta, startsSection bool, newImages []imageManifestItem) int64 {
	counter := &limitCountWriter{limit: math.MaxInt64}
	sw := newStickyXMLWriter(counter)
	writeNavChapter(sw, chapterIndex, chapter, startsSection)
	writeNCXChapter(sw, chapterIndex, chapter, startsSection)
	if startsSection {
		// Each new section adds one closing tag sequence to each TOC.
		sw.writeString(navSectionClose)
		sw.writeString(ncxNavPointClose)
	}

	writeOPFChapterItem(sw, chapterIndex, chapter)
	for _, img := range newImages {
		writeOPFImageItem(sw, img)
	}

	writeOPFChapterRef(sw, chapterIndex)
	_ = sw.flush() // The counter has no downstream writer and cannot reach its limit here.

	return counter.count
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
