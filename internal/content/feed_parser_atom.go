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
		return domain.ParsedFeed{}, err
	}

	parsed, err := buildFeedHeader(feed.Title, feed.Subtitle, base, budget)
	if err != nil {
		return domain.ParsedFeed{}, err
	}

	parsed.Entries, err = p.parseAtomEntries(feed.Entries, scan, base, budget)
	if err != nil {
		return domain.ParsedFeed{}, err
	}

	parsed.SiteURL = feedURLCandidate(base, atomSiteHref(feed.Links))
	parsed.IconURL = feedURLCandidate(base, feed.Icon, feed.Logo)

	return parsed, nil
}

func (p *Parser) parseAtomEntries(
	entries []*atom.Entry,
	scan payloadScan,
	base *url.URL,
	budget *byteBudget,
) ([]domain.ParsedFeedEntry, error) {
	parsed := make([]domain.ParsedFeedEntry, 0, len(entries))

	for index, entry := range entries {
		guid := entryGUID(entry.ID)
		entryURL := atomEntryURL(base, entry.Links, guid)
		types := scan.entryTypesAt(index)

		var err error
		parsed, err = p.appendBudgetedEntry(
			parsed,
			guid,
			entryURL,
			base,
			entry.Title,
			utcOptional(entry.PublishedParsed),
			atomTextHTML(entry.Summary, types.summary),
			func() string {
				return atomContentHTML(entry.Content, types.content)
			},
			budget,
		)
		if err != nil {
			return nil, err
		}
	}

	return parsed, nil
}

func atomTextHTML(value string, textType string) string {
	mediaType, _, _ := strings.Cut(textType, ";")
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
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

func atomEntryURL(base *url.URL, links []*atom.Link, guid *string) *domain.NormalizedURL {
	for rank := atomHTMLAlternate; rank <= atomOtherAlternate; rank++ {
		for _, link := range links {
			if atomAlternateRank(link) != rank {
				continue
			}

			if entryURL := normalizedEntryURL(base, link.Href); entryURL != nil {
				return entryURL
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
	if strings.TrimSpace(link.Href) == "" || !isAlternateLink(link.Rel) {
		return atomNotAlternate
	}

	mediaType, _, _ := strings.Cut(link.Type, ";")
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "text/html":
		return atomHTMLAlternate
	case "":
		return atomUntypedAlternate
	default:
		return atomOtherAlternate
	}
}

func isAlternateLink(rel string) bool {
	rel = strings.TrimSpace(rel)

	return rel == "" || strings.EqualFold(rel, "alternate")
}

func (scan payloadScan) entryTypesAt(index int) atomEntryTypes {
	if index >= len(scan.entryTypes) {
		return atomEntryTypes{}
	}

	return scan.entryTypes[index]
}
