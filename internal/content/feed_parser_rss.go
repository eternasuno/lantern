package content

import (
	"bytes"
	"net/url"
	"strings"
	"time"

	"github.com/mmcdole/gofeed/extensions"
	"github.com/mmcdole/gofeed/rss"

	"github.com/eternasuno/lantern/internal/domain"
)

func (p *Parser) parseRSSFeed(payload []byte, base *url.URL, root string, budget *byteBudget) (domain.ParsedFeed, error) {
	feed, err := (&rss.Parser{}).Parse(bytes.NewReader(payload))
	if err != nil {
		return domain.ParsedFeed{}, domain.NewError(domain.ErrFeedParserError, err)
	}

	isRDF := strings.EqualFold(root, "RDF") || feed.Version == "1.0"
	title := feedTitle(rssTitle(feed.Title, feed.DublinCoreExt), base)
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

		guid, entryURL, ok := rssEntryGUIDAndURL(base, item)
		if !ok {
			continue
		}

		entry, keep, err := p.buildBudgetedEntry(
			guid,
			entryURL,
			rssTitle(item.Title, item.DublinCoreExt),
			rssPublishedAt(item, isRDF),
			item.Description,
			func() string { return item.Content },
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

func rssEntryGUIDAndURL(base *url.URL, item *rss.Item) (*string, domain.NormalizedURL, bool) {
	var guid *string
	if item.GUID != nil {
		guid = entryGUID(item.GUID.Value)
	}

	permalinkAllowed := item.GUID == nil || !strings.EqualFold(strings.TrimSpace(item.GUID.IsPermalink), "false")
	entryURL, ok := normalizedEntryURL(base, item.Link)
	if !ok && permalinkAllowed {
		entryURL, ok = guidEntryURL(guid)
	}

	return guid, entryURL, ok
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

func rssTitle(title string, dublinCore *ext.DublinCoreExtension) string {
	if strings.TrimSpace(title) != "" {
		return title
	}

	if dublinCore != nil && len(dublinCore.Title) > 0 {
		return dublinCore.Title[0]
	}

	return ""
}

func rssFeedIcon(feed *rss.Feed) string {
	if feed.Image == nil {
		return ""
	}

	return feed.Image.URL
}
