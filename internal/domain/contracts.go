package domain

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"
)

type ErrorCode string

const (
	ErrUnauthorized              ErrorCode = "Unauthorized"
	ErrForbidden                 ErrorCode = "Forbidden"
	ErrInvalidCredentials        ErrorCode = "InvalidCredentials"
	ErrTooManyRequests           ErrorCode = "TooManyRequests"
	ErrRequestFailed             ErrorCode = "RequestFailed"
	ErrArticleEmptyContent       ErrorCode = "ArticleEmptyContent"
	ErrWebpageFetcherError       ErrorCode = "WebpageFetcherError"
	ErrArticleExtractorError     ErrorCode = "ArticleExtractorError"
	ErrInvalidPageUrl            ErrorCode = "InvalidPageUrl"
	ErrSavedPageAlreadyExists    ErrorCode = "SavedPageAlreadyExists"
	ErrSavedPageRepositoryError  ErrorCode = "SavedPageRepositoryError"
	ErrSavedPageLimitExceeded    ErrorCode = "SavedPageLimitExceeded"
	ErrFeedUrlInvalid            ErrorCode = "FeedUrlInvalid"
	ErrFetchFeedError            ErrorCode = "FetchFeedError"
	ErrFeedParserError           ErrorCode = "FeedParserError"
	ErrFeedAlreadyExists         ErrorCode = "FeedAlreadyExists"
	ErrFeedItemNotFound          ErrorCode = "FeedItemNotFound"
	ErrFeedItemUrlMissing        ErrorCode = "FeedItemUrlMissing"
	ErrFeedRepositoryError       ErrorCode = "FeedRepositoryError"
	ErrFeedItemRepositoryError   ErrorCode = "FeedItemRepositoryError"
	ErrInvalidOpml               ErrorCode = "InvalidOpml"
	ErrInvalidTitle              ErrorCode = "InvalidTitle"
	ErrInvalidFolderName         ErrorCode = "InvalidFolderName"
	ErrFolderAlreadyExists       ErrorCode = "FolderAlreadyExists"
	ErrFolderNotFound            ErrorCode = "FolderNotFound"
	ErrFolderRepositoryError     ErrorCode = "FolderRepositoryError"
	ErrInvalidRetention          ErrorCode = "InvalidRetention"
	ErrFeedItemBudgetExceeded    ErrorCode = "FeedItemBudgetExceeded"
	ErrInvalidBrowserlessSetting ErrorCode = "InvalidBrowserlessSetting"
	ErrInvalidSMTPSetting        ErrorCode = "InvalidSMTPSetting"
	ErrSMTPNotConfigured         ErrorCode = "SMTPNotConfigured"
	ErrInvalidKindleSetting      ErrorCode = "InvalidKindleSetting"
	ErrSettingRepositoryError    ErrorCode = "SettingRepositoryError"
	ErrKindleNotConfigured       ErrorCode = "KindleNotConfigured"
	ErrKindleSendInProgress      ErrorCode = "KindleSendInProgress"
	ErrInvalidAPITokenName       ErrorCode = "InvalidAPITokenName"
	ErrAPITokenLimitExceeded     ErrorCode = "APITokenLimitExceeded"   //nolint:gosec // G101: error code, not a credential.
	ErrAPITokenRepositoryError   ErrorCode = "APITokenRepositoryError" //nolint:gosec // G101: error code, not a credential.
)

type DomainError struct {
	Code  ErrorCode
	ID    string
	URL   string
	Cause error
}

func (e *DomainError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s", e.Code, SanitizeErrorText(e.Cause.Error()))
	}

	return string(e.Code)
}

func (e *DomainError) Unwrap() error {
	return e.Cause
}

func NewError(code ErrorCode, cause error) *DomainError {
	return &DomainError{Code: code, Cause: cause}
}

func NewFeedConflict(redactedURL string) *DomainError {
	return &DomainError{Code: ErrFeedAlreadyExists, URL: redactedURL}
}

func NewSavedPageConflict(id string, redactedURL string) *DomainError {
	return &DomainError{Code: ErrSavedPageAlreadyExists, ID: id, URL: redactedURL}
}

type NormalizedURL struct {
	raw      string
	redacted string
	host     string
	hasCreds bool
}

func (u NormalizedURL) Raw() string {
	return u.raw
}

func (u NormalizedURL) RedactedString() string {
	return u.redacted
}

func (u NormalizedURL) Host() string {
	return u.host
}

func (u NormalizedURL) HasCredentials() bool {
	return u.hasCreds
}

func (u NormalizedURL) Parsed() (*url.URL, error) {
	parsed, err := url.Parse(u.raw)
	if err != nil {
		return nil, errors.New(SanitizeErrorText(err.Error()))
	}

	return parsed, nil
}

// ListSnapshotLimit bounds every ordered id snapshot; SavedPageLimit caps stored saved pages.
const (
	ListSnapshotLimit = 10000
	SavedPageLimit    = 10000
	MaxBatchIDs       = 200
	// FeedItemBudget bounds feed count × retention so feed items never exceed ListSnapshotLimit.
	FeedItemBudget = ListSnapshotLimit
)

// SnapshotParams selects the rows of an ordered id snapshot bound by an id-allocation boundary.
type SnapshotParams struct {
	Unread bool
	// Keep is an id included despite the unread filter (the open article); empty means none.
	Keep     string
	Boundary string
}

type ExtractedArticle struct {
	Title       string
	Description *string
	Content     string
	PublishedAt *time.Time
}

// ErrBlockedAddress marks a direct fetch refused by SSRF filtering; such
// failures never fall back to Browserless.
var ErrBlockedAddress = errors.New("blocked non-public address")

type WebpageFetcher interface {
	FetchDirect(ctx context.Context, url NormalizedURL) (htmlBody string, finalURL string, err error)
	FetchBrowserless(ctx context.Context, url NormalizedURL, service BrowserlessSettings) (htmlBody string, finalURL string, err error)
}

// WebpageExtractor fetches and extracts an article, falling back from the
// direct fetch to Browserless when configured.
type WebpageExtractor interface {
	ExtractWebpage(ctx context.Context, url NormalizedURL) (ExtractedArticle, error)
}

type ImageFetcher interface {
	FetchImage(ctx context.Context, rawURL string) (data []byte, mediaType string, err error)
}

type ArticleExtractor interface {
	ExtractArticle(htmlBody string, pageURL string) (ExtractedArticle, error)
}

type HTMLSanitizer interface {
	SanitizeHTML(rawHTML string, baseURL string) (string, error)
}
