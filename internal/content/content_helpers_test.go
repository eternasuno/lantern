package content

import (
	"errors"
	"github.com/eternasuno/lantern/internal/domain"
	"strings"
	"testing"
	"time"
)

func requireErrorCode(t *testing.T, err error, want domain.ErrorCode) {
	t.Helper()

	var domainErr *domain.DomainError
	if !errors.As(err, &domainErr) {
		t.Fatalf("expected *domain.DomainError, got %v", err)
	}

	if domainErr.Code != want {
		t.Fatalf("expected code %s, got %s", want, domainErr.Code)
	}
}

func requireContains(t *testing.T, value string, want string) {
	t.Helper()

	if !strings.Contains(value, want) {
		t.Fatalf("expected %q to contain %q", value, want)
	}
}

func requireNotContains(t *testing.T, value string, unwanted string) {
	t.Helper()

	if strings.Contains(value, unwanted) {
		t.Fatalf("expected %q to not contain %q", value, unwanted)
	}
}

func requireTime(t *testing.T, got *time.Time, want string) {
	t.Helper()

	if got == nil {
		t.Fatalf("expected published time %s, got none", want)
	}

	expected, err := time.Parse(time.RFC3339, want)
	if err != nil {
		t.Fatalf("invalid expected time %s: %v", want, err)
	}

	if !got.Equal(expected) {
		t.Fatalf("expected published time %s, got %s", expected, got.UTC())
	}
}

func parseFeed(t *testing.T, body string, baseURL string) domain.ParsedFeed {
	t.Helper()

	feed, err := NewFeedParser(NewSanitizer()).ParseFeed([]byte(body), baseURL)
	if err != nil {
		t.Fatalf("expected feed to parse, got %v", err)
	}

	return feed
}

func requireFeedOutputBoundary(t *testing.T, body string, maxOutputBytes int) {
	t.Helper()

	parser := NewFeedParser(NewSanitizer())
	const base = "https://example.com/feed.xml"
	limits := feedLimits{maxItems: 1, maxOutputBytes: maxOutputBytes}
	parsed, err := parser.parseFeedWithLimits([]byte(body), base, limits)
	if err != nil || len(parsed.Entries) != 1 {
		t.Fatalf("expected entry at output budget, got %d entries and error %v", len(parsed.Entries), err)
	}

	limits.maxOutputBytes--
	parsed, err = parser.parseFeedWithLimits([]byte(body), base, limits)
	requireErrorCode(t, err, domain.ErrFeedParserError)

	if len(parsed.Entries) != 0 {
		t.Fatalf("expected zero partial entries, got %d", len(parsed.Entries))
	}
}

func requireOptionalURL(t *testing.T, field string, got *string, want string) {
	t.Helper()

	if want == "" {
		if got != nil {
			t.Fatalf("%s = %q, want nil", field, *got)
		}

		return
	}

	if got == nil {
		t.Fatalf("%s = nil, want %q", field, want)
	}

	if *got != want {
		t.Fatalf("%s = %q, want %q", field, *got, want)
	}
}

type failingSanitizer struct {
	failOn string
}

func (f failingSanitizer) sanitizeHTMLWithBudget(rawHTML, _ string, _ int) (string, error) {
	if strings.Contains(rawHTML, f.failOn) {
		return "", errors.New("sanitizer rejected html")
	}

	return "<p>sanitized</p>", nil
}
