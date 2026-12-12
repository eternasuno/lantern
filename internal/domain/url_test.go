package domain

import (
	"errors"
	"strings"
	"testing"
)

func mustURL(t *testing.T, raw string) NormalizedURL {
	t.Helper()

	feedURL, err := ParseNormalizedURL(raw, ErrFeedUrlInvalid)
	if err != nil {
		t.Fatal(err)
	}

	return feedURL
}

func requireDomainError(t *testing.T, err error, want ErrorCode) {
	t.Helper()

	var domainErr *DomainError
	if !errors.As(err, &domainErr) {
		t.Fatalf("expected *DomainError, got %v", err)
	}

	if domainErr.Code != want {
		t.Fatalf("expected code %s, got %s", want, domainErr.Code)
	}
}

func TestURLParseNormalized(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"empty path becomes root", "https://example.com", "https://example.com/"},
		{"trims whitespace and lowercases scheme and host", "  HTTPS://Example.COM/Path/  ", "https://example.com/Path/"},
		{"strips default https port and fragment", "https://example.com:443/a#section", "https://example.com/a"},
		{"strips default http port", "HTTP://example.com:80/a", "http://example.com/a"},
		{"strips leading zero default https port", "https://example.com:0443/a", "https://example.com/a"},
		{"strips leading zero default http port", "http://example.com:080/a", "http://example.com/a"},
		{"preserves non default port", "http://example.com:8080/x", "http://example.com:8080/x"},
		{"preserves https non default port and strips leading zeros", "https://example.com:08080/x", "https://example.com:8080/x"},
		{"strips tracking parameters and keeps others", "https://example.com/a?utm_source=x&UTM_Medium=y&gclid=1&keep=2#frag", "https://example.com/a?keep=2"},
		{"keeps only untracked query parameters", "https://example.com/a?dclid=1&gbraid=2&wbraid=3&fbclid=4&msclkid=5&yclid=6&twclid=7&ttclid=8&li_fat_id=9&igshid=10&mc_cid=11&mc_eid=12&_hsenc=13&_hsmi=14&mkt_tok=15&_ga=16&_gl=17&a=1&b=2", "https://example.com/a?a=1&b=2"},
		{"removes empty query after stripping tracking", "https://example.com/a?utm_campaign=spring", "https://example.com/a"},
		{"preserves non default port 443 on http", "http://example.com:443/feed", "http://example.com:443/feed"},
		{"preserves www and apex distinction and trailing slash", "https://www.example.com/feed/", "https://www.example.com/feed/"},
		{"brackets ipv6 host without port", "http://[::1]:80/x", "http://[::1]/x"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseNormalizedURL(tc.raw, ErrFeedUrlInvalid)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got.Raw() != tc.want {
				t.Fatalf("Raw() = %q, want %q", got.Raw(), tc.want)
			}
		})
	}
}

func TestURLParseNormalizedCredentialsAndHost(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		url      string
		redacted string
		host     string
		hasCreds bool
	}{
		{"username and password", "https://user:secret@example.com/feed", "https://example.com/feed", "example.com", true},
		{"username only", "http://token@example.com/feed", "http://example.com/feed", "example.com", true},
		{"credential-free IPv6", "http://[::1]:8080/x", "http://[::1]:8080/x", "::1", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseNormalizedURL(tc.url, ErrFeedUrlInvalid)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got.Raw() != tc.url {
				t.Fatalf("Raw() = %q, want %q", got.Raw(), tc.url)
			}

			if got.RedactedString() != tc.redacted {
				t.Fatalf("RedactedString() = %q, want %q", got.RedactedString(), tc.redacted)
			}

			if got.Host() != tc.host {
				t.Fatalf("Host() = %q, want %q", got.Host(), tc.host)
			}

			if got.HasCredentials() != tc.hasCreds {
				t.Fatalf("HasCredentials() = %v, want %v", got.HasCredentials(), tc.hasCreds)
			}
		})
	}
}

func TestURLParseNormalizedInvalid(t *testing.T) {
	t.Parallel()

	cases := []string{
		"",
		"   ",
		"ftp://example.com/feed",
		"https://",
		"//example.com/feed",
		"/relative/path",
		"not a url at all",
		"https://example.com:65536/feed",
		"http://example.com:0/feed",
		"https://example.com:00/feed",
		"http://example.com:99999/feed",
		"http://example.com:abc/feed",
		"https://example.com:99999999999999999999/feed",
	}

	for _, raw := range cases {
		t.Run(raw, func(t *testing.T) {
			t.Parallel()

			_, err := ParseNormalizedURL(raw, ErrFeedUrlInvalid)
			requireDomainError(t, err, ErrFeedUrlInvalid)
		})
	}

	_, err := ParseNormalizedURL("ftp://example.com", ErrInvalidPageUrl)
	requireDomainError(t, err, ErrInvalidPageUrl)
}

func TestOriginFromURL(t *testing.T) {
	t.Parallel()

	parse := func(raw string) Origin {
		t.Helper()
		parsed, err := ParseNormalizedURL(raw, ErrFeedUrlInvalid)
		if err != nil {
			t.Fatalf("parse %q: %v", raw, err)
		}

		u, err := parsed.Parsed()
		if err != nil {
			t.Fatalf("parsed %q: %v", raw, err)
		}

		origin, ok := OriginFromURL(u)
		if !ok {
			t.Fatalf("OriginFromURL(%q) = false", raw)
		}

		return origin
	}

	if parse("HTTPS://Example.COM:443/a") != parse("https://example.com/b") {
		t.Fatal("expected normalized default HTTPS port and lowercase host/scheme to match")
	}

	if parse("http://example.com:80/a") != parse("http://example.com/b") {
		t.Fatal("expected normalized default HTTP port to match")
	}

	if parse("https://example.com:8443/a") == parse("https://example.com/a") {
		t.Fatal("expected different port to differ")
	}

	if parse("https://example.com/a") == parse("http://example.com/a") {
		t.Fatal("expected different scheme to differ")
	}

	if _, ok := OriginFromURL(nil); ok {
		t.Fatal("expected nil URL to return ok=false")
	}
}

func TestURLParseNormalizedErrorRedactsCredentials(t *testing.T) {
	t.Parallel()

	for _, input := range []string{
		"http://secretuser:secretpass@example.com:badport/feed",
		"http://secretuser:secret pass@example.com/feed",
		"http://secretuser:secretpass@example.com:65536/feed",
		"https://secretuser:secretpass@example.com:0/feed",
	} {
		_, err := ParseNormalizedURL(input, ErrFeedUrlInvalid)
		if err == nil {
			t.Fatalf("expected an error for %q", input)
		}

		requireDomainError(t, err, ErrFeedUrlInvalid)

		message := err.Error()
		if strings.Contains(message, "secretuser") || strings.Contains(message, "secret") {
			t.Fatalf("error leaked credentials for %q: %q", input, message)
		}
	}
}

func TestURLSanitizeErrorText(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "no url", in: "connection refused", want: "connection refused"},
		{name: "user info", in: "fetch https://user:secret@example.com/feed failed", want: "fetch https://example.com/feed failed"},
		{name: "encoded password", in: "fetch http://user:p%40ss@example.com/feed failed", want: "fetch http://example.com/feed failed"},
		{name: "malformed url with credentials", in: `parse "http://user:p%40ss@example.com:badport/feed": invalid port ":badport" after host`, want: `parse "http://example.com:badport/feed": invalid port ":badport" after host`},
		{name: "username only", in: "boom http://token@example.com/x", want: "boom http://example.com/x"},
		{name: "uppercase scheme", in: "HTTPS://user:secret@Example.com/feed", want: "HTTPS://Example.com/feed"},
		{name: "multiple urls", in: "https://a:b@one.com/x and http://c@two.com/y", want: "https://one.com/x and http://two.com/y"},
		{name: "path with at sign", in: "https://example.com/user@example.com", want: "https://example.com/user@example.com"},
		{name: "apostrophe in password prose", in: "see http://u:p'w@host/x", want: "see http://host/x"},
		{name: "closing paren in password prose", in: "see https://user:pa)ss@example.com/feed failed", want: "see https://example.com/feed failed"},
		{name: "parenthesized url with closing paren in password", in: "feed (https://user:pa)ss@example.com/feed) failed", want: "feed (https://example.com/feed) failed"},
		{name: "multiple closing parens in password without path", in: "see (https://user:pa))ss@example.com) failed", want: "see (https://example.com) failed"},
		{name: "long run of closing parens in password", in: "https://user:" + strings.Repeat(")", 1<<16) + "@example.com)", want: "https://example.com)"},
		{name: "special chars in password prose", in: "see https://user:p!$&'()*+,;=%40ss@example.com/feed failed", want: "see https://example.com/feed failed"},
		{name: "single quoted url with apostrophe in password", in: "failed 'http://u:p'w@host/x'", want: "failed 'http://host/x'"},
		{name: "double quoted url with apostrophe in password", in: `failed "https://u:p'w@host/x"`, want: `failed "https://host/x"`},
		{name: "trailing punctuation", in: "check (https://u:p'w@host/x), then http://a:b'c@other.example.", want: "check (https://host/x), then http://other.example."},
		{name: "websocket credentials", in: "dial ws://tok:p'w@browser.internal:9222/dev failed", want: "dial ws://browser.internal:9222/dev failed"},
		{name: "non http scheme untouched", in: "smtp://user:secret@example.com:465", want: "smtp://user:secret@example.com:465"},
		{name: "multiple at signs in password", in: "see http://user:p@ss@host/x", want: "see http://host/x"},
		{name: "multiple at signs and apostrophe in password", in: "see https://u:p'w@s@s@host/x", want: "see https://host/x"},
		{name: "quoted and bracketed urls with multi-at password", in: `check [https://u:p@ss@host], <http://a:b@c@other>, {wss://x:y@z@third}, ` + "`ws://k:v@w@fourth`", want: `check [https://host], <http://other>, {wss://third}, ` + "`ws://fourth`"},
		{name: "single quoted url with multi-at password", in: "'http://user:p@ss@host/x'", want: "'http://host/x'"},
		{name: "double quoted url with multi-at password", in: `"https://user:p@ss@host/x"`, want: `"https://host/x"`},
		{name: "whole url label", in: "https://user:secret@example.com/feed", want: "https://example.com/feed"},
		{name: "whole url label with closing paren in password", in: "HTTPS://user:p)w@Example.com/feed", want: "HTTPS://Example.com/feed"},
		{name: "url without userinfo unchanged", in: "https://example.com/feed?email=a@b.com#c@d", want: "https://example.com/feed?email=a@b.com#c@d"},
		{name: "bracketed url without userinfo followed by email", in: "(https://example.com) contact user@example.com", want: "(https://example.com) contact user@example.com"},
		{name: "parenthesized plain url", in: "see (https://example.com/feed) for details", want: "see (https://example.com/feed) for details"},
		{name: "parenthesized plain url followed by path at sign", in: "(https://example.com)/user@example.com", want: "(https://example.com)/user@example.com"},
		{name: "email addresses in prose unchanged", in: "contact alice@example.com or bob@host.local", want: "contact alice@example.com or bob@host.local"},
		{name: "non-matching scheme prefix untouched", in: "myhttp://user:secret@example.com/x and news://user:secret@example.com/y", want: "myhttp://user:secret@example.com/x and news://user:secret@example.com/y"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := SanitizeErrorText(tc.in); got != tc.want {
				t.Fatalf("SanitizeErrorText(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestURLIsValidUUIDv7(t *testing.T) {
	t.Parallel()

	id := NewID()
	if len(id) != 36 {
		t.Fatalf("id = %q, want 36 characters", id)
	}

	if !IsValidUUIDv7(id) {
		t.Fatalf("NewID result %q should be valid UUIDv7", id)
	}

	invalid := []string{
		"",
		"   ",
		" " + id,
		"abc",
		"00000000-0000-4000-8000-000000000000",
		"00000000-0000-0000-0000-000000000000",
		strings.ToUpper(id),
		strings.ReplaceAll(id, "-", ""),
		"urn:uuid:" + id,
		"{" + id + "}",
	}

	for _, raw := range invalid {
		if IsValidUUIDv7(raw) {
			t.Fatalf("expected %q to be invalid UUIDv7", raw)
		}
	}
}
