package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

type statusResponse struct {
	Status string `json:"status"`
}

type errorResponse struct {
	Error string `json:"error"`
	ID    string `json:"id,omitempty"`
	URL   string `json:"url,omitempty"`
}

type itemResponse[T any] struct {
	Item *T `json:"item"`
}

func mapSlice[In, Out any](items []In, convert func(In) Out) []Out {
	converted := make([]Out, 0, len(items))
	for _, item := range items {
		converted = append(converted, convert(item))
	}

	return converted
}

func toPtr[In, Out any](item *In, convert func(In) Out) *Out {
	if item == nil {
		return nil
	}

	converted := convert(*item)

	return &converted
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(payload)
}

func writeNoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

type titleRequest struct {
	Title string `json:"title"`
}

func handleRename(updateTitle func(ctx context.Context, id string, title string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		decodeAndSave(w, r, func(ctx context.Context, req titleRequest) error {
			title, err := domain.ValidateTitle(req.Title)
			if err != nil {
				return err
			}

			return updateTitle(ctx, r.PathValue("id"), title)
		})
	}
}

func writeMutationResult(w http.ResponseWriter, err error) {
	if err != nil {
		writeError(w, err)

		return
	}

	writeNoContent(w)
}

func writeError(w http.ResponseWriter, err error) {
	code := domain.ErrRequestFailed
	status := http.StatusInternalServerError
	redactedURL := ""
	conflictID := ""

	var domainErr *domain.DomainError
	if errors.As(err, &domainErr) {
		code = domainErr.Code
		status = statusForCode(code)
		redactedURL = domainErr.URL
		conflictID = domainErr.ID
	}

	if status >= http.StatusInternalServerError {
		clean := strings.NewReplacer("\r", " ", "\n", " ").Replace(domain.SanitizeErrorText(err.Error()))

		text := fmt.Sprintf("%.512s", clean)
		if len(text) < len(clean) {
			text += "..."
		}

		slog.Error("request failed", "code", string(code), "error", text)
	}

	writeJSON(w, status, errorResponse{Error: string(code), ID: conflictID, URL: redactedURL})
}

func statusForCode(code domain.ErrorCode) int {
	switch code {
	case domain.ErrInvalidPageUrl,
		domain.ErrFeedUrlInvalid,
		domain.ErrFeedItemUrlMissing,
		domain.ErrInvalidOpml,
		domain.ErrInvalidTitle, domain.ErrInvalidFolderName,
		domain.ErrInvalidRetention,
		domain.ErrInvalidBrowserlessSetting,
		domain.ErrInvalidSMTPSetting,
		domain.ErrInvalidKindleSetting,
		domain.ErrInvalidAPITokenName,
		domain.ErrAPITokenLimitExceeded,
		domain.ErrSavedPageLimitExceeded,
		domain.ErrFeedItemBudgetExceeded,
		domain.ErrRequestFailed:
		return http.StatusBadRequest
	case domain.ErrUnauthorized, domain.ErrInvalidCredentials:
		return http.StatusUnauthorized
	case domain.ErrForbidden:
		return http.StatusForbidden
	case domain.ErrFeedItemNotFound, domain.ErrFolderNotFound:
		return http.StatusNotFound
	case domain.ErrSavedPageAlreadyExists,
		domain.ErrFeedAlreadyExists,
		domain.ErrFolderAlreadyExists,
		domain.ErrKindleSendInProgress:
		return http.StatusConflict
	case domain.ErrArticleEmptyContent,
		domain.ErrWebpageFetcherError,
		domain.ErrArticleExtractorError,
		domain.ErrFetchFeedError,
		domain.ErrFeedParserError,
		domain.ErrSMTPNotConfigured,
		domain.ErrKindleNotConfigured:
		return http.StatusUnprocessableEntity
	case domain.ErrTooManyRequests:
		return http.StatusTooManyRequests
	default:
		return http.StatusInternalServerError
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	return decodeJSONWithLimit(w, r, maxRequestBodyBytes, dst)
}

func decodeStrictJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	return decodeJSONReader(w, r, maxRequestBodyBytes, dst, true)
}

func decodeJSONWithLimit(w http.ResponseWriter, r *http.Request, maxBytes int64, dst any) error {
	return decodeJSONReader(w, r, maxBytes, dst, false)
}

func decodeJSONReader(w http.ResponseWriter, r *http.Request, maxBytes int64, dst any, disallowUnknown bool) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)

	dec := json.NewDecoder(r.Body)
	if disallowUnknown {
		dec.DisallowUnknownFields()
	}

	if err := dec.Decode(dst); err != nil {
		return domain.NewError(domain.ErrRequestFailed, err)
	}

	// Reject a second JSON token so `{"read":true}{"read":false}` cannot smuggle
	// ambiguous trailing payloads without allocating an arbitrary value tree.
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return domain.NewError(domain.ErrRequestFailed, nil)
	}

	return nil
}

func formatTimestamp(value time.Time) string {
	return value.UTC().Format(time.RFC3339)
}

func formatTimestampPtr(value *time.Time) *string {
	return toPtr(value, formatTimestamp)
}

type listResponse[T any] struct {
	Items []T `json:"items"`
}
