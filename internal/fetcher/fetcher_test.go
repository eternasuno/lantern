package fetcher

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestFetchFeedSuccess(t *testing.T) {
	var gotUserAgent string
	var gotAccept string
	var gotAuthorization string

	server := serveHTTP(t, publicTestAddress, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserAgent = r.Header.Get("User-Agent")
		gotAccept = r.Header.Get("Accept")
		gotAuthorization = r.Header.Get("Authorization")

		w.Header().Set("Content-Type", "application/rss+xml")
		w.Write([]byte("<rss><channel/></rss>"))
	}))

	client := newTestClient(t, Config{}, server)
	body, finalURL, err := client.FetchFeed(context.Background(), mustNormalizedURL(t, server.URL+"/feed.xml"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if string(body) != "<rss><channel/></rss>" {
		t.Fatalf("unexpected body %q", body)
	}

	if finalURL != server.URL+"/feed.xml" {
		t.Fatalf("unexpected final url %q", finalURL)
	}

	if gotUserAgent != defaultUserAgent {
		t.Fatalf("unexpected user agent %q", gotUserAgent)
	}

	if !strings.Contains(gotAccept, "application/rss+xml") {
		t.Fatalf("unexpected accept header %q", gotAccept)
	}

	if gotAuthorization != "" {
		t.Fatal("expected no authorization header")
	}
}

func TestFetchFeedBasicAuth(t *testing.T) {
	var gotAuthorization string

	server := serveHTTP(t, publicTestAddress, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthorization = r.Header.Get("Authorization")
		w.Write([]byte("<rss/>"))
	}))

	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse server url: %v", err)
	}

	credentialed := fmt.Sprintf("http://feeduser:feedsecret@%s/private.xml", parsed.Host)
	client := newTestClient(t, Config{}, server)

	body, finalURL, err := client.FetchFeed(context.Background(), mustNormalizedURL(t, credentialed))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if string(body) != "<rss/>" {
		t.Fatalf("unexpected body %q", body)
	}

	expected := "Basic " + base64.StdEncoding.EncodeToString([]byte("feeduser:feedsecret"))
	if gotAuthorization != expected {
		t.Fatalf("unexpected authorization header %q", gotAuthorization)
	}

	if strings.Contains(finalURL, "feedsecret") || strings.Contains(finalURL, "@") {
		t.Fatalf("final url leaks credentials: %q", finalURL)
	}
}

func TestFetchFeedRedactsRedirectCredentials(t *testing.T) {
	var server *pipeServer

	server = serveHTTP(t, publicTestAddress, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/feed.xml" {
			parsed, err := url.Parse(server.URL)
			if err != nil {
				t.Errorf("parse server url: %v", err)
				return
			}

			target := fmt.Sprintf("http://rediruser:redirsecret@%s/next.xml", parsed.Host)
			http.Redirect(w, r, target, http.StatusFound)

			return
		}

		w.Write([]byte("<rss/>"))
	}))

	client := newTestClient(t, Config{}, server)
	_, finalURL, err := client.FetchFeed(context.Background(), mustNormalizedURL(t, server.URL+"/feed.xml"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if strings.Contains(finalURL, "redirsecret") || strings.Contains(finalURL, "@") {
		t.Fatalf("final url leaks credentials: %q", finalURL)
	}
}

func TestFetchDirect(t *testing.T) {
	var gotAuthorization string
	var gotUserAgent string

	server := serveHTTP(t, publicTestAddress, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthorization = r.Header.Get("Authorization")
		gotUserAgent = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte("<html><body><p>direct</p></body></html>"))
	}))

	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse server url: %v", err)
	}

	credentialed := fmt.Sprintf("http://pageuser:pagesecret@%s/page", parsed.Host)
	client := newTestClient(t, Config{}, server)

	body, finalURL, err := client.FetchDirect(context.Background(), mustNormalizedURL(t, credentialed))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(body, "<p>direct</p>") {
		t.Fatalf("unexpected body %q", body)
	}

	expected := "Basic " + base64.StdEncoding.EncodeToString([]byte("pageuser:pagesecret"))
	if gotAuthorization != expected {
		t.Fatalf("unexpected authorization header %q", gotAuthorization)
	}

	if gotUserAgent != defaultUserAgent {
		t.Fatalf("unexpected user agent %q", gotUserAgent)
	}

	if strings.Contains(finalURL, "pagesecret") {
		t.Fatalf("final url leaks credentials: %q", finalURL)
	}
}

func TestFetchImageFormats(t *testing.T) {
	cases := []struct {
		name      string
		data      []byte
		mediaType string
		ext       string
	}{
		{"png", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01"), "image/png", ".png"},
		{"jpeg", []byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00\x01\x01\x00\x00\x01"), "image/jpeg", ".jpg"},
		{"gif89a", []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"), "image/gif", ".gif"},
		{"gif87a", []byte("GIF87a\x01\x00\x01\x00\x00\x00\x00;"), "image/gif", ".gif"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := serveHTTP(t, publicTestAddress, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Write(tc.data)
			}))

			client := newTestClient(t, Config{}, server)
			data, mediaType, ext, err := client.FetchImage(context.Background(), server.URL+"/image")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if string(data) != string(tc.data) {
				t.Fatalf("unexpected image bytes")
			}

			if mediaType != tc.mediaType || ext != tc.ext {
				t.Fatalf("unexpected format %q %q", mediaType, ext)
			}
		})
	}
}

func TestFetchImageRejectsUnsupported(t *testing.T) {
	cases := []struct {
		name string
		data []byte
	}{
		{"svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><rect/></svg>`)},
		{"webp", []byte("RIFF\x00\x00\x00\x00WEBPVP8 \x00\x00\x00\x00")},
		{"avif", []byte("\x00\x00\x00\x1cftypavif\x00\x00\x00\x00avifmif1")},
		{"html", []byte("<html><body>nope</body></html>")},
		{"bmp", []byte("BM\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := serveHTTP(t, publicTestAddress, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "image/png")
				w.Write(tc.data)
			}))

			client := newTestClient(t, Config{}, server)
			_, _, _, err := client.FetchImage(context.Background(), server.URL+"/image")
			if err == nil {
				t.Fatal("expected unsupported image to fail")
			}

			if !errors.Is(err, errUnsupportedImage) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestFetchImageErrors(t *testing.T) {
	server := serveHTTP(t, publicTestAddress, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	client := newTestClient(t, Config{}, server)

	t.Run("empty body", func(t *testing.T) {
		_, _, _, err := client.FetchImage(context.Background(), server.URL+"/empty")
		if !errors.Is(err, errEmptyResponseBody) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("invalid url", func(t *testing.T) {
		_, _, _, err := client.FetchImage(context.Background(), "not a url")
		requireDomainCode(t, err, domain.ErrInvalidPageUrl)
	})

	t.Run("unsupported scheme", func(t *testing.T) {
		_, _, _, err := client.FetchImage(context.Background(), "ftp://example.com/image.png")
		requireDomainCode(t, err, domain.ErrInvalidPageUrl)
	})
}

func TestFetchImageBasicAuth(t *testing.T) {
	var gotAuthorization string

	server := serveHTTP(t, publicTestAddress, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthorization = r.Header.Get("Authorization")
		w.Write([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01"))
	}))

	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse server url: %v", err)
	}

	credentialed := fmt.Sprintf("http://imguser:imgsecret@%s/image.png", parsed.Host)
	client := newTestClient(t, Config{}, server)

	if _, _, _, err := client.FetchImage(context.Background(), credentialed); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := "Basic " + base64.StdEncoding.EncodeToString([]byte("imguser:imgsecret"))
	if gotAuthorization != expected {
		t.Fatalf("unexpected authorization header %q", gotAuthorization)
	}
}

func TestFetchBoundaries(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/redirect", http.StatusFound)
		case "/slow":
			<-r.Context().Done()
		case "/large":
			_, _ = w.Write([]byte("oversized body"))
		default:
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("oversized error body"))
		}
	})

	for _, kind := range []string{"feed", "webpage", "image"} {
		for _, scenario := range []string{"redirect", "slow", "large", "status"} {
			t.Run(kind+"/"+scenario, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					server := serveHTTP(t, publicTestAddress, handler)
					client := newTestClient(t, Config{MaxBodyBytes: 4}, server)
					target := strings.Replace(server.URL, "http://", "http://user:secret@", 1) + "/" + scenario
					var err error
					switch kind {
					case "feed":
						_, _, err = client.FetchFeed(context.Background(), mustNormalizedURL(t, target))
						requireDomainCode(t, err, domain.ErrFetchFeedError)
					case "webpage":
						_, _, err = client.FetchDirect(context.Background(), mustNormalizedURL(t, target))
						requireDomainCode(t, err, domain.ErrWebpageFetcherError)
					case "image":
						_, _, _, err = client.FetchImage(context.Background(), target)
					}

					if err == nil {
						t.Fatal("expected fetch failure")
					}

					if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "user:") {
						t.Fatalf("error leaks credentials: %v", err)
					}

					switch scenario {
					case "redirect":
						if !errors.Is(err, errTooManyRedirects) {
							t.Fatalf("expected redirect limit: %v", err)
						}
					case "slow":
						if !errors.Is(err, context.DeadlineExceeded) {
							t.Fatalf("expected timeout: %v", err)
						}
					case "large":
						if !errors.Is(err, errResponseTooLarge) {
							t.Fatalf("expected size limit: %v", err)
						}
					case "status":
						if !strings.Contains(err.Error(), "unexpected status code 502") {
							t.Fatalf("expected status error before reading oversize body: %v", err)
						}
					}
				})
			})
		}
	}
}
