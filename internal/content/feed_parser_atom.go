package content

import (
	"bytes"
	"html"
	"net/url"
	"strings"

	"github.com/mmcdole/gofeed/atom"

	"github.com/eternasuno/lantern/internal/domain"
)

func (p *Parser) parseAtomFeed(payload []byte, base *url.URL, scan payloadScan, budget *byteBudget) (domain.ParsedFeed, error) {
	feed, err := (&atom.Parser{}).Parse(bytes.NewReader(payload))
	if err != nil {
		return domain.ParsedFeed{}, domain.NewError(domain.ErrFeedParserError, err)
	}

	title := feedTitle(feed.Title, base)
	description := optionalText(feed.Subtitle)

	if err := consumeFeedHeader(title, description, budget); err != nil {
		return domain.ParsedFeed{}, domain.NewError(domain.ErrFeedParserError, err)
	}

	entries, err := p.parseAtomEntries(feed.Entries, scan, base, budget)
	if err != nil {
		return domain.ParsedFeed{}, domain.NewError(domain.ErrFeedParserError, err)
	}

	return domain.ParsedFeed{
		Title:       title,
		Description: description,
		SiteURL:     feedURLCandidate(base, atomAlternateHref(feed.Links)),
		IconURL:     feedURLCandidate(base, feed.Icon, feed.Logo),
		Entries:     entries,
	}, nil
}

func (p *Parser) parseAtomEntries(
	entries []*atom.Entry,
	scan payloadScan,
	base *url.URL,
	budget *byteBudget,
) ([]domain.ParsedFeedEntry, error) {
	parsed := make([]domain.ParsedFeedEntry, 0, len(entries))

	for index, entry := range entries {
		if entry == nil {
			continue
		}

		entryURL, ok := normalizedEntryURL(base, atomAlternateHref(entry.Links))
		if !ok {
			continue
		}

		item, keep, err := buildBudgetedEntry(
			entryURL,
			entry.Title,
			utcOptional(entry.PublishedParsed),
			func() (*string, error) {
				return p.atomSummary(entry.Summary, attrTypeAt(scan.summaryTypes, index), entryURL.RedactedString(), budget)
			},
			func() (*string, error) {
				return p.atomContent(entry.Content, attrTypeAt(scan.contentTypes, index), entryURL.RedactedString(), budget)
			},
			budget,
		)
		if err != nil {
			return nil, err
		}

		if keep {
			parsed = append(parsed, item)
		}
	}

	return parsed, nil
}

func (p *Parser) atomSummary(summary string, summaryType string, baseURL string, budget *byteBudget) (*string, error) {
	if strings.TrimSpace(summary) == "" {
		return nil, nil
	}

	value := summary
	switch strings.ToLower(strings.TrimSpace(summaryType)) {
	case "", "text", "text/plain":
		value = html.EscapeString(summary)
	}

	return p.sanitizeOptional(value, baseURL, budget)
}

func (p *Parser) atomContent(content *atom.Content, contentType string, baseURL string, budget *byteBudget) (*string, error) {
	if content == nil || strings.TrimSpace(content.Src) != "" {
		return nil, nil
	}

	if strings.TrimSpace(content.Value) == "" {
		return nil, nil
	}

	value := content.Value
	switch strings.ToLower(strings.TrimSpace(contentType)) {
	case "", "text", "text/plain":
		value = html.EscapeString(value)
	}

	return p.sanitizeOptional(value, baseURL, budget)
}

func atomAlternateHref(links []*atom.Link) string {
	if href := findAlternateHref(links, func(linkType string) bool {
		return strings.EqualFold(linkType, "text/html")
	}); href != "" {
		return href
	}

	if href := findAlternateHref(links, func(linkType string) bool {
		return strings.TrimSpace(linkType) == ""
	}); href != "" {
		return href
	}

	return findAlternateHref(links, func(string) bool { return true })
}

func findAlternateHref(links []*atom.Link, matchType func(string) bool) string {
	for _, link := range links {
		if isMatchingAlternateLink(link, matchType) {
			return link.Href
		}
	}

	return ""
}

func isMatchingAlternateLink(link *atom.Link, matchType func(string) bool) bool {
	if link == nil || strings.TrimSpace(link.Href) == "" || !isAlternateLink(link) {
		return false
	}

	return matchType(link.Type)
}

func isAlternateLink(link *atom.Link) bool {
	rel := strings.TrimSpace(link.Rel)

	return rel == "" || strings.EqualFold(rel, "alternate")
}

func attrTypeAt(types []string, index int) string {
	if index < 0 || index >= len(types) {
		return ""
	}

	return types[index]
}
