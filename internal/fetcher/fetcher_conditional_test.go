package fetcher

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestFetchFeedNotModified(t *testing.T) {
	t.Parallel()

	etag := `W/"Feed-v1"`
	modified := "Wed, 21 Oct 2015 07:28:00 GMT"
	for _, tc := range []struct {
		name       string
		validators domain.FeedValidators
	}{
		{"both", domain.FeedValidators{ETag: &etag, LastModified: &modified}},
		{"etag only", domain.FeedValidators{ETag: &etag}},
		{"last modified only", domain.FeedValidators{LastModified: &modified}},
		{"unconditional", domain.FeedValidators{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := serveHTTP(t, publicTestAddress, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				checkFeedConditions(t, r, tc.validators)
				w.WriteHeader(http.StatusNotModified)
			}))
			client := newTestClient(t, Config{}, server)
			result, err := client.FetchFeed(t.Context(), mustNormalizedURL(t, server.URL), tc.validators)
			if tc.validators == (domain.FeedValidators{}) {
				requireDomainCode(t, err, domain.ErrFetchFeedError)

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if !result.NotModified || len(result.Body) != 0 {
				t.Fatalf("expected unchanged feed without body, got %+v", result)
			}
		})
	}
}

func checkFeedConditions(t *testing.T, r *http.Request, validators domain.FeedValidators) {
	t.Helper()

	for name, want := range map[string]*string{
		"If-None-Match":     validators.ETag,
		"If-Modified-Since": validators.LastModified,
	} {
		got := r.Header.Values(name)
		if want == nil {
			if len(got) != 0 {
				t.Errorf("unexpected %s on %s: %q", name, r.URL.Path, got)
			}

			continue
		}

		if len(got) != 1 || got[0] != *want {
			t.Errorf("%s on %s = %q, want %q", name, r.URL.Path, got, *want)
		}
	}
}

func TestFetchFeedResponseValidators(t *testing.T) {
	t.Parallel()

	limit := strings.Repeat("é", 512)
	for _, tc := range []struct {
		name     string
		value    string
		wantKept bool
	}{
		{"missing", "", false},
		{"wildcard", "*", false},
		{"1024 bytes", limit, true},
		{"1025 bytes", limit + "x", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := serveHTTP(t, publicTestAddress, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.value != "" {
					w.Header().Set("ETag", tc.value)
					w.Header().Set("Last-Modified", tc.value)
				}

				w.Write([]byte("<rss/>"))
			}))
			client := newTestClient(t, Config{}, server)
			stored := domain.FeedValidators{ETag: new(`"old"`), LastModified: new("Wed, 21 Oct 2015 07:28:00 GMT")}
			result, err := client.FetchFeed(t.Context(), mustNormalizedURL(t, server.URL), stored)
			if err != nil {
				t.Fatal(err)
			}

			got := result.Validators
			if !tc.wantKept {
				if got != (domain.FeedValidators{}) {
					t.Fatalf("expected nil validators, got %+v", got)
				}

				return
			}

			if got.ETag == nil || *got.ETag != tc.value || got.LastModified == nil || *got.LastModified != tc.value {
				t.Fatal("expected both 1024-byte validators verbatim")
			}
		})
	}
}

func TestFeedValidatorRejectsInvalidHeaderValue(t *testing.T) {
	t.Parallel()

	if got := feedValidator("bad\x00value"); got != nil {
		t.Fatalf("kept invalid validator %q", *got)
	}
}

func TestFetchFeedRedirectValidators(t *testing.T) {
	t.Parallel()

	stored := domain.FeedValidators{ETag: new(`"old"`), LastModified: new("Wed, 21 Oct 2015 07:28:00 GMT")}
	server := serveHTTP(t, publicTestAddress, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checkFeedConditions(t, r, stored)
		if r.URL.Path == "/feed.xml" {
			w.Header().Set("ETag", `"redirect"`)
			w.Header().Set("Last-Modified", "Thu, 22 Oct 2015 07:28:00 GMT")
			http.Redirect(w, r, "/final.xml", http.StatusFound)

			return
		}

		w.Header().Set("ETag", `W/"new"`)
		w.Header().Set("Last-Modified", "Fri, 23 Oct 2015 07:28:00 GMT")
		w.Write([]byte("<rss/>"))
	}))
	client := newTestClient(t, Config{}, server)
	result, err := client.FetchFeed(t.Context(), mustNormalizedURL(t, server.URL+"/feed.xml"), stored)
	if err != nil {
		t.Fatal(err)
	}

	if got := result.Validators.ETag; got == nil || *got != `W/"new"` {
		t.Fatal("expected final response ETag")
	}

	if got := result.Validators.LastModified; got == nil || *got != "Fri, 23 Oct 2015 07:28:00 GMT" {
		t.Fatal("expected final response Last-Modified")
	}
}

func TestFetchFeedRetryAfter(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
	limit := now.Add(24 * time.Hour)
	for _, tc := range []struct {
		name   string
		status int
		value  string
		want   time.Time
	}{
		{"seconds", 429, "123", now.Add(123 * time.Second)},
		{"date", 503, "Sat, 14 Mar 2026 09:15:00 GMT", now.Add(75 * time.Minute)},
		{"long delay", 503, "86401", limit},
		{"distant date", 429, "Mon, 16 Mar 2026 08:00:00 GMT", limit},
		{"overflow", 429, strings.Repeat("9", 100), limit},
		{"missing", 503, "", time.Time{}},
		{"text", 429, "soon", time.Time{}},
		{"negative", 503, "-5", time.Time{}},
		{"fraction", 429, "1.5", time.Time{}},
		{"other status", 500, "123", time.Time{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := serveHTTP(t, publicTestAddress, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.value != "" {
					w.Header().Set("Retry-After", tc.value)
				}

				w.WriteHeader(tc.status)
			}))
			client := newTestClient(t, Config{Now: func() time.Time { return now }}, server)
			_, err := client.FetchFeed(t.Context(), mustNormalizedURL(t, server.URL), domain.FeedValidators{})
			requireDomainCode(t, err, domain.ErrFetchFeedError)
			if want := fmt.Sprintf("FetchFeedError: unexpected status code %d", tc.status); err.Error() != want {
				t.Errorf("error = %q, want %q", err, want)
			}

			var retry *domain.RetryAfterError
			wantRetry := !tc.want.IsZero()
			if found := errors.As(err, &retry); found != wantRetry {
				t.Fatalf("RetryAfterError present = %t, want %t", found, wantRetry)
			}

			if retry != nil && !retry.RetryAt.Equal(tc.want) {
				t.Errorf("RetryAt = %v, want %v", retry.RetryAt, tc.want)
			}
		})
	}
}
