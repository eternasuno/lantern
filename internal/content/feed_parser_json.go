package content

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/url"
	"strings"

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
	items []*jsonFeedItem,
	base *url.URL,
	budget *byteBudget,
) ([]domain.ParsedFeedEntry, error) {
	entries := make([]domain.ParsedFeedEntry, 0, len(items))

	for _, item := range items {
		guid := jsonItemGUID(item.ID)
		entryURL := normalizedEntryURL(base, item.URL)
		if entryURL == nil {
			entryURL = guidEntryURL(guid)
		}

		entry, keep, err := p.buildBudgetedEntry(
			guid,
			entryURL,
			base,
			item.Title,
			parseDate(item.DatePublished),
			html.EscapeString(item.Summary),
			func() string { return jsonItemContentHTML(item) },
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

func jsonItemGUID(id json.RawMessage) *string {
	raw := bytes.TrimSpace(id)
	if len(raw) == 0 {
		return nil
	}

	switch raw[0] {
	case '"':
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil
		}

		return entryGUID(value)
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return entryGUID(string(raw))
	default:
		return nil
	}
}

func jsonItemContentHTML(item *jsonFeedItem) string {
	if strings.TrimSpace(item.ContentHTML) != "" {
		return item.ContentHTML
	}

	return html.EscapeString(item.ContentText)
}

type jsonFeedItem struct {
	ID            json.RawMessage `json:"id"`
	URL           string          `json:"url"`
	Title         string          `json:"title"`
	DatePublished string          `json:"date_published"`
	Summary       string          `json:"summary"`
	ContentHTML   string          `json:"content_html"`
	ContentText   string          `json:"content_text"`
}

type jsonFeed struct {
	Version     string
	Title       string
	Description string
	HomePageURL string
	Favicon     string
	Icon        string
	Items       []*jsonFeedItem
	seenItems   bool
}

func decodeJSONFeed(r io.Reader, maxItems int) (jsonFeed, error) {
	decoder := json.NewDecoder(r)

	if err := expectJSONDelimiter(decoder, '{', "json feed must be an object"); err != nil {
		return jsonFeed{}, err
	}

	var state jsonFeed
	for decoder.More() {
		key, err := readJSONObjectKey(decoder)
		if err != nil {
			return jsonFeed{}, err
		}

		if err := decodeJSONFeedField(decoder, &state, key, maxItems); err != nil {
			return jsonFeed{}, err
		}
	}

	if err := expectJSONDelimiter(decoder, '}', "unexpected end of json feed object"); err != nil {
		return jsonFeed{}, err
	}

	if err := validateJSONFeedTrailer(decoder, state.Version); err != nil {
		return jsonFeed{}, err
	}

	return state, nil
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

func decodeJSONFeedField(decoder *json.Decoder, state *jsonFeed, key string, maxItems int) error {
	switch key {
	case "version":
		return decoder.Decode(&state.Version)
	case "title":
		return decoder.Decode(&state.Title)
	case "description":
		return decoder.Decode(&state.Description)
	case "icon":
		return decodeJSONFeedString(decoder, &state.Icon)
	case "favicon":
		return decodeJSONFeedString(decoder, &state.Favicon)
	case "home_page_url":
		return decodeJSONFeedString(decoder, &state.HomePageURL)
	case "items":
		if state.seenItems {
			return errors.New("duplicate json feed items key")
		}

		state.seenItems = true

		items, err := decodeJSONFeedItems(decoder, maxItems)
		if err != nil {
			return err
		}

		state.Items = items

		return nil
	default:
		return skipJSONValue(decoder, 0)
	}
}

func decodeJSONFeedItems(decoder *json.Decoder, maxItems int) ([]*jsonFeedItem, error) {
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

	var items []*jsonFeedItem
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

func decodeJSONItem(decoder *json.Decoder, index int) (*jsonFeedItem, error) {
	var item *jsonFeedItem
	if err := decoder.Decode(&item); err != nil {
		return nil, err
	}

	if item == nil {
		return nil, fmt.Errorf("JSON feed items[%d] must not be null", index)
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
