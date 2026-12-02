package epub

import (
	"compress/flate"
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/eternasuno/reader/internal/domain"
)

const measureUpperBoundIndex = 987654

type packer struct {
	builder           *Builder
	dateStr           string
	locale            bookLocale
	measureTitle      string
	imageDeadline     time.Time
	totalSpooledBytes int64
	failedImages      map[string]struct{}
	current           *draftBook
	finished          []finishedBook
	finishedCalled    bool
	closed            bool
	measureCount      int
	flateWriter       *flate.Writer
	removeFile        func(string) error
}

type draftBook struct {
	identity           bookIdentity
	anchoredSize       int64
	spooledSinceAnchor int64
	navMetaSinceAnchor int64
	anchoredZip64      bool
	spoolPath          string
	spoolFile          *os.File
	spoolSize          int64
	entries            []spooledEntry
	chapters           []chapterMeta
	images             []imageManifestItem
	imgRewrites        map[string]string
	imageBytesUsed     int64
	savedPageIDs       []string
	feedItemIDs        []string
}

type finishedBook struct {
	identity     bookIdentity
	spoolPath    string
	consumed     bool
	entries      []spooledEntry
	chapters     []chapterMeta
	images       []imageManifestItem
	savedPageIDs []string
	feedItemIDs  []string
}

func newPacker(builder *Builder, dateStr string, locale bookLocale) *packer {
	measureTitle, _ := domain.FormatKindleBookMeta(dateStr, measureUpperBoundIndex, measureUpperBoundIndex)

	return &packer{
		builder:       builder,
		dateStr:       dateStr,
		locale:        locale,
		measureTitle:  measureTitle,
		failedImages:  make(map[string]struct{}),
		removeFile:    os.Remove,
		imageDeadline: builder.now().Add(builder.imagePrepTimeout),
	}
}

func (p *packer) AddArticle(ctx context.Context, article domain.KindleArticle) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if p.closed || p.finishedCalled {
		return errors.New("epub packer is closed")
	}

	ch, err := newChapterInput(article)
	if err != nil {
		return err
	}

	cand := &preparedCandidate{
		chapter: ch,
		assets:  make(map[string]preparedImage),
	}

	return p.addCandidate(ctx, cand)
}

func (p *packer) addCandidate(ctx context.Context, cand *preparedCandidate) error {
	cur := p.ensureCurrentBook()

	fitted, measured, hadImages, err := p.tryAddToBook(ctx, cur, cand, false)
	if err != nil || fitted {
		return err
	}

	if len(cur.chapters) > 0 {
		cur, fitted, measured, hadImages, err = p.rolloverAndRetry(ctx, cand)
		if err != nil || fitted {
			return err
		}
	}

	return p.retrySingleArticleTextOnly(ctx, cur, cand, measured, hadImages)
}

func (p *packer) rolloverAndRetry(ctx context.Context, cand *preparedCandidate) (*draftBook, bool, int64, bool, error) {
	if err := p.finalizeCurrentBook(); err != nil {
		return nil, false, 0, false, err
	}

	cur := p.ensureCurrentBook()
	fitted, measured, hadImages, err := p.tryAddToBook(ctx, cur, cand, false)

	return cur, fitted, measured, hadImages, err
}

func (p *packer) retrySingleArticleTextOnly(
	ctx context.Context,
	cur *draftBook,
	cand *preparedCandidate,
	measured int64,
	hadImages bool,
) error {
	articleID := cand.chapter.article.ID
	if !hadImages {
		return domain.OversizeKindleArticleError(articleID, int(measured), p.builder.maxEPUBBytes)
	}

	fitted, textBytes, _, err := p.tryAddToBook(ctx, cur, cand, true)
	if err != nil {
		return err
	}

	if fitted {
		return nil
	}

	return domain.OversizeKindleArticleError(articleID, int(textBytes), p.builder.maxEPUBBytes)
}

func (p *packer) tryAddToBook(
	ctx context.Context,
	book *draftBook,
	cand *preparedCandidate,
	textOnly bool,
) (bool, int64, bool, error) {
	if !textOnly {
		if err := p.prepareCandidateImages(ctx, book, cand); err != nil {
			return false, 0, false, err
		}
	}

	plan, hadImages, err := p.buildCandidatePlan(book, cand, textOnly)
	if errors.Is(err, errArchiveTooLarge) {
		return false, int64(p.builder.maxEPUBBytes) + 1, hadImages, nil
	}

	if err != nil {
		return false, 0, hadImages, err
	}

	fitted, measured, err := p.fitAndCommitPlan(ctx, book, cand.chapter.article, plan)

	return fitted, measured, hadImages, err
}

func (p *packer) commitCandidate(
	book *draftBook,
	article domain.KindleArticle,
	plan *candidatePlan,
	measuredAnchor int64,
) error {
	if err := p.appendSpooledEntries(book, plan.entries); err != nil {
		return err
	}

	book.chapters = append(book.chapters, plan.chapter)
	book.images = append(book.images, plan.newImages...)
	for rawURL, rewritten := range plan.newRewrites {
		book.imgRewrites[rawURL] = rewritten
	}

	book.imageBytesUsed += plan.addedImgBytes

	if article.IsSavedPage {
		book.savedPageIDs = append(book.savedPageIDs, article.ID)
	} else {
		book.feedItemIDs = append(book.feedItemIDs, article.ID)
	}

	if measuredAnchor > 0 {
		book.anchoredSize = measuredAnchor
		book.spooledSinceAnchor = 0
		book.navMetaSinceAnchor = 0
		book.anchoredZip64 = zipStaticEntryCount+len(book.entries) >= zipMaxNonZip64Entries
	} else {
		book.spooledSinceAnchor += plan.spooledZipBytes
		book.navMetaSinceAnchor += plan.navMetaBytes
	}

	return nil
}

func (p *packer) ensureCurrentBook() *draftBook {
	if p.current == nil {
		p.current = &draftBook{
			identity:    newBookIdentity(p.builder.now()),
			imgRewrites: make(map[string]string),
		}
	}

	return p.current
}

func (p *packer) finalizeCurrentBook() error {
	if p.current == nil {
		return nil
	}

	cur := p.current
	if err := p.closeDraftSpool(cur); err != nil {
		return err
	}

	if len(cur.chapters) == 0 {
		if err := p.removeSpoolPath(cur.spoolPath); err != nil {
			return err
		}

		cur.spoolPath = ""
		p.current = nil

		return nil
	}

	p.current = nil
	p.finished = append(p.finished, finishedBook{
		identity:     cur.identity,
		spoolPath:    cur.spoolPath,
		entries:      cur.entries,
		chapters:     cur.chapters,
		images:       cur.images,
		savedPageIDs: cur.savedPageIDs,
		feedItemIDs:  cur.feedItemIDs,
	})

	return nil
}

func (p *packer) Finish(ctx context.Context) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	if p.closed {
		return 0, errors.New("epub packer is closed")
	}

	if !p.finishedCalled {
		if err := p.finalizeCurrentBook(); err != nil {
			return 0, err
		}

		p.finishedCalled = true
	}

	return len(p.finished), nil
}

func (p *packer) ReadBook(ctx context.Context, index int) (domain.EPUBBook, error) {
	if err := ctx.Err(); err != nil {
		return domain.EPUBBook{}, err
	}

	item, err := p.readyFinishedBook(index)
	if err != nil {
		return domain.EPUBBook{}, err
	}

	title, filename := domain.FormatKindleBookMeta(p.dateStr, index+1, len(p.finished))
	meta := archiveMeta{
		title:      title,
		locale:     p.locale,
		identity:   item.identity,
		coverImage: p.builder.coverImage,
		chapters:   item.chapters,
		images:     item.images,
	}
	data, err := writeFinalArchive(ctx, meta, item.spoolPath, item.entries, int64(p.builder.maxEPUBBytes))
	removeErr := p.consumeFinishedBook(item)
	if err != nil {
		return domain.EPUBBook{}, err
	}

	if removeErr != nil {
		return domain.EPUBBook{}, removeErr
	}

	return domain.EPUBBook{
		Title:        title,
		Filename:     filename,
		Data:         data,
		SavedPageIDs: item.savedPageIDs,
		FeedItemIDs:  item.feedItemIDs,
		ArticleCount: len(item.chapters),
	}, nil
}

func (p *packer) readyFinishedBook(index int) (*finishedBook, error) {
	if p.closed || !p.finishedCalled || index < 0 || index >= len(p.finished) {
		return nil, fmt.Errorf("invalid epub book index %d", index)
	}

	item := &p.finished[index]
	if item.consumed {
		return nil, fmt.Errorf("epub book %d already consumed", index)
	}

	return item, nil
}

func (p *packer) Close() error {
	p.closed = true

	var errs []error
	if err := p.closeCurrentSpool(); err != nil {
		errs = append(errs, err)
	}

	for i := range p.finished {
		if err := p.removeSpoolPath(p.finished[i].spoolPath); err != nil {
			errs = append(errs, err)
			continue
		}

		p.finished[i].spoolPath = ""
	}

	return errors.Join(errs...)
}
