package content

import (
	"bytes"
	"errors"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

const (
	untitledFeedTitle  = "Untitled"
	maxFeedItems       = 1000
	maxFeedOutputBytes = maxSanitizedHTMLBytes
	maxFeedXMLDepth    = 64
	maxFeedJSONDepth   = 64
)

var (
	utf8BOM               = []byte{0xEF, 0xBB, 0xBF}
	errFeedBudgetExceeded = errors.New("feed parse budget exceeded")
	dateLayouts           = []string{
		time.RFC3339,
		"2006-01-02T15:04:05Z0700",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
)

type feedSanitizer interface {
	sanitizeHTMLWithBudget(rawHTML, baseURL string, remaining int) (string, error)
}

type Parser struct {
	sanitizer feedSanitizer
}

type feedLimits struct {
	maxItems       int
	maxOutputBytes int
}

func NewFeedParser(sanitizer feedSanitizer) *Parser {
	return &Parser{sanitizer: sanitizer}
}

func (p *Parser) ParseFeed(body []byte, baseURL string) (domain.ParsedFeed, error) {
	return p.parseFeedWithLimits(body, baseURL, feedLimits{
		maxItems:       maxFeedItems,
		maxOutputBytes: maxFeedOutputBytes,
	})
}

func (p *Parser) parseFeedWithLimits(body []byte, baseURL string, limits feedLimits) (domain.ParsedFeed, error) {
	payload := bytes.TrimSpace(bytes.TrimPrefix(body, utf8BOM))
	if len(payload) == 0 {
		return domain.ParsedFeed{}, domain.NewError(domain.ErrFeedParserError, nil)
	}

	base := parseBaseURL(baseURL)

	var parsed domain.ParsedFeed
	var err error

	switch payload[0] {
	case '{':
		parsed, err = p.parseJSONFeedReader(bytes.NewReader(payload), base, limits)
	case '<':
		parsed, err = p.parseXMLFeed(payload, base, limits)
	default:
		err = errors.New("unsupported feed payload")
	}

	if err != nil {
		return domain.ParsedFeed{}, domain.NewError(domain.ErrFeedParserError, err)
	}

	return parsed, nil
}
