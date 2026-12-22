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

// gofeed copies xml:base into every relative URL before the output budget applies, so
// memory grows with payload size times base length. This bounds that product.
const maxXMLBaseExpansion = 1 << 30

type payloadScan struct {
	root       string
	entryTypes []atomEntryTypes
}

type atomEntryTypes struct {
	summary string
	content string
}

func (p *Parser) parseXMLFeed(payload []byte, base *url.URL, limits feedLimits) (domain.ParsedFeed, error) {
	feedType := gofeed.DetectFeedType(bytes.NewReader(payload))
	if feedType != gofeed.FeedTypeRSS && feedType != gofeed.FeedTypeAtom {
		return domain.ParsedFeed{}, errors.New("unsupported feed format")
	}

	scan, err := validateXMLPayload(payload, limits.maxItems)
	if err != nil {
		return domain.ParsedFeed{}, err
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
	payloadBytes int
	itemCount    int
	depth        int
	baseLengths  [maxFeedXMLDepth + 1]int
	inChannel    bool
	inEntry      bool
	summaryFound bool
	contentFound bool
}

func validateXMLPayload(payload []byte, maxItems int) (payloadScan, error) {
	decoder := xml.NewDecoder(bytes.NewReader(payload))
	decoder.CharsetReader = charset.NewReaderLabel
	validator := xmlPayloadValidator{maxItems: maxItems, payloadBytes: len(payload)}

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
		v.handleEnd()
	case xml.CharData:
		if v.depth == 0 && strings.TrimSpace(string(typed)) != "" {
			return errors.New("content outside root element")
		}
	}

	return nil
}

func (v *xmlPayloadValidator) handleStart(element xml.StartElement) error {
	if err := v.enterElement(element); err != nil {
		return err
	}

	if strings.EqualFold(v.scan.root, "feed") {
		return v.trackAtomEntry(element)
	}

	if v.depth == 2 && strings.EqualFold(element.Name.Local, "channel") {
		v.inChannel = true
	}

	if (v.depth == 2 || (v.depth == 3 && v.inChannel)) && strings.EqualFold(element.Name.Local, "item") {
		return v.countFeedItem()
	}

	return nil
}

func (v *xmlPayloadValidator) countFeedItem() error {
	v.itemCount++
	if v.itemCount > v.maxItems {
		return fmt.Errorf("feed item count exceeds limit %d", v.maxItems)
	}

	return nil
}

func (v *xmlPayloadValidator) enterElement(element xml.StartElement) error {
	if v.depth == maxFeedXMLDepth {
		return fmt.Errorf("xml nesting depth exceeds limit %d", maxFeedXMLDepth)
	}

	baseLen := v.baseLengths[v.depth]
	for _, attr := range element.Attr {
		if attr.Name.Local != "base" || (attr.Name.Space != "http://www.w3.org/XML/1998/namespace" && attr.Name.Space != "xml") {
			continue
		}

		baseLen += len(attr.Value)
		if baseLen*v.payloadBytes > maxXMLBaseExpansion {
			return errors.New("xml:base is too long for the feed size")
		}
	}

	v.depth++
	v.baseLengths[v.depth] = baseLen
	if v.depth == 1 {
		return v.validateRootElement(element.Name.Local)
	}

	return nil
}

func (v *xmlPayloadValidator) trackAtomEntry(element xml.StartElement) error {
	if v.depth == 2 && isAtomElement(element.Name, "entry") {
		if err := v.countFeedItem(); err != nil {
			return err
		}

		v.inEntry = true
		v.summaryFound = false
		v.contentFound = false
		v.scan.entryTypes = append(v.scan.entryTypes, atomEntryTypes{})

		return nil
	}

	if !v.inEntry || v.depth != 3 {
		return nil
	}

	types := &v.scan.entryTypes[len(v.scan.entryTypes)-1]
	switch {
	case !v.summaryFound && isAtomElement(element.Name, "summary"):
		types.summary = xmlTypeAttribute(element)
		v.summaryFound = true
	case !v.contentFound && isAtomElement(element.Name, "content"):
		types.content = xmlTypeAttribute(element)
		v.contentFound = true
	}

	return nil
}

func (v *xmlPayloadValidator) handleEnd() {
	if v.depth == 2 {
		v.inChannel = false
		v.inEntry = false
	}

	v.depth--
}

func isAtomElement(name xml.Name, local string) bool {
	if !strings.EqualFold(name.Local, local) {
		return false
	}

	space := strings.TrimSpace(name.Space)

	return space == "" || space == "http://www.w3.org/2005/Atom" || space == "http://purl.org/atom/ns#"
}

func (v *xmlPayloadValidator) validateRootElement(name string) error {
	if v.scan.root != "" {
		return errors.New("multiple xml root elements")
	}

	switch strings.ToLower(name) {
	case "rss", "rdf", "feed":
		v.scan.root = name

		return nil
	}

	return fmt.Errorf("unsupported xml root element %q", name)
}

func xmlTypeAttribute(element xml.StartElement) string {
	for _, attr := range element.Attr {
		if attr.Name.Space == "" && attr.Name.Local == "type" {
			return attr.Value
		}
	}

	return ""
}
