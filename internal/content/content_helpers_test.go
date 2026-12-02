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

type failingSanitizer struct {
	failOn string
}

func (f failingSanitizer) SanitizeHTML(rawHTML string, baseURL string) (string, error) {
	if strings.Contains(rawHTML, f.failOn) {
		return "", errors.New("sanitizer rejected html")
	}

	return "<p>sanitized</p>", nil
}
