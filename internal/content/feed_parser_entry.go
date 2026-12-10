package content

import (
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

func (p *Parser) sanitizeOptional(rawHTML string, baseURL string, budget *byteBudget) (*string, error) {
	if strings.TrimSpace(rawHTML) == "" {
		return nil, nil
	}

	if budget.remaining <= 0 {
		return nil, errFeedBudgetExceeded
	}

	sanitized, err := p.sanitizer.sanitizeHTMLWithBudget(rawHTML, baseURL, budget.remaining)
	if errors.Is(err, errHTMLBudgetExceeded) {
		return nil, errFeedBudgetExceeded
	}

	if err != nil {
		return nil, err
	}

	trimmed := strings.TrimSpace(sanitized)
	if trimmed == "" {
		return nil, nil
	}

	if !budget.consume(len(trimmed)) {
		return nil, errFeedBudgetExceeded
	}

	return &trimmed, nil
}

func (p *Parser) buildBudgetedEntry(
	guid *string,
	entryURL domain.NormalizedURL,
	rawTitle string,
	publishedAt *time.Time,
	rawDescription string,
	prepareContent func() string,
	budget *byteBudget,
) (domain.ParsedFeedEntry, bool, error) {
	baseURL := entryURL.RedactedString()
	description, err := p.sanitizeOptional(rawDescription, baseURL, budget)
	var content *string
	if err == nil {
		content, err = p.sanitizeOptional(prepareContent(), baseURL, budget)
	}

	if err != nil {
		if errors.Is(err, errFeedBudgetExceeded) {
			return domain.ParsedFeedEntry{}, false, err
		}

		logSkippedEntry(entryURL, err)

		return domain.ParsedFeedEntry{}, false, nil
	}

	entry := buildEntry(guid, rawTitle, description, content, entryURL, publishedAt)
	entryBytes := len(entry.Title) + len(entry.URL.Raw())
	if guid != nil {
		entryBytes += len(*guid)
	}

	if !budget.consume(entryBytes) {
		return domain.ParsedFeedEntry{}, false, errFeedBudgetExceeded
	}

	return entry, true, nil
}

func buildEntry(
	guid *string,
	rawTitle string,
	description *string,
	content *string,
	entryURL domain.NormalizedURL,
	publishedAt *time.Time,
) domain.ParsedFeedEntry {
	title, normalizedDescription, normalizedContent := domain.NormalizeArticleValues(rawTitle, description, content)

	return domain.ParsedFeedEntry{
		GUID:        guid,
		URL:         entryURL,
		Title:       title,
		Description: normalizedDescription,
		Content:     normalizedContent,
		PublishedAt: publishedAt,
	}
}

const maxEntryGUIDBytes = 2048

func entryGUID(raw string) *string {
	guid := strings.TrimSpace(raw)
	if guid == "" || len(guid) > maxEntryGUIDBytes {
		return nil
	}

	return &guid
}

func guidEntryURL(guid *string) (domain.NormalizedURL, bool) {
	if guid == nil {
		return domain.NormalizedURL{}, false
	}

	parsed, err := url.Parse(*guid)
	if err != nil || parsed.Host == "" {
		return domain.NormalizedURL{}, false
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return domain.NormalizedURL{}, false
	}

	entryURL, err := domain.ParseNormalizedURL(*guid, domain.ErrFeedUrlInvalid)
	if err != nil {
		return domain.NormalizedURL{}, false
	}

	return entryURL, true
}

func entryURLWithGUID(base *url.URL, link string, guid *string) (domain.NormalizedURL, bool) {
	if entryURL, ok := normalizedEntryURL(base, link); ok {
		return entryURL, true
	}

	return guidEntryURL(guid)
}

func normalizedEntryURL(base *url.URL, rawURL string) (domain.NormalizedURL, bool) {
	resolved, ok := resolveWithBase(base, rawURL)
	if !ok {
		return domain.NormalizedURL{}, false
	}

	entryURL, err := domain.ParseNormalizedURL(resolved.String(), domain.ErrFeedUrlInvalid)
	if err != nil {
		return domain.NormalizedURL{}, false
	}

	return entryURL, true
}

func logSkippedEntry(entryURL domain.NormalizedURL, err error) {
	slog.Warn(
		"skipping feed entry with invalid html",
		"url", entryURL.RedactedString(),
		"error", domain.SanitizeErrorText(err.Error()),
	)
}

func utcOptional(value *time.Time) *time.Time {
	if value == nil || value.IsZero() {
		return nil
	}

	utc := value.UTC()

	return &utc
}

func parseDate(raw string) *time.Time {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}

	for _, layout := range dateLayouts {
		parsed, err := time.Parse(layout, trimmed)
		if err != nil {
			continue
		}

		utc := parsed.UTC()

		return &utc
	}

	return nil
}
