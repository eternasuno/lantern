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
	return len(img.data) > 0
}

func (b *Builder) prepareChapterImages(
	ctx context.Context,
	deadline time.Time,
	pending []string,
	remainingBudget int64,
	failed map[string]struct{},
	prepared map[string]preparedImage,
) error {
	if len(pending) == 0 {
		return ctx.Err()
	}

	remainingTime := deadline.Sub(b.now())
	if remainingTime <= 0 {
		return ctx.Err()
	}

	prepCtx, cancelPrep := context.WithTimeout(ctx, remainingTime)
	defer cancelPrep()

	results := b.fetchAndPrepareImages(prepCtx, pending, remainingBudget)
	if err := ctx.Err(); err != nil {
		return err
	}

	recordPreparedImages(pending, results, prepCtx.Err() == nil, failed, prepared)

	return nil
}

type imageResult struct {
	image  preparedImage
	failed bool
}

func recordPreparedImages(
	urls []string,
	results []imageResult,
	prepCompleted bool,
	failed map[string]struct{},
	prepared map[string]preparedImage,
) {
	for i, rawURL := range urls {
		result := results[i]
		if result.image.valid() {
			prepared[rawURL] = result.image
		} else if result.failed && prepCompleted && len(failed) < maxCachedFailedImages {
			failed[rawURL] = struct{}{}
		}
	}
}

func (b *Builder) fetchAndPrepareImages(ctx context.Context, urls []string, byteBudget int64) []imageResult {
	results := make([]imageResult, len(urls))
	var nextIdx atomic.Int64
	var collectedBytes atomic.Int64

	budget := newDecodeBudget(b.decodeMemoryBudget)
	var waitGroup sync.WaitGroup
	for range min(b.imageConcurrency, len(urls)) {
		waitGroup.Go(func() {
			b.prepareImageWorker(ctx, urls, results, &nextIdx, &collectedBytes, byteBudget, budget)
		})
	}

	waitGroup.Wait()

	return results
}

func (b *Builder) prepareImageWorker(
	ctx context.Context,
	urls []string,
	results []imageResult,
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

		img := b.prepareOneImage(ctx, urls[idx], budget)
		if !img.valid() {
			results[idx].failed = true
			continue
		}

		if tryReserveBookImageBytes(collectedBytes, byteBudget, int64(len(img.data))) {
			results[idx].image = img
		}
	}
}

func (b *Builder) prepareOneImage(ctx context.Context, rawURL string, budget *decodeBudget) preparedImage {
	data, mediaType, err := b.imageFetcher.FetchImage(ctx, rawURL)
	if err != nil || len(data) == 0 {
		return preparedImage{}
	}

	fmtInfo, ok := normalizeImageFormat(mediaType)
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
	if len(img.data) > b.maxEPUBBytes || int64(len(img.data)) > b.maxBookImageBytes {
		return preparedImage{}
	}

	return img
}
