package epub

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

type preparedImage struct {
	format imageFormat
	data   []byte
}

func (img preparedImage) valid() bool {
	return len(img.data) > 0 && img.format.mediaType != ""
}

func (b *Builder) prepareChapterImages(
	ctx context.Context,
	deadline time.Time,
	urls []string,
	remainingBudget int64,
	failed map[string]struct{},
	prepared map[string]preparedImage,
) error {
	if b.imageFetcher == nil || remainingBudget <= 0 {
		return ctx.Err()
	}

	pending := collectPendingImageURLs(urls, failed, prepared)
	if len(pending) == 0 {
		return ctx.Err()
	}

	remainingTime := deadline.Sub(b.now())
	if remainingTime <= 0 {
		return ctx.Err()
	}

	prepCtx, cancelPrep := context.WithTimeout(ctx, remainingTime)
	defer cancelPrep()

	results, attempted := b.fetchAndPrepareImages(prepCtx, pending, remainingBudget)
	if err := ctx.Err(); err != nil {
		return err
	}

	recordPreparedImages(pending, results, attempted, prepCtx.Err() == nil, failed, prepared)

	return nil
}

func collectPendingImageURLs(urls []string, failed map[string]struct{}, prepared map[string]preparedImage) []string {
	pending := make([]string, 0, len(urls))
	for _, rawURL := range urls {
		if _, isFailed := failed[rawURL]; isFailed {
			continue
		}
		if _, isPrepared := prepared[rawURL]; isPrepared {
			continue
		}

		pending = append(pending, rawURL)
	}

	return pending
}

func recordPreparedImages(
	urls []string,
	results []preparedImage,
	attempted []bool,
	prepCompleted bool,
	failed map[string]struct{},
	prepared map[string]preparedImage,
) {
	for i, rawURL := range urls {
		if results[i].valid() {
			prepared[rawURL] = results[i]
			continue
		}

		if attempted[i] && prepCompleted && len(failed) < maxCachedFailedImages {
			failed[rawURL] = struct{}{}
		}
	}
}

func (b *Builder) fetchAndPrepareImages(ctx context.Context, urls []string, byteBudget int64) ([]preparedImage, []bool) {
	results := make([]preparedImage, len(urls))
	attempted := make([]bool, len(urls))
	var nextIdx atomic.Int64
	var collectedBytes atomic.Int64

	budget := newDecodeBudget(b.decodeMemoryBudget)
	var waitGroup sync.WaitGroup
	for range min(b.imageConcurrency, len(urls)) {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			b.prepareImageWorker(ctx, urls, results, attempted, &nextIdx, &collectedBytes, byteBudget, budget)
		}()
	}

	waitGroup.Wait()

	return results, attempted
}

func (b *Builder) prepareImageWorker(
	ctx context.Context,
	urls []string,
	results []preparedImage,
	attempted []bool,
	nextIdx *atomic.Int64,
	collectedBytes *atomic.Int64,
	byteBudget int64,
	budget *decodeBudget,
) {
	for {
		if ctx.Err() != nil || collectedBytes.Load() >= byteBudget {
			return
		}

		idx := int(nextIdx.Add(1) - 1)
		if idx >= len(urls) {
			return
		}

		attempted[idx] = true
		img := b.prepareOneImage(ctx, urls[idx], budget)
		if !img.valid() {
			continue
		}

		if !tryReserveBookImageBytes(collectedBytes, byteBudget, int64(len(img.data))) {
			attempted[idx] = int64(len(img.data)) > b.maxBookImageBytes

			continue
		}

		results[idx] = img
	}
}

func (b *Builder) prepareOneImage(ctx context.Context, rawURL string, budget *decodeBudget) preparedImage {
	data, mediaType, ext, err := b.imageFetcher.FetchImage(ctx, rawURL)
	if err != nil || len(data) == 0 {
		return preparedImage{}
	}

	fmtInfo, ok := normalizeImageFormat(mediaType, ext)
	if !ok {
		return preparedImage{}
	}

	cfg, valid := validateImageConfig(data, fmtInfo)
	if !valid {
		return preparedImage{}
	}

	return b.optimizeOrKeepImage(ctx, data, fmtInfo, cfg, budget, encodeDownscaledJPEG)
}

func (b *Builder) acceptIfWithinBookLimit(img preparedImage) preparedImage {
	if len(img.data) > b.maxEPUBBytes || (b.maxBookImageBytes > 0 && int64(len(img.data)) > b.maxBookImageBytes) {
		return preparedImage{}
	}

	return img
}
