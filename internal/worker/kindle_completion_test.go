package worker

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestTerminalStatusWriteFailureDuringShutdown(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	sends := &fakeKindleSendRepository{completeErr: errors.New("database write failed")}
	sender := newTestKindleSender(t, KindleConfig{KindleSends: sends})
	sender.persistTerminalStatus(ctx, "send-1", domain.KindleStatusSucceeded, nil, sender.now())

	writes := sends.completedList()
	if len(writes) != 1 || writes[0].ctxErr != nil || !writes[0].hasDeadline {
		t.Fatalf("terminal writes = %+v, want one with a live bounded context", writes)
	}
}

func TestRunJobCompletesWithoutCanceledContext(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
	finish := start.Add(time.Minute)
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
		Now:        sequenceClock(start, finish),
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

	if !completed[0].finishedAt.Equal(finish) {
		t.Fatalf("finishedAt = %v, want %v", completed[0].finishedAt, finish)
	}

	if sends.hasRunningRow() {
		t.Fatal("running row remains after completion")
	}
}

func TestTerminalStatusReportsFatalAfterOneWriteFailure(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		repoErr := errors.New("db error for https://alice:secret@example.com/db")
		var fatals fatalRecorder

		sends := &fakeKindleSendRepository{completeErr: repoErr}
		sender := newTestKindleSender(t, KindleConfig{KindleSends: sends, OnFatal: fatals.Record})
		record, err := sender.EnqueueManual(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		sender.Wait()

		if writes := sends.completedList(); len(writes) != 1 || writes[0].status != domain.KindleStatusSucceeded {
			t.Fatalf("terminal writes = %+v, want one succeeded status write", writes)
		}

		gotFatal := fatals.Errors()
		if len(gotFatal) != 1 || !errors.Is(gotFatal[0], repoErr) {
			t.Fatalf("fatal errors = %v, want one wrapping %v", gotFatal, repoErr)
		}

		fatalText := gotFatal[0].Error()
		if !strings.Contains(fatalText, record.ID) || !strings.Contains(fatalText, string(domain.KindleStatusSucceeded)) {
			t.Fatalf("fatal error %q missing send_id %q or status", fatalText, record.ID)
		}

		if strings.Contains(fatalText, "alice:secret") {
			t.Fatalf("fatal error leaks credentials: %q", fatalText)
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

	if len(sends.completedList()) != 1 || sender.IsRunning() {
		t.Fatalf("attempts = %d, running = %v, want 1 and false", len(sends.completedList()), sender.IsRunning())
	}
}
