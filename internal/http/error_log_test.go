package httpserver

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer

	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return &buf
}

func TestWriteErrorLogsSanitizedCauseOnServerError(t *testing.T) {
	logs := captureLogs(t)
	cause := errors.New("query failed for https://user:hunter2@example.com/feed\r\nsecond line")
	rec := httptest.NewRecorder()

	writeError(rec, domain.NewError(domain.ErrFeedRepositoryError, cause))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}

	if got, want := rec.Body.String(), "{\"error\":\"FeedRepositoryError\"}\n"; got != want {
		t.Fatalf("response body = %q, want %q", got, want)
	}

	out := logs.String()
	for _, want := range []string{"request failed", "FeedRepositoryError", "query failed", "example.com/feed  second line"} {
		if !strings.Contains(out, want) {
			t.Fatalf("log %q missing %q", out, want)
		}
	}

	if strings.Contains(out, "hunter2") {
		t.Fatalf("log leaks URL credentials: %s", out)
	}

	if strings.Count(out, "\n") != 1 {
		t.Fatalf("log must be a single line, got %q", out)
	}
}

func TestWriteErrorDoesNotLogClientErrors(t *testing.T) {
	logs := captureLogs(t)

	writeError(httptest.NewRecorder(), domain.NewError(domain.ErrInvalidPageUrl, nil))

	if logs.Len() != 0 {
		t.Fatalf("client error was logged: %s", logs.String())
	}
}

func TestWriteErrorTruncatesLogsOnRuneBoundary(t *testing.T) {
	logs := captureLogs(t)
	limit := strings.Repeat("错", 512)
	for _, tt := range []struct {
		cause string
		want  string
	}{
		{cause: limit, want: limit},
		{cause: limit + strings.Repeat("错", 10), want: limit + "..."},
	} {
		logs.Reset()
		writeError(httptest.NewRecorder(), errors.New(tt.cause))

		_, text, _ := strings.Cut(logs.String(), " error=")
		if got := strings.TrimSuffix(text, "\n"); got != tt.want {
			t.Fatalf("logged error = %q, want %q", got, tt.want)
		}
	}
}
