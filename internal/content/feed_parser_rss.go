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
		return domain.ParsedFeed{}, err
	}

	isRDF := strings.EqualFold(root, "RDF") || feed.Version == "1.0"
	parsed, err := buildFeedHeader(rssTitle(feed.Title, feed.DublinCoreExt), feed.Description, base, budget)
	if err != nil {
		return domain.ParsedFeed{}, err
	}

	parsed.Entries, err = p.parseRSSItems(feed.Items, base, isRDF, budget)
	if err != nil {
		return domain.ParsedFeed{}, err
	}

	parsed.SiteURL = feedURLCandidate(base, feed.Link)
	if feed.Image != nil {
		parsed.IconURL = feedURLCandidate(base, feed.Image.URL)
	}

	return parsed, nil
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

		guid, entryURL := rssEntryGUIDAndURL(base, item)

		var err error
		entries, err = p.appendBudgetedEntry(
			entries,
			guid,
			entryURL,
			base,
			rssTitle(item.Title, item.DublinCoreExt),
			rssPublishedAt(item, isRDF),
			item.Description,
			func() string { return item.Content },
			budget,
		)
		if err != nil {
			return nil, err
		}
	}

	return entries, nil
}

func rssEntryGUIDAndURL(base *url.URL, item *rss.Item) (*string, *domain.NormalizedURL) {
	var guid *string
	if item.GUID != nil {
		guid = entryGUID(item.GUID.Value)
	}

	permalinkAllowed := item.GUID == nil || !strings.EqualFold(strings.TrimSpace(item.GUID.IsPermalink), "false")
	entryURL := normalizedEntryURL(base, item.Link)
	if entryURL == nil && permalinkAllowed {
		entryURL = guidEntryURL(guid)
	}

	return guid, entryURL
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
