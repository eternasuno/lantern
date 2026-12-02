package content

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/url"
	"strings"

	gofeedjson "github.com/mmcdole/gofeed/json"

	"github.com/eternasuno/lantern/internal/domain"
)

func (p *Parser) parseJSONFeedReader(r io.Reader, base *url.URL, limits feedLimits) (domain.ParsedFeed, error) {
	feed, err := decodeJSONFeed(r, limits.maxItems)
	if err != nil {
		return domain.ParsedFeed{}, domain.NewError(domain.ErrFeedParserError, err)
	}

	budget := byteBudget{remaining: limits.maxOutputBytes}
	title := feedTitle(feed.Title, base)
	description := optionalText(feed.Description)

	if err := consumeFeedHeader(title, description, &budget); err != nil {
		return domain.ParsedFeed{}, domain.NewError(domain.ErrFeedParserError, err)
	}

	entries, err := p.parseJSONItems(feed.Items, base, &budget)
	if err != nil {
		return domain.ParsedFeed{}, domain.NewError(domain.ErrFeedParserError, err)
	}

	return domain.ParsedFeed{
		Title:       title,
		Description: description,
		SiteURL:     feedURLCandidate(base, feed.HomePageURL),
		IconURL:     feedURLCandidate(base, feed.Favicon, feed.Icon),
		Entries:     entries,
	}, nil
}

func (p *Parser) parseJSONItems(
	items []*gofeedjson.Item,
	base *url.URL,
	budget *byteBudget,
) ([]domain.ParsedFeedEntry, error) {
	entries := make([]domain.ParsedFeedEntry, 0, len(items))

	for _, item := range items {
		if item == nil {
			continue
		}

		entryURL, ok := normalizedEntryURL(base, item.URL)
		if !ok {
			continue
		}

		entry, keep, err := buildBudgetedEntry(
			entryURL,
			item.Title,
			parseDate(item.DatePublished),
			func() (*string, error) {
				return p.jsonItemDescription(item, entryURL.RedactedString(), budget)
			},
			func() (*string, error) {
				return p.jsonItemContent(item, entryURL.RedactedString(), budget)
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

func (p *Parser) jsonItemDescription(item *gofeedjson.Item, baseURL string, budget *byteBudget) (*string, error) {
	if strings.TrimSpace(item.Summary) == "" {
		return nil, nil
	}

	return p.sanitizeOptional(html.EscapeString(item.Summary), baseURL, budget)
}

func (p *Parser) jsonItemContent(item *gofeedjson.Item, baseURL string, budget *byteBudget) (*string, error) {
	if strings.TrimSpace(item.ContentHTML) != "" {
		return p.sanitizeOptional(item.ContentHTML, baseURL, budget)
	}

	if strings.TrimSpace(item.ContentText) != "" {
		return p.sanitizeOptional(html.EscapeString(item.ContentText), baseURL, budget)
	}

	return nil, nil
}

type jsonFeedDecodeState struct {
	feed      gofeedjson.Feed
	seenItems bool
}

func decodeJSONFeed(r io.Reader, maxItems int) (gofeedjson.Feed, error) {
	decoder := json.NewDecoder(r)

	if err := expectJSONDelimiter(decoder, '{', "json feed must be an object"); err != nil {
		return gofeedjson.Feed{}, err
	}

	var state jsonFeedDecodeState
	for decoder.More() {
		key, err := readJSONObjectKey(decoder)
		if err != nil {
			return gofeedjson.Feed{}, err
		}

		if err := decodeJSONFeedField(decoder, &state, key, maxItems); err != nil {
			return gofeedjson.Feed{}, err
		}
	}

	if err := expectJSONDelimiter(decoder, '}', "unexpected end of json feed object"); err != nil {
		return gofeedjson.Feed{}, err
	}

	if err := validateJSONFeedTrailer(decoder, state.feed.Version); err != nil {
		return gofeedjson.Feed{}, err
	}

	return state.feed, nil
}

func expectJSONDelimiter(decoder *json.Decoder, want json.Delim, mismatchMsg string) error {
	tok, err := decoder.Token()
	if err != nil {
		return err
	}

	if tok != want {
		return errors.New(mismatchMsg)
	}

	return nil
}

func readJSONObjectKey(decoder *json.Decoder) (string, error) {
	tok, err := decoder.Token()
	if err != nil {
		return "", err
	}

	key, ok := tok.(string)
	if !ok {
		return "", errors.New("json feed key must be a string")
	}

	return key, nil
}

func validateJSONFeedTrailer(decoder *json.Decoder, version string) error {
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("trailing data after json feed")
	}

	if !isSupportedJSONFeedVersion(version) {
		return errors.New("unsupported json feed version")
	}

	return nil
}

func isSupportedJSONFeedVersion(version string) bool {
	switch strings.ToLower(version) {
	case "https://jsonfeed.org/version/1",
		"https://jsonfeed.org/version/1.1",
		"http://jsonfeed.org/version/1",
		"http://jsonfeed.org/version/1.1":
		return true
	default:
		return false
	}
}

func decodeJSONFeedField(decoder *json.Decoder, state *jsonFeedDecodeState, key string, maxItems int) error {
	switch key {
	case "version":
		return decoder.Decode(&state.feed.Version)
	case "title":
		return decoder.Decode(&state.feed.Title)
	case "description":
		return decoder.Decode(&state.feed.Description)
	case "icon":
		return decodeJSONFeedString(decoder, &state.feed.Icon)
	case "favicon":
		return decodeJSONFeedString(decoder, &state.feed.Favicon)
	case "home_page_url":
		return decodeJSONFeedString(decoder, &state.feed.HomePageURL)
	case "authors":
		return validateJSONAuthors(decoder)
	case "items":
		if state.seenItems {
			return errors.New("duplicate json feed items key")
		}

		state.seenItems = true

		items, err := decodeJSONFeedItems(decoder, maxItems)
		if err != nil {
			return err
		}

		state.feed.Items = items

		return nil
	default:
		return skipJSONValue(decoder, 0)
	}
}

func validateJSONAuthors(decoder *json.Decoder) error {
	tok, err := decoder.Token()
	if err != nil {
		return err
	}

	if tok == nil {
		return nil
	}

	if tok != json.Delim('[') {
		return errors.New("json feed authors must be an array")
	}

	for i := 0; decoder.More(); i++ {
		var author *gofeedjson.Author
		if err := decoder.Decode(&author); err != nil {
			return err
		}

		if author == nil {
			return fmt.Errorf("gofeed: JSON feed authors[%d] must not be null", i)
		}
	}

	return expectJSONDelimiter(decoder, ']', "unexpected end of json feed authors")
}

func decodeJSONFeedItems(decoder *json.Decoder, maxItems int) ([]*gofeedjson.Item, error) {
	tok, err := decoder.Token()
	if err != nil {
		return nil, err
	}

	if tok == nil {
		return nil, nil
	}

	if tok != json.Delim('[') {
		return nil, errors.New("json feed items must be an array")
	}

	var items []*gofeedjson.Item
	for decoder.More() {
		if len(items) >= maxItems {
			return nil, fmt.Errorf("feed item count exceeds limit %d", maxItems)
		}

		item, err := decodeJSONItem(decoder, len(items))
		if err != nil {
			return nil, err
		}

		items = append(items, item)
	}

	if err := expectJSONDelimiter(decoder, ']', "unexpected end of json feed items"); err != nil {
		return nil, err
	}

	return items, nil
}

func decodeJSONItem(decoder *json.Decoder, index int) (*gofeedjson.Item, error) {
	var item *gofeedjson.Item
	if err := decoder.Decode(&item); err != nil {
		return nil, err
	}

	if item == nil {
		return nil, fmt.Errorf("gofeed: JSON feed items[%d] must not be null", index)
	}

	for j, author := range item.Authors {
		if author == nil {
			return nil, fmt.Errorf("gofeed: JSON feed items[%d].authors[%d] must not be null", index, j)
		}
	}

	return item, nil
}

func skipJSONValue(decoder *json.Decoder, depth int) error {
	for {
		tok, err := decoder.Token()
		if err != nil {
			return err
		}

		done, err := advanceJSONSkipDepth(tok, &depth)
		if err != nil || done {
			return err
		}
	}
}

func advanceJSONSkipDepth(tok json.Token, depth *int) (bool, error) {
	delim, ok := tok.(json.Delim)
	if !ok {
		return *depth == 0, nil
	}

	switch delim {
	case '{', '[':
		*depth++
		if *depth > maxFeedJSONDepth {
			return false, fmt.Errorf("json nesting depth exceeds limit %d", maxFeedJSONDepth)
		}

		return false, nil
	case '}', ']':
		*depth--
		if *depth < 0 {
			return false, errors.New("unexpected json delimiter")
		}

		return *depth == 0, nil
	default:
		return false, errors.New("unexpected json delimiter")
	}
}

func decodeJSONFeedString(decoder *json.Decoder, target *string) error {
	tok, err := decoder.Token()
	if err != nil {
		return err
	}

	switch value := tok.(type) {
	case string:
		*target = value
	case json.Delim:
		depth := 0
		if _, err := advanceJSONSkipDepth(tok, &depth); err != nil {
			return err
		}

		return skipJSONValue(decoder, depth)
	}

	return nil
}
