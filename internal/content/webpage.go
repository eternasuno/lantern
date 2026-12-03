package content

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

const (
	directFetchTimeoutWithBrowserless = 15 * time.Second
	nonDomainFailureReason            = "fetch failed"
)

// SettingsLoader reads the current settings on each extraction.
type SettingsLoader interface {
	Get(ctx context.Context) (domain.Settings, error)
}

// WebpageExtractor fetches pages directly and falls back to Browserless.
type WebpageExtractor struct {
	fetcher  domain.WebpageFetcher
	articles domain.ArticleExtractor
	settings SettingsLoader
}

var _ domain.WebpageExtractor = (*WebpageExtractor)(nil)

func NewWebpageExtractor(fetcher domain.WebpageFetcher, articles domain.ArticleExtractor, settings SettingsLoader) *WebpageExtractor {
	return &WebpageExtractor{fetcher: fetcher, articles: articles, settings: settings}
}

// ExtractWebpage fetches target directly and retries once through Browserless
// when it is configured and the direct attempt failed in a way a browser can fix.
func (e *WebpageExtractor) ExtractWebpage(ctx context.Context, target domain.NormalizedURL) (domain.ExtractedArticle, error) {
	settings, err := e.settings.Get(ctx)
	if err != nil {
		return domain.ExtractedArticle{}, err
	}

	htmlBody, finalURL, err := e.fetchDirect(ctx, target, settings.Browserless)
	switch {
	case errors.Is(err, domain.ErrBlockedAddress):
		return domain.ExtractedArticle{}, err
	case err == nil:
		article, extractErr := e.articles.ExtractArticle(htmlBody, finalURL)
		if extractErr == nil {
			return article, nil
		}

		code, _ := domainCode(extractErr)
		if code != domain.ErrArticleEmptyContent {
			return domain.ExtractedArticle{}, extractErr
		}

		err = extractErr
	}

	if settings.Browserless == nil || ctx.Err() != nil || target.HasCredentials() {
		return domain.ExtractedArticle{}, err
	}

	slog.Info("webpage direct fetch failed, retrying with browserless", "host", target.Host(), "reason", failureReason(err))

	return e.extractBrowserless(ctx, target, *settings.Browserless)
}

func (e *WebpageExtractor) fetchDirect(ctx context.Context, target domain.NormalizedURL, browserless *domain.BrowserlessSettings) (string, string, error) {
	fetchCtx := ctx

	if browserless != nil {
		var cancel context.CancelFunc

		fetchCtx, cancel = context.WithTimeout(ctx, directFetchTimeoutWithBrowserless)
		defer cancel()
	}

	return e.fetcher.FetchDirect(fetchCtx, target)
}

func (e *WebpageExtractor) extractBrowserless(ctx context.Context, target domain.NormalizedURL, service domain.BrowserlessSettings) (domain.ExtractedArticle, error) {
	htmlBody, finalURL, err := e.fetcher.FetchBrowserless(ctx, target, service)
	if err != nil {
		return domain.ExtractedArticle{}, err
	}

	return e.articles.ExtractArticle(htmlBody, finalURL)
}

func domainCode(err error) (domain.ErrorCode, bool) {
	var domainErr *domain.DomainError
	if !errors.As(err, &domainErr) {
		return "", false
	}

	return domainErr.Code, true
}

func failureReason(err error) string {
	if code, ok := domainCode(err); ok {
		return string(code)
	}

	return nonDomainFailureReason
}
