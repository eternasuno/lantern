package worker

import (
	"context"
	"errors"
	"github.com/eternasuno/lantern/internal/domain"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestDeliverBooksUsesDetachedRecordContextAndChecksCancelBeforeNextBook(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
	baseCtx, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()

	page := domain.SavedPage{ID: "page-1", URL: testURL(t, "https://example.com/page"), Title: "Page", Content: "body"}
	books := []domain.EPUBBook{
		{Title: "book-1", SavedPageIDs: []string{"page-1"}, ArticleCount: 1},
		{Title: "book-2", FeedItemIDs: []string{"item-1"}, ArticleCount: 1},
	}

	var recordCtxErr error
	sends := &fakeKindleSendRepository{
		savedPages: []domain.SavedPage{page},
		onRecord: func(ctx context.Context) {
			recordCtxErr = ctx.Err()
		},
	}

	mailCalls := 0
	mailer := &fakeMailSender{
		send: func(ctx context.Context, delivery domain.KindleDelivery, book domain.EPUBBook) error {
			mailCalls++
			// Cancel job context right as book 1 is accepted by SMTP.
			cancelBase()

			return nil
		},
	}

	sender := newTestKindleSender(t, KindleConfig{
		BaseCtx:     baseCtx,
		KindleSends: sends,
		EPUBBuilder: &fakeEPUBBuilder{build: func(ctx context.Context, dateStr string, articles []domain.KindleArticle) ([]domain.EPUBBook, error) {
			return books, nil
		}},
		MailSender: mailer,
		Now:        func() time.Time { return now },
	})

	if _, err := sender.EnqueueManual(context.Background()); err != nil {
		t.Fatalf("EnqueueManual() error = %v", err)
	}

	sender.Wait()

	if mailCalls != 1 {
		t.Fatalf("SendEPUB calls = %d, want 1 (book 2 must not start after cancel)", mailCalls)
	}

	if recordCtxErr != nil {
		t.Fatalf("RecordBookAccepted ctx.Err() = %v, want nil detached context", recordCtxErr)
	}

	if accepted := sends.acceptedList(); len(accepted) != 1 || accepted[0].bookIndex != 0 || !slices.Equal(accepted[0].savedPageIDs, []string{"page-1"}) {
		t.Fatalf("accepted books = %+v, want book 1 recorded despite cancel", accepted)
	}

	completed := sends.completedList()
	if len(completed) != 1 || completed[0].status != domain.KindleStatusFailed {
		t.Fatalf("completed sends = %+v, want failed after cancel", completed)
	}
}

func TestRunJobRetriesRecordBookAcceptedWithoutResendingMail(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
		page := domain.SavedPage{ID: "page-1", URL: testURL(t, "https://example.com/page"), Title: "Page", Content: "body"}
		books := []domain.EPUBBook{
			{Title: "book-1", SavedPageIDs: []string{"page-1"}, ArticleCount: 1},
			{Title: "book-2", FeedItemIDs: []string{"item-1"}, ArticleCount: 1},
		}

		sends := &fakeKindleSendRepository{
			savedPages:    []domain.SavedPage{page},
			recordFailure: 2,
		}
		mailer := &fakeMailSender{}

		sender := newTestKindleSender(t, KindleConfig{
			KindleSends: sends,
			EPUBBuilder: &fakeEPUBBuilder{build: func(ctx context.Context, dateStr string, articles []domain.KindleArticle) ([]domain.EPUBBook, error) {
				return books, nil
			}},
			MailSender: mailer,
			Now:        func() time.Time { return now },
		})

		if _, err := sender.EnqueueManual(context.Background()); err != nil {
			t.Fatalf("EnqueueManual() error = %v", err)
		}

		sender.Wait()

		if sent := mailer.sentList(); len(sent) != 2 {
			t.Fatalf("mails sent = %d, want 2 (one per book)", len(sent))
		}

		if calls := sends.recordCallsList(); calls != 4 {
			t.Fatalf("RecordBookAccepted calls = %d, want 4", calls)
		}

		accepted := sends.acceptedList()
		if len(accepted) != 2 || accepted[0].bookIndex != 0 || accepted[1].bookIndex != 1 {
			t.Fatalf("accepted books = %+v, want book indexes 0 and 1", accepted)
		}

		completed := sends.completedList()
		if len(completed) != 1 || completed[0].status != domain.KindleStatusSucceeded || completed[0].errSummary != nil {
			t.Fatalf("completed sends = %+v, want succeeded", completed)
		}
	})
}

func TestRecordBookAcceptedReportsFatalAfterRetriesExhausted(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
		page := domain.SavedPage{ID: "page-1", URL: testURL(t, "https://example.com/page"), Title: "Page", Content: "body"}
		books := []domain.EPUBBook{
			{Title: "book-1", SavedPageIDs: []string{"page-1"}, ArticleCount: 1},
			{Title: "book-2", FeedItemIDs: []string{"item-1"}, ArticleCount: 1},
		}

		repoErr := errors.New("record failed for https://alice:secret@example.com/db")
		var fatals fatalRecorder

		sends := &fakeKindleSendRepository{
			savedPages: []domain.SavedPage{page},
			recordErr:  repoErr,
		}
		mailer := &fakeMailSender{}
		sender := newTestKindleSender(t, KindleConfig{
			KindleSends: sends,
			EPUBBuilder: &fakeEPUBBuilder{build: func(ctx context.Context, dateStr string, articles []domain.KindleArticle) ([]domain.EPUBBook, error) {
				return books, nil
			}},
			MailSender: mailer,
			Now:        func() time.Time { return now },
			OnFatal:    fatals.Record,
		})

		record, err := sender.EnqueueManual(context.Background())
		if err != nil {
			t.Fatalf("EnqueueManual() error = %v", err)
		}

		sender.Wait()

		if sent := mailer.sentList(); len(sent) != 1 {
			t.Fatalf("mails sent = %d, want 1", len(sent))
		}

		if calls := sends.recordCallsList(); calls != 3 {
			t.Fatalf("RecordBookAccepted calls = %d, want 3", calls)
		}

		if accepted := sends.acceptedList(); len(accepted) != 0 {
			t.Fatalf("accepted books = %+v, want none", accepted)
		}

		gotFatal := fatals.Errors()
		if len(gotFatal) != 1 {
			t.Fatalf("OnFatal calls = %d, want 1", len(gotFatal))
		}

		fatalErr := gotFatal[0]
		if !errors.Is(fatalErr, repoErr) {
			t.Fatalf("fatal error = %v, want wrapping %v", fatalErr, repoErr)
		}

		if !strings.Contains(fatalErr.Error(), record.ID) || !strings.Contains(fatalErr.Error(), "book_index=0") {
			t.Fatalf("fatal error %q missing send_id %q or book_index=0", fatalErr.Error(), record.ID)
		}

		if strings.Contains(fatalErr.Error(), "alice:secret") {
			t.Fatalf("fatal error leaks credentials: %q", fatalErr.Error())
		}

		completed := sends.completedList()
		if len(completed) != 1 || completed[0].status != domain.KindleStatusFailed {
			t.Fatalf("completed sends = %+v, want failed", completed)
		}

		if completed[0].errSummary == nil || *completed[0].errSummary != "record failed for https://example.com/db" {
			t.Fatalf("completed summary = %v, want sanitized error", completed[0].errSummary)
		}

		if sender.IsRunning() {
			t.Fatal("IsRunning() = true after fatal receipt failure")
		}
	})
}

func TestRecordBookAcceptedDoesNotReportFatalOnShutdown(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
		baseCtx, cancelBase := context.WithCancel(context.Background())
		defer cancelBase()

		page := domain.SavedPage{ID: "page-1", URL: testURL(t, "https://example.com/page"), Title: "Page", Content: "body"}
		book := domain.EPUBBook{Title: "book-1", SavedPageIDs: []string{"page-1"}, ArticleCount: 1}

		sends := &fakeKindleSendRepository{
			savedPages: []domain.SavedPage{page},
			recordErr:  errors.New("record failed"),
			onRecord: func(context.Context) {
				cancelBase()
			},
		}
		sender := newTestKindleSender(t, KindleConfig{
			BaseCtx:     baseCtx,
			KindleSends: sends,
			EPUBBuilder: &fakeEPUBBuilder{build: func(ctx context.Context, dateStr string, articles []domain.KindleArticle) ([]domain.EPUBBook, error) {
				return []domain.EPUBBook{book}, nil
			}},
			MailSender: &fakeMailSender{},
			Now:        func() time.Time { return now },
		})

		if _, err := sender.EnqueueManual(context.Background()); err != nil {
			t.Fatalf("EnqueueManual() error = %v", err)
		}

		sender.Wait()

		if calls := sends.recordCallsList(); calls != 3 {
			t.Fatalf("RecordBookAccepted calls = %d, want 3", calls)
		}

		completed := sends.completedList()
		if len(completed) != 1 || completed[0].status != domain.KindleStatusFailed {
			t.Fatalf("completed sends = %+v, want failed", completed)
		}

		if sender.IsRunning() {
			t.Fatal("IsRunning() = true after shutdown")
		}
	})
}

func TestRecordBookAcceptedDoesNotReportFatalOnMissingSend(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
	page := domain.SavedPage{ID: "page-1", URL: testURL(t, "https://example.com/page"), Title: "Page", Content: "body"}
	book := domain.EPUBBook{Title: "book-1", SavedPageIDs: []string{"page-1"}, ArticleCount: 1}

	sends := &fakeKindleSendRepository{
		savedPages: []domain.SavedPage{page},
		recordErr:  domain.ErrKindleSendNotFound,
	}
	sender := newTestKindleSender(t, KindleConfig{
		KindleSends: sends,
		EPUBBuilder: &fakeEPUBBuilder{build: func(ctx context.Context, dateStr string, articles []domain.KindleArticle) ([]domain.EPUBBook, error) {
			return []domain.EPUBBook{book}, nil
		}},
		MailSender: &fakeMailSender{},
		Now:        func() time.Time { return now },
	})

	if _, err := sender.EnqueueManual(context.Background()); err != nil {
		t.Fatalf("EnqueueManual() error = %v", err)
	}

	sender.Wait()

	if calls := sends.recordCallsList(); calls != 1 {
		t.Fatalf("RecordBookAccepted calls = %d, want 1 when send record is missing", calls)
	}

	completed := sends.completedList()
	if len(completed) != 1 || completed[0].status != domain.KindleStatusFailed {
		t.Fatalf("completed sends = %+v, want failed", completed)
	}

	if sender.IsRunning() {
		t.Fatal("IsRunning() = true after missing send receipt failure")
	}
}
