package content

import (
	"bytes"
	"net/url"
	"strings"
	"time"

	"github.com/mmcdole/gofeed/rss"

	"github.com/eternasuno/lantern/internal/domain"
)

func (p *Parser) parseRSSFeed(payload []byte, base *url.URL, root string, budget *byteBudget) (domain.ParsedFeed, error) {
	feed, err := (&rss.Parser{}).Parse(bytes.NewReader(payload))
	if err != nil {
		return domain.ParsedFeed{}, domain.NewError(domain.ErrFeedParserError, err)
	}

	isRDF := strings.EqualFold(root, "RDF") || feed.Version == "1.0"
	title := feedTitle(rssFeedTitle(feed), base)
	description := optionalText(feed.Description)

	if err := consumeFeedHeader(title, description, budget); err != nil {
		return domain.ParsedFeed{}, domain.NewError(domain.ErrFeedParserError, err)
	}

	entries, err := p.parseRSSItems(feed.Items, base, isRDF, budget)
	if err != nil {
		return domain.ParsedFeed{}, domain.NewError(domain.ErrFeedParserError, err)
	}

	return domain.ParsedFeed{
		Title:       title,
		Description: description,
		SiteURL:     feedURLCandidate(base, feed.Link),
		IconURL:     feedURLCandidate(base, rssFeedIcon(feed)),
		Entries:     entries,
	}, nil
}

func (p *Parser) parseRSSItems(
	items []*rss.Item,
	base *url.URL,
	isRDF bool,
	budget *byteBudget,
) ([]domain.ParsedFeedEntry, error) {
	entries := make([]domain.ParsedFeedEntry, 0, len(items))

	for _, item := range items {
		if item == nil {
			continue
		}

		entryURL, ok := normalizedEntryURL(base, item.Link)
		if !ok {
			continue
		}

		entry, keep, err := buildBudgetedEntry(
			entryURL,
			rssItemTitle(item),
			rssPublishedAt(item, isRDF),
			func() (*string, error) {
				return p.sanitizeOptional(item.Description, entryURL.RedactedString(), budget)
			},
			func() (*string, error) {
				return p.sanitizeOptional(item.Content, entryURL.RedactedString(), budget)
			},
			budget,
		)
		if err != nil {
			return nil, err
		}

		if keep {
			entries = append(entries, entry)
		}
	}

	return entries, nil
}

func rssPublishedAt(item *rss.Item, isRDF bool) *time.Time {
	if !isRDF {
		return utcOptional(item.PubDateParsed)
	}

	if item.DublinCoreExt == nil || len(item.DublinCoreExt.Date) == 0 {
		return nil
	}

	return parseDate(item.DublinCoreExt.Date[0])
}

func rssFeedTitle(feed *rss.Feed) string {
	if strings.TrimSpace(feed.Title) != "" {
		return feed.Title
	}

	if feed.DublinCoreExt != nil && len(feed.DublinCoreExt.Title) > 0 {
		return feed.DublinCoreExt.Title[0]
	}

	return ""
}

func rssItemTitle(item *rss.Item) string {
	if strings.TrimSpace(item.Title) != "" {
		return item.Title
	}

	if item.DublinCoreExt != nil && len(item.DublinCoreExt.Title) > 0 {
		return item.DublinCoreExt.Title[0]
	}

	return ""
}

func rssFeedIcon(feed *rss.Feed) string {
	if feed.Image == nil {
		return ""
	}

	return feed.Image.URL
}
