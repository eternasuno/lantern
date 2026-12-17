package epub

import (
	"context"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

const (
	defaultImageConcurrency   = 4
	defaultImagePrepTimeout   = 2 * time.Minute
	defaultDecodeMemoryBudget = 64 << 20
	defaultMaxBookImageBytes  = 32 << 20
	defaultMaxJobSpoolBytes   = 512 << 20
)

type Config struct {
	ImageFetcher domain.ImageFetcher
	Now          domain.Clock
	SpoolDir     string
}

type Builder struct {
	imageFetcher       domain.ImageFetcher
	now                domain.Clock
	maxEPUBBytes       int
	maxBookImageBytes  int64
	maxJobSpoolBytes   int64
	spool              spoolStore
	imageConcurrency   int
	imagePrepTimeout   time.Duration
	decodeMemoryBudget int64
	coverImage         []byte
}

func NewBuilder(cfg Config) *Builder {
	return &Builder{
		imageFetcher:       cfg.ImageFetcher,
		now:                cfg.Now,
		maxEPUBBytes:       domain.MaxKindleEPUBBytes,
		maxBookImageBytes:  defaultMaxBookImageBytes,
		maxJobSpoolBytes:   defaultMaxJobSpoolBytes,
		spool:              dirSpool{dir: cfg.SpoolDir},
		imageConcurrency:   defaultImageConcurrency,
		imagePrepTimeout:   defaultImagePrepTimeout,
		decodeMemoryBudget: defaultDecodeMemoryBudget,
		coverImage:         coverJPEG,
	}
}

func (b *Builder) NewPacker(ctx context.Context, dateStr string, language domain.KindleLanguage) (domain.EPUBPacker, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	locale, err := localeFor(language)
	if err != nil {
		return nil, err
	}

	return newPacker(b, dateStr, locale), nil
}
