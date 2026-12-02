package worker

import (
	"context"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eternasuno/lantern/internal/domain"
)

const (
	fatalFailureStreak = 3
	maxLogErrorBytes   = 512
)

func startTicker(interval time.Duration) (<-chan time.Time, func()) {
	ticker := time.NewTicker(interval)

	return ticker.C, ticker.Stop
}

func tickLoop(ctx context.Context, ticks <-chan time.Time, fn func(context.Context)) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticks:
			fn(ctx)
		}
	}
}

// logFailure logs err at level after removing secrets, flattening line breaks,
// and truncating to maxLogErrorBytes on a UTF-8 boundary.
func logFailure(level slog.Level, msg string, err error, attrs ...any) {
	args := make([]any, 0, len(attrs)+2)
	args = append(args, attrs...)
	args = append(args, "error", boundedLogError(err))
	slog.Log(context.Background(), level, msg, args...)
}

func boundedLogError(err error) string {
	if err == nil {
		return ""
	}

	clean := strings.NewReplacer("\r", " ", "\n", " ").Replace(domain.SanitizeErrorText(err.Error()))
	if len(clean) <= maxLogErrorBytes {
		return clean
	}

	const truncatedSuffix = "..."

	limit := maxLogErrorBytes - len(truncatedSuffix)
	for limit > 0 && !utf8.ValidString(clean[:limit]) {
		limit--
	}

	return clean[:limit] + truncatedSuffix
}
