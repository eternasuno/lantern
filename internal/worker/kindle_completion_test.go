package worker

import (
	"context"
	"errors"
	"github.com/eternasuno/lantern/internal/domain"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestCompleteSendStopsRetryingWhenBaseCtxCanceled(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
	baseCtx, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()

	attempts := make(chan struct{}, 3)
	sends := &fakeKindleSendRepository{
		completeFailure: 100,
		onComplete:      func(error) { attempts <- struct{}{} },
	}
	sender := newTestKindleSender(t, KindleConfig{
		BaseCtx:     baseCtx,
		KindleSends: sends,
		EPUBBuilder: &fakeEPUBBuilder{},
		MailSender:  &fakeMailSender{},
		Now:         func() time.Time { return now },
	})
	backoffs, resume := controlBackoff(sender)

	if _, err := sender.EnqueueManual(context.Background()); err != nil {
		t.Fatalf("EnqueueManual() error = %v", err)
	}

	<-attempts
	<-backoffs
	resume <- struct{}{}
	<-attempts
	<-backoffs
	cancelBase()

	sender.Wait()

	if sender.IsRunning() {
		t.Fatal("IsRunning() = true after shutdown")
	}
}

func TestCompleteSendWritesKnownOutcomeWhenCanceledDuringBackoff(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
	baseCtx, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()

	page := domain.SavedPage{ID: "page-1", URL: testURL(t, "https://example.com/page"), Title: "Page", Content: "body"}
	book := domain.EPUBBook{Title: "book-1", SavedPageIDs: []string{"page-1"}, ArticleCount: 1}
	sends := &fakeKindleSendRepository{savedPages: []domain.SavedPage{page}, completeFailure: 1}
	mailer := &fakeMailSender{}

	sender := newTestKindleSender(t, KindleConfig{
		BaseCtx:     baseCtx,
		KindleSends: sends,
		EPUBBuilder: &fakeEPUBBuilder{build: func(ctx context.Context, dateStr string, articles []domain.KindleArticle) ([]domain.EPUBBook, error) {
			return []domain.EPUBBook{book}, nil
		}},
		MailSender: mailer,
		Now:        func() time.Time { return now },
	})
	backoffs, _ := controlBackoff(sender)

	if _, err := sender.EnqueueManual(context.Background()); err != nil {
		t.Fatalf("EnqueueManual() error = %v", err)
	}

	// The book is delivered and the first terminal write fails, so the job now
	// sleeps in its terminal-write backoff.
	<-backoffs
	if calls := sends.completeCallsList(); calls != 1 {
		t.Fatalf("terminal writes at first backoff = %d, want 1", calls)
	}

	cancelBase()

	sender.Wait()

	if sent := mailer.sentList(); len(sent) != 1 {
		t.Fatalf("mails sent = %d, want 1", len(sent))
	}

	if accepted := sends.acceptedList(); len(accepted) != 1 {
		t.Fatalf("accepted books = %d, want 1", len(accepted))
	}

	completed := sends.completedList()
	if len(completed) != 2 {
		t.Fatalf("CompleteSend calls = %d, want the failed attempt plus one detached write", len(completed))
	}

	for i, write := range completed {
		if write.status != domain.KindleStatusSucceeded || write.errSummary != nil {
			t.Fatalf("write %d = %+v, want the known succeeded outcome without an error", i, write)
		}
	}

	detached := completed[1]
	if detached.ctxErr != nil || !detached.hasDeadline {
		t.Fatalf("final write ctx err = %v, deadline = %v, want a live bounded context", detached.ctxErr, detached.hasDeadline)
	}

	if sends.hasRunningRow() {
		t.Fatal("send is still persisted as running after shutdown")
	}

	if sender.IsRunning() {
		t.Fatal("IsRunning() = true after the job finished")
	}
}

func TestRunJobCompletesWithoutCanceledContext(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
	page := domain.SavedPage{ID: "page-1", URL: testURL(t, "https://example.com/page"), Title: "Page", Content: "body"}
	sends := &fakeKindleSendRepository{savedPages: []domain.SavedPage{page}}

	baseCtx, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()

	sender := newTestKindleSender(t, KindleConfig{
		BaseCtx:     baseCtx,
		KindleSends: sends,
		EPUBBuilder: &fakeEPUBBuilder{build: func(ctx context.Context, dateStr string, articles []domain.KindleArticle) ([]domain.EPUBBook, error) {
			cancelBase()

			return nil, context.Canceled
		}},
		MailSender: &fakeMailSender{},
		Now:        func() time.Time { return now },
	})

	if _, err := sender.EnqueueManual(context.Background()); err != nil {
		t.Fatalf("EnqueueManual() error = %v", err)
	}

	sender.Wait()

	completed := sends.completedList()
	if len(completed) != 1 || completed[0].status != domain.KindleStatusFailed {
		t.Fatalf("completed sends = %+v, want one failed send", completed)
	}

	if completed[0].ctxErr != nil || !completed[0].hasDeadline {
		t.Fatalf("completion context error = %v, deadline = %v; want live and deadline-bound", completed[0].ctxErr, completed[0].hasDeadline)
	}
	if sends.hasRunningRow() {
		t.Fatal("running row remains after completion")
	}
}

func TestTerminalStatusRetriesTransientFailureWithinBudget(t *testing.T) {
	t.Parallel()

	sends := &fakeKindleSendRepository{completeFailure: 2}
	sender := newTestKindleSender(t, KindleConfig{
		KindleSends: sends,
		EPUBBuilder: &fakeEPUBBuilder{},
		MailSender:  &fakeMailSender{},
	})

	if _, err := sender.EnqueueManual(context.Background()); err != nil {
		t.Fatal(err)
	}

	sender.Wait()

	completed := sends.completedList()
	if len(completed) != 3 || completed[2].status != domain.KindleStatusSucceeded {
		t.Fatalf("completed = %+v, want 2 failed attempts then succeeded", completed)
	}

	if sender.IsRunning() || sends.hasRunningRow() {
		t.Fatalf("running = %v, row running = %v, want both false", sender.IsRunning(), sends.hasRunningRow())
	}
}

func TestTerminalStatusReportsFatalAfterBudgetExhaustion(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		repoErr := errors.New("db error for https://alice:secret@example.com/db")
		var fatals fatalRecorder

		sends := &fakeKindleSendRepository{completeErr: repoErr}
		sender := newTestKindleSender(t, KindleConfig{
			KindleSends: sends,
			EPUBBuilder: &fakeEPUBBuilder{},
			MailSender:  &fakeMailSender{},
			OnFatal:     fatals.Record,
		})
		sender.completeRetryBudget = 15 * time.Millisecond
		sender.completeBaseBackoff = time.Millisecond
		sender.waitBackoff = sleepWithContext

		record, err := sender.EnqueueManual(context.Background())
		if err != nil {
			t.Fatal(err)
		}

		sender.Wait()

		gotFatal := fatals.Errors()
		if len(gotFatal) != 1 {
			t.Fatalf("OnFatal calls = %d, want 1", len(gotFatal))
		}

		fatalErr := gotFatal[0]
		if !errors.Is(fatalErr, repoErr) {
			t.Fatalf("fatal error = %v, want wrapping %v", fatalErr, repoErr)
		}

		if !strings.Contains(fatalErr.Error(), record.ID) || !strings.Contains(fatalErr.Error(), string(domain.KindleStatusSucceeded)) {
			t.Fatalf("fatal error %q missing send_id %q or status", fatalErr.Error(), record.ID)
		}

		if strings.Contains(fatalErr.Error(), "alice:secret") {
			t.Fatalf("fatal error leaks credentials: %q", fatalErr.Error())
		}

		if sender.IsRunning() {
			t.Fatal("IsRunning() = true after fatal terminal write failure")
		}
	})
}

func TestTerminalStatusReleasesSlotWithoutFatalOnMissingSend(t *testing.T) {
	t.Parallel()

	sends := &fakeKindleSendRepository{completeErr: domain.ErrKindleSendNotFound}
	sender := newTestKindleSender(t, KindleConfig{
		KindleSends: sends,
		EPUBBuilder: &fakeEPUBBuilder{},
		MailSender:  &fakeMailSender{},
	})

	if _, err := sender.EnqueueManual(context.Background()); err != nil {
		t.Fatal(err)
	}

	sender.Wait()

	if sends.completeCallsList() != 1 || sender.IsRunning() {
		t.Fatalf("attempts = %d, running = %v, want 1 and false", sends.completeCallsList(), sender.IsRunning())
	}
}

func controlBackoff(sender *KindleSender) (<-chan struct{}, chan<- struct{}) {
	entered := make(chan struct{}, 1)
	resume := make(chan struct{})
	sender.waitBackoff = func(ctx context.Context, _ time.Duration) bool {
		entered <- struct{}{}

		select {
		case <-resume:
			return true
		case <-ctx.Done():
			return false
		}
	}

	return entered, resume
}
