package content

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	entryURL *domain.NormalizedURL,
	base *url.URL,
	rawTitle string,
	publishedAt *time.Time,
	rawDescription string,
	prepareContent func() string,
	budget *byteBudget,
) (domain.ParsedFeedEntry, bool, error) {
	baseURL := entrySanitizationBase(entryURL, base)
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

	entry, keep := buildEntry(guid, rawTitle, description, content, entryURL, publishedAt)
	if !keep {
		return domain.ParsedFeedEntry{}, false, nil
	}

	if !budget.consume(entryMetadataBytes(entry)) {
		return domain.ParsedFeedEntry{}, false, errFeedBudgetExceeded
	}

	return entry, true, nil
}

func entryMetadataBytes(entry domain.ParsedFeedEntry) int {
	size := len(entry.Title)
	if entry.URL != nil {
		size += len(entry.URL.Raw())
	}

	if entry.GUID != nil {
		size += len(*entry.GUID)
	}

	return size
}

func entrySanitizationBase(entryURL *domain.NormalizedURL, base *url.URL) string {
	if entryURL != nil {
		return entryURL.RedactedString()
	}

	if base == nil {
		return ""
	}

	credentialFreeBase := *base
	credentialFreeBase.User = nil

	return credentialFreeBase.String()
}

func buildEntry(
	guid *string,
	rawTitle string,
	description *string,
	content *string,
	entryURL *domain.NormalizedURL,
	publishedAt *time.Time,
) (domain.ParsedFeedEntry, bool) {
	title, normalizedDescription, normalizedContent := domain.NormalizeArticleValues(rawTitle, description, content)
	if guid == nil && entryURL == nil {
		if strings.TrimSpace(rawTitle) == "" && normalizedDescription == nil && normalizedContent == nil {
			return domain.ParsedFeedEntry{}, false
		}

		guid = fingerprintGUID(title, normalizedContent, normalizedDescription)
	}

	return domain.ParsedFeedEntry{
		GUID:        guid,
		URL:         entryURL,
		Title:       title,
		Description: normalizedDescription,
		Content:     normalizedContent,
		PublishedAt: publishedAt,
	}, true
}

func fingerprintGUID(title string, content, description *string) *string {
	var body string
	switch {
	case content != nil:
		body = *content
	case description != nil:
		body = *description
	}

	digest := sha256.Sum256([]byte(title + "\x00" + body))
	guid := hex.EncodeToString(digest[:])

	return &guid
}

const maxEntryGUIDBytes = 2048

func entryGUID(raw string) *string {
	guid := strings.TrimSpace(raw)
	if guid == "" || len(guid) > maxEntryGUIDBytes {
		return nil
	}

	return &guid
}

func guidEntryURL(guid *string) *domain.NormalizedURL {
	if guid == nil {
		return nil
	}

	parsed, err := url.Parse(*guid)
	if err != nil || parsed.Host == "" {
		return nil
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil
	}

	entryURL, err := domain.ParseNormalizedURL(*guid, domain.ErrFeedUrlInvalid)
	if err != nil {
		return nil
	}

	return &entryURL
}

func normalizedEntryURL(base *url.URL, rawURL string) *domain.NormalizedURL {
	resolved, ok := resolveWithBase(base, rawURL)
	if !ok {
		return nil
	}

	entryURL, err := domain.ParseNormalizedURL(resolved.String(), domain.ErrFeedUrlInvalid)
	if err != nil {
		return nil
	}

	return &entryURL
}

func logSkippedEntry(entryURL *domain.NormalizedURL, err error) {
	attrs := []slog.Attr{slog.String("error", domain.SanitizeErrorText(err.Error()))}
	if entryURL != nil {
		attrs = append(attrs, slog.String("url", entryURL.RedactedString()))
	}

	slog.LogAttrs(context.Background(), slog.LevelWarn, "skipping feed entry with invalid html", attrs...)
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
