package fetcher

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/eternasuno/lantern/internal/domain"
)

const (
	feedTimeout         = 15 * time.Second
	maxRetryAfter       = 24 * time.Hour
	maxValidatorBytes   = 1024
	webpageTimeout      = 20 * time.Second
	imageTimeout        = 15 * time.Second
	browserlessTimeout  = 45 * time.Second
	defaultMaxBodyBytes = 10 * 1024 * 1024
	defaultUserAgent    = "LanternReader/1.0"

	browserlessDeadlineMargin = 3 * time.Second
	browserlessTimeoutMargin  = 2 * time.Second
	browserlessMinBudget      = 8 * time.Second
	browserlessUnblockPath    = "unblock"
	browserlessProxyValue     = "residential"
	jsonMediaType             = "application/json"

	feedAccept    = "application/rss+xml, application/atom+xml, application/feed+json, application/xml, text/xml, */*"
	webpageAccept = "text/html, application/xhtml+xml, application/xml;q=0.9, */*;q=0.8"
	imageAccept   = "image/jpeg, image/png, image/gif, image/*;q=0.8, */*;q=0.1"
)

var (
	errExternalCredentials   = errors.New("refusing to forward credentialed url to external provider")
	errEmptyResponseBody     = errors.New("empty response body")
	errUnsupportedImage      = errors.New("unsupported image media type")
	errBrowserlessBudget     = errors.New("not enough time left for a browserless request")
	errBrowserlessEndpoint   = errors.New("browserless endpoint is invalid")
	errBrowserlessBadPayload = errors.New("browserless response is not valid")
	errBrowserlessTransport  = errors.New("browserless request failed")
)

type browserlessUnblockRequest struct {
	URL               string `json:"url"`
	Content           bool   `json:"content"`
	Cookies           bool   `json:"cookies"`
	Screenshot        bool   `json:"screenshot"`
	BrowserWSEndpoint bool   `json:"browserWSEndpoint"`
}

type browserlessUnblockResponse struct {
	Content string `json:"content"`
}

type Config struct {
	AllowPrivateNetwork bool
	Now                 domain.Clock
}

type Client struct {
	httpClient        *http.Client
	browserlessClient *http.Client
	maxBodyBytes      int64
	now               domain.Clock
}

type fetchResult struct {
	body       []byte
	finalURL   *url.URL
	statusCode int
	header     http.Header
}

var (
	_ domain.FeedFetcher    = (*Client)(nil)
	_ domain.WebpageFetcher = (*Client)(nil)
	_ domain.ImageFetcher   = (*Client)(nil)
)

func New(cfg Config) *Client {
	return newWithDialer(cfg, newNetworkDialer)
}

func newWithDialer(cfg Config, newDialer dialerFactory) *Client {
	return &Client{
		httpClient:        newHTTPClient(cfg.AllowPrivateNetwork, newDialer),
		browserlessClient: newBrowserlessClient(newDialer),
		maxBodyBytes:      defaultMaxBodyBytes,
		now:               cfg.Now,
	}
}

func (c *Client) FetchFeed(ctx context.Context, target domain.NormalizedURL, validators domain.FeedValidators) (domain.FetchedFeed, error) {
	headers := make(http.Header)
	if validators.ETag != nil {
		headers.Set("If-None-Match", *validators.ETag)
	}

	if validators.LastModified != nil {
		headers.Set("If-Modified-Since", *validators.LastModified)
	}

	result, err := c.executeHTTP(ctx, target, feedAccept, feedTimeout, headers)
	if result.statusCode == http.StatusNotModified && len(headers) > 0 {
		return domain.FetchedFeed{NotModified: true}, nil
	}

	if result.statusCode == http.StatusTooManyRequests || result.statusCode == http.StatusServiceUnavailable {
		if value := result.header.Get("Retry-After"); value != "" {
			err = retryAfterError(value, c.now(), err)
		}
	}

	if err != nil {
		return domain.FetchedFeed{}, domain.NewError(domain.ErrFetchFeedError, err)
	}

	return domain.FetchedFeed{
		Body:     result.body,
		FinalURL: sanitizedURL(result.finalURL),
		Validators: domain.FeedValidators{
			ETag:         feedValidator(result.header.Get("ETag")),
			LastModified: feedValidator(result.header.Get("Last-Modified")),
		},
	}, nil
}

// feedValidator rejects values that would break every later request of the feed:
// net/http refuses to send control characters, and "If-None-Match: *" matches any content.
func feedValidator(value string) *string {
	if value == "" || value == "*" || len(value) > maxValidatorBytes || strings.ContainsFunc(value, unicode.IsControl) {
		return nil
	}

	return &value
}

func retryAfterError(value string, now time.Time, cause error) error {
	if retryAt, err := http.ParseTime(value); err == nil {
		if limit := now.Add(maxRetryAfter); retryAt.After(limit) {
			retryAt = limit
		}

		return &domain.RetryAfterError{RetryAt: retryAt, Cause: cause}
	}

	// Saturate while parsing so even arbitrarily long delays cannot overflow.
	seconds := 0
	for _, digit := range value {
		if digit < '0' || digit > '9' {
			return cause
		}

		seconds = min(seconds*10+int(digit-'0'), int(maxRetryAfter/time.Second))
	}

	return &domain.RetryAfterError{RetryAt: now.Add(time.Duration(seconds) * time.Second), Cause: cause}
}

func (c *Client) FetchDirect(ctx context.Context, target domain.NormalizedURL) (htmlBody string, finalURL string, err error) {
	result, err := c.executeHTTP(ctx, target, webpageAccept, webpageTimeout, nil)
	if err != nil {
		return "", "", domain.NewError(domain.ErrWebpageFetcherError, err)
	}

	return string(result.body), sanitizedURL(result.finalURL), nil
}

func (c *Client) FetchBrowserless(
	ctx context.Context,
	target domain.NormalizedURL,
	service domain.BrowserlessSettings,
) (htmlBody string, finalURL string, err error) {
	if target.HasCredentials() {
		return "", "", domain.NewError(domain.ErrWebpageFetcherError, errExternalCredentials)
	}

	budget, ok := browserlessBudget(ctx)
	if !ok {
		return "", "", domain.NewError(domain.ErrWebpageFetcherError, errBrowserlessBudget)
	}

	content, reqErr := c.requestBrowserless(ctx, target, service, budget)
	if reqErr != nil {
		return "", "", domain.NewError(domain.ErrWebpageFetcherError, reqErr)
	}

	return content, target.RedactedString(), nil
}

func (c *Client) FetchImage(ctx context.Context, rawURL string) (data []byte, mediaType string, err error) {
	target, err := domain.ParseNormalizedURL(rawURL, domain.ErrInvalidPageUrl)
	if err != nil {
		return nil, "", err
	}

	result, err := c.executeHTTP(ctx, target, imageAccept, imageTimeout, nil)
	if err != nil {
		return nil, "", err
	}

	if len(result.body) == 0 {
		return nil, "", errEmptyResponseBody
	}

	mediaType = http.DetectContentType(result.body)
	switch mediaType {
	case "image/jpeg", "image/png", "image/gif":
		return result.body, mediaType, nil
	default:
		return nil, "", errUnsupportedImage
	}
}

func browserlessBudget(ctx context.Context) (time.Duration, bool) {
	budget := browserlessTimeout
	if deadline, ok := ctx.Deadline(); ok {
		budget = min(budget, time.Until(deadline)-browserlessDeadlineMargin)
	}

	return budget, budget >= browserlessMinBudget
}

func (c *Client) requestBrowserless(
	ctx context.Context,
	target domain.NormalizedURL,
	service domain.BrowserlessSettings,
	budget time.Duration,
) (string, error) {
	requestCtx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()

	req, err := newBrowserlessRequest(requestCtx, target, service, budget)
	if err != nil {
		return "", err
	}

	resp, err := c.browserlessClient.Do(req)
	if err != nil {
		return "", browserlessCause(err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < http.StatusOK || resp.StatusCode > 299 {
		return "", fmt.Errorf("unexpected status code %d", resp.StatusCode)
	}

	return c.readBrowserlessContent(resp.Body)
}

func (c *Client) readBrowserlessContent(body io.Reader) (string, error) {
	data, err := readLimitedBody(body, 2*c.maxBodyBytes)
	if errors.Is(err, errResponseTooLarge) {
		return "", errResponseTooLarge
	}

	if err != nil {
		return "", browserlessCause(err)
	}

	var payload browserlessUnblockResponse
	if err = json.Unmarshal(data, &payload); err != nil {
		return "", errBrowserlessBadPayload
	}

	if payload.Content == "" {
		return "", errEmptyResponseBody
	}

	if int64(len(payload.Content)) > c.maxBodyBytes {
		return "", errResponseTooLarge
	}

	return payload.Content, nil
}

func newBrowserlessRequest(
	ctx context.Context,
	target domain.NormalizedURL,
	service domain.BrowserlessSettings,
	budget time.Duration,
) (*http.Request, error) {
	endpoint, err := browserlessEndpoint(service, budget)
	if err != nil {
		return nil, err
	}

	payload, err := json.Marshal(browserlessUnblockRequest{URL: target.RedactedString(), Content: true})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, browserlessCause(err)
	}

	req.Header.Set("Content-Type", jsonMediaType)
	req.Header.Set("Accept", jsonMediaType)

	return req, nil
}

func browserlessEndpoint(service domain.BrowserlessSettings, budget time.Duration) (string, error) {
	base, err := url.Parse(service.URL)
	if err != nil || base.Hostname() == "" {
		return "", errBrowserlessEndpoint
	}

	query := url.Values{}
	query.Set("timeout", strconv.FormatInt((budget-browserlessTimeoutMargin).Milliseconds(), 10))

	if service.Token != nil {
		query.Set("token", *service.Token)
	}

	if service.ResidentialProxy {
		query.Set("proxy", browserlessProxyValue)
	}

	endpoint := base.JoinPath(browserlessUnblockPath)
	endpoint.RawQuery = query.Encode()

	return endpoint.String(), nil
}

func browserlessCause(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	default:
		return errBrowserlessTransport
	}
}

func (c *Client) executeHTTP(
	ctx context.Context,
	target domain.NormalizedURL,
	accept string,
	timeout time.Duration,
	headers http.Header,
) (fetchResult, error) {
	requestCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := newRequest(requestCtx, target)
	if err != nil {
		return fetchResult{}, err
	}

	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Accept", accept)
	for key, values := range headers {
		req.Header[key] = values
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fetchResult{}, sanitizedError(err)
	}

	defer func() { _ = resp.Body.Close() }()

	result := fetchResult{statusCode: resp.StatusCode, header: resp.Header}
	if resp.StatusCode < http.StatusOK || resp.StatusCode > 299 {
		return result, fmt.Errorf("unexpected status code %d", resp.StatusCode)
	}

	result.finalURL = resp.Request.URL
	result.body, err = readLimitedBody(resp.Body, c.maxBodyBytes)
	if err != nil {
		return fetchResult{}, sanitizedError(err)
	}

	return result, nil
}

func newRequest(ctx context.Context, target domain.NormalizedURL) (*http.Request, error) {
	parsed, err := target.Parsed()
	if err != nil {
		return nil, sanitizedError(err)
	}

	requestURL := *parsed
	requestURL.User = nil

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL.String(), nil)
	if err != nil {
		return nil, sanitizedError(err)
	}

	if parsed.User != nil {
		password, hasPassword := parsed.User.Password()
		if parsed.User.Username() != "" || hasPassword {
			req.SetBasicAuth(parsed.User.Username(), password)
		}
	}

	return req, nil
}

type sanitizedMessageError struct {
	message string
	cause   error
}

func (e *sanitizedMessageError) Error() string {
	return e.message
}

func (e *sanitizedMessageError) Unwrap() error {
	return e.cause
}

func sanitizedError(err error) error {
	message := domain.SanitizeErrorText(err.Error())
	if message == err.Error() {
		return err
	}

	return &sanitizedMessageError{message: message, cause: err}
}
