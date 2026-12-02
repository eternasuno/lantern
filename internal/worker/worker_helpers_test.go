package worker

import (
	"context"
	"errors"
	"github.com/eternasuno/reader/internal/domain"
	"sync"
	"testing"
	"time"
)

const testWaitTimeout = 3 * time.Second

func ptrTo[T any](value T) *T {
	return &value
}

func testURL(t *testing.T, raw string) domain.NormalizedURL {
	t.Helper()

	normalized, err := domain.ParseNormalizedURL(raw, domain.ErrFeedUrlInvalid)
	if err != nil {
		t.Fatalf("ParseNormalizedURL(%q) error = %v", raw, err)
	}

	return normalized
}

func waitFor(t *testing.T, condition func() bool, message string) {
	t.Helper()

	deadline := time.Now().Add(testWaitTimeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}

		time.Sleep(2 * time.Millisecond)
	}

	t.Fatalf("timed out waiting for %s", message)
}

func requireErrorCode(t *testing.T, err error, code domain.ErrorCode) {
	t.Helper()

	var domainErr *domain.DomainError
	if !errors.As(err, &domainErr) {
		t.Fatalf("error = %v, want domain error %s", err, code)
	}

	if domainErr.Code != code {
		t.Fatalf("error code = %s, want %s", domainErr.Code, code)
	}
}

type fatalRecorder struct {
	mu   sync.Mutex
	errs []error
}

func (r *fatalRecorder) Record(err error) {
	r.mu.Lock()
	r.errs = append(r.errs, err)
	r.mu.Unlock()
}

func (r *fatalRecorder) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.errs)
}

func (r *fatalRecorder) Errors() []error {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]error(nil), r.errs...)
}

func newTestKindleSender(t *testing.T, cfg KindleConfig) *KindleSender {
	t.Helper()

	if cfg.Now == nil {
		cfg.Now = func() time.Time { return time.Date(2026, 3, 15, 8, 0, 0, 0, time.UTC) }
	}

	if cfg.BaseCtx == nil {
		cfg.BaseCtx = context.Background()
	}

	if cfg.OnFatal == nil {
		cfg.OnFatal = func(err error) {
			t.Errorf("unexpected fatal: %v", err)
		}
	}

	return NewKindleSender(cfg)
}

func newTestRefreshQueue(t *testing.T, cfg RefreshConfig) *RefreshQueue {
	t.Helper()

	if cfg.OnFatal == nil {
		cfg.OnFatal = func(err error) {
			t.Errorf("unexpected fatal: %v", err)
		}
	}

	return NewRefreshQueue(cfg)
}

func configuredSMTPSettings() domain.SMTPSettings {
	return domain.SMTPSettings{
		SenderEmail: "sender@example.com",
		Host:        "smtp.example.com",
		Port:        587,
		Security:    domain.SMTPSecuritySTARTTLS,
		User:        ptrTo("smtp-user"),
		Password:    ptrTo("smtp-password"),
	}
}

func configuredKindleSettings() domain.KindleSettings {
	return domain.KindleSettings{Language: domain.KindleLanguageChinese, KindleEmail: "reader@kindle.com"}
}

func configuredDeliverySettings() domain.Settings {
	smtp := configuredSMTPSettings()
	kindle := configuredKindleSettings()

	return domain.Settings{
		SMTP:   &smtp,
		Kindle: &kindle,
	}
}

// sequenceClock returns each time in order, then repeats the last one.
func sequenceClock(times ...time.Time) domain.Clock {
	var (
		mu   sync.Mutex
		next int
	)

	return func() time.Time {
		mu.Lock()
		defer mu.Unlock()

		current := times[min(next, len(times)-1)]
		next++

		return current
	}
}
