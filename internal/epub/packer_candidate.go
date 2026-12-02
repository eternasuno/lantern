package epub

import (
	"compress/flate"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/eternasuno/lantern/internal/domain"
)

type preparedCandidate struct {
	chapter chapterInput
	assets  map[string]preparedImage
}

type candidatePlan struct {
	chapter         chapterMeta
	newImages       []imageManifestItem
	newRewrites     map[string]string
	addedImgBytes   int64
	entries         []compressedEntry
	spooledZipBytes int64
	navMetaBytes    int64
}

func (p *packer) fitAndCommitPlan(
	ctx context.Context,
	book *draftBook,
	article domain.KindleArticle,
	plan *candidatePlan,
) (bool, int64, error) {
	maxBytes := int64(p.builder.maxEPUBBytes)
	if err := p.ensureBookBaseSize(ctx, book, maxBytes); err != nil {
		return false, 0, err
	}

	estimate := p.estimateBookSize(book, plan)
	if estimate <= maxBytes-measurementMargin(maxBytes) {
		if err := p.commitCandidate(book, article, plan, 0); err != nil {
			return false, 0, err
		}

		return true, estimate, nil
	}

	measured, err := p.measureCandidate(ctx, book, plan, maxBytes)
	if errors.Is(err, errArchiveTooLarge) {
		return false, measured, nil
	}

	if err != nil {
		return false, 0, err
	}

	if err := p.commitCandidate(book, article, plan, measured); err != nil {
		return false, 0, err
	}

	return true, measured, nil
}

func (p *packer) estimateBookSize(book *draftBook, plan *candidatePlan) int64 {
	totalEntries := zipStaticEntryCount + len(book.entries) + len(plan.entries)

	return estimateArchiveUpperBound(
		book.anchoredSize,
		book.spooledSinceAnchor+plan.spooledZipBytes,
		book.navMetaSinceAnchor+plan.navMetaBytes,
		totalEntries,
		book.anchoredZip64,
	)
}

func (p *packer) measureCandidate(
	ctx context.Context,
	book *draftBook,
	plan *candidatePlan,
	maxBytes int64,
) (int64, error) {
	p.measureCount++

	added := make([]spooledEntry, len(plan.entries))
	for i, e := range plan.entries {
		added[i] = e.spooled
	}

	meta := archiveMeta{
		title:      p.measureTitle,
		locale:     p.locale,
		identity:   book.identity,
		coverImage: p.builder.coverImage,
		chapters:   append(append([]chapterMeta(nil), book.chapters...), plan.chapter),
		images:     append(append([]imageManifestItem(nil), book.images...), plan.newImages...),
	}

	return measureArchiveSize(ctx, meta, book.entries, added, maxBytes)
}

func (p *packer) prepareCandidateImages(ctx context.Context, book *draftBook, cand *preparedCandidate) error {
	remaining := p.builder.maxBookImageBytes - book.imageBytesUsed
	if remaining <= 0 {
		return ctx.Err()
	}

	needed := make([]string, 0, len(cand.chapter.imgURLs))
	for _, rawURL := range cand.chapter.imgURLs {
		if _, ok := book.imgRewrites[rawURL]; ok {
			continue
		}

		needed = append(needed, rawURL)
	}

	return p.builder.prepareChapterImages(ctx, p.imageDeadline, needed, remaining, p.failedImages, cand.assets)
}

func (p *packer) buildCandidatePlan(book *draftBook, cand *preparedCandidate, textOnly bool) (*candidatePlan, bool, error) {
	rewrites, newImgs, addedImgBytes := planChapterRewrites(book, cand, p.builder.maxBookImageBytes, textOnly)
	hadImages := len(newImgs) > 0
	maxBytes := int64(p.builder.maxEPUBBytes)

	chapterIndex := len(book.chapters)
	section := cand.chapter.article.Section
	startsSection := chapterIndex == 0 || book.chapters[chapterIndex-1].section != section
	sectionNumber := 1
	if !startsSection {
		sectionNumber = book.chapters[chapterIndex-1].sectionNumber + 1
	}

	chapterName := oebpsPrefix + chapterHref(chapterIndex)
	chapterDoc, hasRemoteResources := renderChapter(cand.chapter, chapterIndex, rewrites, p.locale)
	chapterMetaItem := chapterMeta{
		title:              chapterTitle(cand.chapter.article, p.locale),
		section:            section,
		sectionNumber:      sectionNumber,
		hasRemoteResources: hasRemoteResources,
	}

	chapterEntry, err := p.compressEntry(chapterName, chapterDoc, maxBytes)
	if err != nil {
		return nil, hadImages, err
	}

	entries := make([]compressedEntry, 0, 1+len(newImgs))
	entries = append(entries, chapterEntry)

	entries, manifest, err := p.appendCandidateImages(entries, newImgs, maxBytes)
	if err != nil {
		return nil, hadImages, err
	}

	navMetaBytes := chapterNavOpfUncompressedBytes(chapterIndex, chapterMetaItem, startsSection, manifest)

	return assembleCandidatePlan(chapterMetaItem, navMetaBytes, rewrites, manifest, addedImgBytes, entries), hadImages, nil
}

func (p *packer) appendCandidateImages(entries []compressedEntry, images []plannedImage, maxBytes int64) ([]compressedEntry, []imageManifestItem, error) {
	manifest := make([]imageManifestItem, 0, len(images))
	for _, img := range images {
		imgEntry, err := p.compressEntry(imagesPrefix+img.fileName, img.asset.data, maxBytes)
		if err != nil {
			return nil, nil, err
		}

		entries = append(entries, imgEntry)
		manifest = append(manifest, imageManifestItem{
			number:    img.number,
			fileName:  img.fileName,
			mediaType: img.asset.format.mediaType,
		})
	}

	return entries, manifest, nil
}

func assembleCandidatePlan(
	chapter chapterMeta,
	navMetaBytes int64,
	rewrites map[string]string,
	manifest []imageManifestItem,
	addedImgBytes int64,
	entries []compressedEntry,
) *candidatePlan {
	var spooledZipBytes int64
	for _, e := range entries {
		spooledZipBytes += spooledEntryZipBytes(e.spooled)
	}

	return &candidatePlan{
		chapter:         chapter,
		newImages:       manifest,
		newRewrites:     rewrites,
		addedImgBytes:   addedImgBytes,
		entries:         entries,
		spooledZipBytes: spooledZipBytes,
		navMetaBytes:    navMetaBytes,
	}
}

type plannedImage struct {
	number   int
	fileName string
	asset    preparedImage
}

func planChapterRewrites(
	book *draftBook,
	cand *preparedCandidate,
	maxBookImageBytes int64,
	textOnly bool,
) (map[string]string, []plannedImage, int64) {
	if textOnly {
		return nil, nil, 0
	}

	rewrites := make(map[string]string, len(cand.chapter.imgURLs))
	newImgs := make([]plannedImage, 0)
	nextNum := len(book.images) + 1
	var addedBytes int64

	for _, rawURL := range cand.chapter.imgURLs {
		if existing, ok := book.imgRewrites[rawURL]; ok {
			rewrites[rawURL] = existing
			continue
		}

		asset, ok := cand.assets[rawURL]
		if !ok {
			continue
		}

		imgSize := int64(len(asset.data))
		if book.imageBytesUsed+addedBytes+imgSize > maxBookImageBytes {
			continue
		}

		fileName := fmt.Sprintf("img-%04d%s", nextNum, asset.format.ext)
		rewrites[rawURL] = "../images/" + fileName
		newImgs = append(newImgs, plannedImage{number: nextNum, fileName: fileName, asset: asset})
		nextNum++
		addedBytes += imgSize
	}

	return rewrites, newImgs, addedBytes
}

func (p *packer) compressEntry(name string, raw []byte, maxBytes int64) (compressedEntry, error) {
	if p.flateWriter == nil {
		fw, err := flate.NewWriter(io.Discard, flate.DefaultCompression)
		if err != nil {
			return compressedEntry{}, err
		}

		p.flateWriter = fw
	}

	return compressDeflateBoundedWith(p.flateWriter, name, raw, maxBytes)
}

func (p *packer) ensureBookBaseSize(ctx context.Context, book *draftBook, maxBytes int64) error {
	if book.anchoredSize > 0 {
		return nil
	}

	baseSize, err := measureArchiveSize(
		ctx,
		archiveMeta{title: p.measureTitle, locale: p.locale, identity: book.identity, coverImage: p.builder.coverImage},
		nil,
		nil,
		maxBytes,
	)
	if err != nil && !errors.Is(err, errArchiveTooLarge) {
		return err
	}

	book.anchoredSize = baseSize
	book.anchoredZip64 = zipStaticEntryCount >= zipMaxNonZip64Entries

	return nil
}
