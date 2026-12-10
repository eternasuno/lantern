package content

import (
	"bytes"
	"cmp"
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
		SiteURL:     feedURLCandidate(base, atomSiteHref(feed.Links)),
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

		guid := entryGUID(entry.ID)
		entryURL, ok := atomEntryURL(base, entry.Links, guid)
		if !ok {
			continue
		}

		item, keep, err := p.buildBudgetedEntry(
			guid,
			entryURL,
			entry.Title,
			utcOptional(entry.PublishedParsed),
			atomTextHTML(entry.Summary, attrTypeAt(scan.summaryTypes, index)),
			func() string {
				return atomContentHTML(entry.Content, attrTypeAt(scan.contentTypes, index))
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

func atomTextHTML(value string, textType string) string {
	switch strings.ToLower(strings.TrimSpace(textType)) {
	case "", "text", "text/plain":
		return html.EscapeString(value)
	default:
		return value
	}
}

func atomContentHTML(content *atom.Content, contentType string) string {
	if content == nil || strings.TrimSpace(content.Src) != "" {
		return ""
	}

	return atomTextHTML(content.Value, contentType)
}

func atomEntryURL(base *url.URL, links []*atom.Link, guid *string) (domain.NormalizedURL, bool) {
	for rank := atomHTMLAlternate; rank <= atomOtherAlternate; rank++ {
		for _, link := range links {
			if atomAlternateRank(link) != rank {
				continue
			}

			if entryURL, ok := normalizedEntryURL(base, link.Href); ok {
				return entryURL, true
			}
		}
	}

	return guidEntryURL(guid)
}

func atomSiteHref(links []*atom.Link) string {
	var untyped, other string
	for _, link := range links {
		switch atomAlternateRank(link) {
		case atomHTMLAlternate:
			return link.Href
		case atomUntypedAlternate:
			untyped = cmp.Or(untyped, link.Href)
		case atomOtherAlternate:
			other = cmp.Or(other, link.Href)
		}
	}

	return cmp.Or(untyped, other)
}

const (
	atomNotAlternate = iota
	atomHTMLAlternate
	atomUntypedAlternate
	atomOtherAlternate
)

func atomAlternateRank(link *atom.Link) int {
	if link == nil || strings.TrimSpace(link.Href) == "" || !isAlternateLink(link) {
		return atomNotAlternate
	}

	switch {
	case strings.EqualFold(link.Type, "text/html"):
		return atomHTMLAlternate
	case strings.TrimSpace(link.Type) == "":
		return atomUntypedAlternate
	default:
		return atomOtherAlternate
	}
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
