package content

import (
	"net/url"
	"strings"

	"github.com/eternasuno/lantern/internal/domain"
)

func buildFeedHeader(rawTitle, rawDescription string, base *url.URL, budget *byteBudget) (domain.ParsedFeed, error) {
	title := feedTitle(rawTitle, base)
	description := optionalText(rawDescription)

	if !budget.consume(len(title)) {
		return domain.ParsedFeed{}, errFeedBudgetExceeded
	}

	if description != nil && !budget.consume(len(*description)) {
		return domain.ParsedFeed{}, errFeedBudgetExceeded
	}

	return domain.ParsedFeed{Title: title, Description: description}, nil
}

func feedTitle(rawTitle string, base *url.URL) string {
	title := strings.TrimSpace(rawTitle)
	if title != "" {
		return title
	}

	if base != nil {
		if host := strings.ToLower(base.Host); host != "" {
			return host
		}
	}

	return untitledFeedTitle
}

func optionalText(raw string) *string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}

	return &trimmed
}

const maxFeedURLBytes = 2048

func feedURLCandidate(base *url.URL, candidates ...string) *string {
	for _, raw := range candidates {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || len(trimmed) > maxFeedURLBytes {
			continue
		}

		resolved, err := base.Parse(trimmed)
		if err != nil {
			continue
		}

		normalized, err := domain.ParseNormalizedURL(resolved.String(), domain.ErrFeedParserError)
		if err != nil || normalized.HasCredentials() || len(normalized.Raw()) > maxFeedURLBytes {
			continue
		}

		candidate := normalized.Raw()

		return &candidate
	}

	return nil
}
