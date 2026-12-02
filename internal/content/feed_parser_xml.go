package content

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/mmcdole/gofeed"
	"golang.org/x/net/html/charset"

	"github.com/eternasuno/lantern/internal/domain"
)

type payloadScan struct {
	root         string
	summaryTypes []string
	contentTypes []string
}

func (p *Parser) parseXMLFeed(payload []byte, base *url.URL, limits feedLimits) (domain.ParsedFeed, error) {
	feedType := gofeed.DetectFeedType(bytes.NewReader(payload))
	if feedType != gofeed.FeedTypeRSS && feedType != gofeed.FeedTypeAtom {
		return domain.ParsedFeed{}, domain.NewError(domain.ErrFeedParserError, errors.New("unsupported feed format"))
	}

	scan, err := validateXMLPayload(payload, limits.maxItems)
	if err != nil {
		return domain.ParsedFeed{}, domain.NewError(domain.ErrFeedParserError, err)
	}

	budget := byteBudget{remaining: limits.maxOutputBytes}
	if feedType == gofeed.FeedTypeRSS {
		return p.parseRSSFeed(payload, base, scan.root, &budget)
	}

	return p.parseAtomFeed(payload, base, scan, &budget)
}

type xmlPayloadValidator struct {
	scan         payloadScan
	maxItems     int
	itemCount    int
	depth        int
	inChannel    bool
	entryDepth   int
	summaryFound bool
	contentFound bool
}

func validateXMLPayload(payload []byte, maxItems int) (payloadScan, error) {
	decoder := xml.NewDecoder(bytes.NewReader(payload))
	decoder.CharsetReader = charset.NewReaderLabel
	validator := xmlPayloadValidator{maxItems: maxItems}

	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return validator.finish()
		}

		if err != nil {
			return payloadScan{}, err
		}

		if err := validator.handleToken(token); err != nil {
			return payloadScan{}, err
		}
	}
}

func (v *xmlPayloadValidator) finish() (payloadScan, error) {
	if v.depth != 0 {
		return payloadScan{}, errors.New("truncated xml feed")
	}

	if v.scan.root == "" {
		return payloadScan{}, errors.New("missing xml root element")
	}

	return v.scan, nil
}

func (v *xmlPayloadValidator) handleToken(token xml.Token) error {
	switch typed := token.(type) {
	case xml.StartElement:
		return v.handleStart(typed)
	case xml.EndElement:
		return v.handleEnd()
	case xml.CharData:
		if v.depth == 0 && strings.TrimSpace(string(typed)) != "" {
			return errors.New("content outside root element")
		}
	}

	return nil
}

func (v *xmlPayloadValidator) handleStart(element xml.StartElement) error {
	if v.depth == 0 {
		if err := v.setRoot(element.Name.Local); err != nil {
			return err
		}
	}

	v.depth++
	if v.depth > maxFeedXMLDepth {
		return fmt.Errorf("xml nesting depth exceeds limit %d", maxFeedXMLDepth)
	}

	if err := v.countFeedItem(element); err != nil {
		return err
	}

	if v.isRSSChannel(element) {
		v.inChannel = true
	}

	v.trackAtomEntry(element)

	return nil
}

func (v *xmlPayloadValidator) countFeedItem(element xml.StartElement) error {
	if !v.isFeedItem(element) {
		return nil
	}

	v.itemCount++
	if v.itemCount > v.maxItems {
		return fmt.Errorf("feed item count exceeds limit %d", v.maxItems)
	}

	return nil
}

func (v *xmlPayloadValidator) isFeedItem(element xml.StartElement) bool {
	if strings.EqualFold(v.scan.root, "feed") {
		return v.isNewAtomEntry(element)
	}

	if !strings.EqualFold(element.Name.Local, "item") {
		return false
	}

	return v.depth == 2 || (v.depth == 3 && v.inChannel)
}

func (v *xmlPayloadValidator) isRSSChannel(element xml.StartElement) bool {
	return !strings.EqualFold(v.scan.root, "feed") && v.depth == 2 && strings.EqualFold(element.Name.Local, "channel")
}

func (v *xmlPayloadValidator) setRoot(name string) error {
	if v.scan.root != "" {
		return errors.New("multiple xml root elements")
	}

	if err := validateRootElement(name); err != nil {
		return err
	}

	v.scan.root = name

	return nil
}

func (v *xmlPayloadValidator) trackAtomEntry(element xml.StartElement) {
	if v.isNewAtomEntry(element) {
		v.entryDepth = v.depth
		v.summaryFound = false
		v.contentFound = false
		v.scan.summaryTypes = append(v.scan.summaryTypes, "")
		v.scan.contentTypes = append(v.scan.contentTypes, "")

		return
	}

	if v.isEntrySummary(element) {
		v.scan.summaryTypes[len(v.scan.summaryTypes)-1] = xmlAttributeValue(element, "type")
		v.summaryFound = true

		return
	}

	if v.isEntryContent(element) {
		v.scan.contentTypes[len(v.scan.contentTypes)-1] = xmlAttributeValue(element, "type")
		v.contentFound = true
	}
}

func (v *xmlPayloadValidator) isNewAtomEntry(element xml.StartElement) bool {
	return strings.EqualFold(v.scan.root, "feed") && v.depth == 2 && v.entryDepth == 0 && isAtomElement(element.Name, "entry")
}

func (v *xmlPayloadValidator) isEntrySummary(element xml.StartElement) bool {
	return v.entryDepth == 2 && v.depth == 3 && !v.summaryFound && isAtomElement(element.Name, "summary")
}

func (v *xmlPayloadValidator) isEntryContent(element xml.StartElement) bool {
	return v.entryDepth == 2 && v.depth == 3 && !v.contentFound && isAtomElement(element.Name, "content")
}

func (v *xmlPayloadValidator) handleEnd() error {
	if v.depth == 0 {
		return errors.New("unexpected closing element")
	}

	if v.depth == 2 {
		v.inChannel = false
	}

	if v.depth == v.entryDepth {
		v.entryDepth = 0
	}

	v.depth--

	return nil
}

func isAtomElement(name xml.Name, local string) bool {
	if !strings.EqualFold(name.Local, local) {
		return false
	}

	space := strings.TrimSpace(name.Space)

	return space == "" || space == "http://www.w3.org/2005/Atom" || space == "http://purl.org/atom/ns#"
}

func validateRootElement(name string) error {
	switch strings.ToLower(name) {
	case "rss", "rdf", "feed":
		return nil
	}

	return fmt.Errorf("unsupported xml root element %q", name)
}

func xmlAttributeValue(element xml.StartElement, key string) string {
	for _, attr := range element.Attr {
		if attr.Name.Space == "" && attr.Name.Local == key {
			return attr.Value
		}
	}

	return ""
}
