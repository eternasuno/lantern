package worker

import (
	"context"
	"errors"
	"github.com/eternasuno/lantern/internal/domain"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRunJobEmptyUnreadSucceedsWithoutMail(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
	sends := &fakeKindleSendRepository{}
	builder := &fakeEPUBBuilder{}
	mailer := &fakeMailSender{}

	sender := newTestKindleSender(t, KindleConfig{
		KindleSends: sends,
		EPUBBuilder: builder,
		MailSender:  mailer,
		Now:         func() time.Time { return now },
	})

	if _, err := sender.EnqueueManual(context.Background()); err != nil {
		t.Fatalf("EnqueueManual() error = %v", err)
	}

	sender.Wait()

	if builder.callCount() != 0 {
		t.Fatalf("BuildBooks calls = %d, want 0", builder.callCount())
	}

	if len(mailer.sentList()) != 0 {
		t.Fatal("SendEPUB called for an empty library")
	}

	completed := sends.completedList()
	if len(completed) != 1 || completed[0].status != domain.KindleStatusSucceeded || completed[0].errSummary != nil {
		t.Fatalf("completed sends = %+v", completed)
	}
}

func TestRunJobFailures(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
	page := domain.SavedPage{ID: "page-1", URL: testURL(t, "https://example.com/page"), Title: "Page", Content: "body"}
	book := domain.EPUBBook{Title: "book", Filename: "book.epub", SavedPageIDs: []string{"page-1"}, ArticleCount: 1}

	cases := []struct {
		name        string
		configure   func(sends *fakeKindleSendRepository, builder *fakeEPUBBuilder, mailer *fakeMailSender)
		wantSummary string
		wantCreated int
	}{
		{
			name: "unread list failure",
			configure: func(sends *fakeKindleSendRepository, builder *fakeEPUBBuilder, mailer *fakeMailSender) {
				sends.listErr = errors.New("list failed for https://alice:secret@example.com/x")
			},
			wantSummary: "list failed for https://example.com/x",
			wantCreated: 1,
		},
		{
			name: "epub build failure",
			configure: func(sends *fakeKindleSendRepository, builder *fakeEPUBBuilder, mailer *fakeMailSender) {
				builder.build = func(ctx context.Context, dateStr string, articles []domain.KindleArticle) ([]domain.EPUBBook, error) {
					return nil, errors.New("build failed")
				}
			},
			wantSummary: "build failed",
			wantCreated: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			sends := &fakeKindleSendRepository{savedPages: []domain.SavedPage{page}}
			builder := &fakeEPUBBuilder{build: func(ctx context.Context, dateStr string, articles []domain.KindleArticle) ([]domain.EPUBBook, error) {
				return []domain.EPUBBook{book}, nil
			}}
			mailer := &fakeMailSender{}
			tc.configure(sends, builder, mailer)

			sender := newTestKindleSender(t, KindleConfig{
				KindleSends: sends,
				EPUBBuilder: builder,
				MailSender:  mailer,
				Now:         func() time.Time { return now },
			})

			if _, err := sender.EnqueueManual(context.Background()); err != nil {
				t.Fatalf("EnqueueManual() error = %v", err)
			}

			sender.Wait()

			completed := sends.completedList()
			if len(completed) != 1 {
				t.Fatalf("completed sends = %d, want 1", len(completed))
			}

			if completed[0].status != domain.KindleStatusFailed {
				t.Fatalf("completed status = %s, want failed", completed[0].status)
			}

			if completed[0].errSummary == nil || *completed[0].errSummary != tc.wantSummary {
				t.Fatalf("completed summary = %v, want %q", completed[0].errSummary, tc.wantSummary)
			}

			if strings.Contains(*completed[0].errSummary, "alice:secret") {
				t.Fatalf("summary leaks credentials: %q", *completed[0].errSummary)
			}

			if want := tc.wantCreated; len(sends.createdList()) != want {
				t.Fatalf("created sends = %d, want %d", len(sends.createdList()), want)
			}
		})
	}
}

func TestRunJobStopsAfterMailFailure(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
	page := domain.SavedPage{ID: "page-1", URL: testURL(t, "https://example.com/page"), Title: "Page", Content: "body"}

	books := []domain.EPUBBook{
		{Title: "book-1", SavedPageIDs: []string{"page-1"}, ArticleCount: 1},
		{Title: "book-2", FeedItemIDs: []string{"item-1"}, ArticleCount: 1},
	}

	sends := &fakeKindleSendRepository{savedPages: []domain.SavedPage{page}}
	builder := &fakeEPUBBuilder{build: func(ctx context.Context, dateStr string, articles []domain.KindleArticle) ([]domain.EPUBBook, error) {
		return books, nil
	}}

	mailCalls := 0
	mailer := &fakeMailSender{}
	mailer.send = func(ctx context.Context, delivery domain.KindleDelivery, book domain.EPUBBook) error {
		mailCalls++
		if mailCalls == 2 {
			return errors.New("smtp rejected book")
		}

		return nil
	}

	sender := newTestKindleSender(t, KindleConfig{
		KindleSends: sends,
		EPUBBuilder: builder,
		MailSender:  mailer,
		Now:         func() time.Time { return now },
	})

	if _, err := sender.EnqueueManual(context.Background()); err != nil {
		t.Fatalf("EnqueueManual() error = %v", err)
	}

	sender.Wait()

	if mailCalls != 2 {
		t.Fatalf("SendEPUB calls = %d, want 2", mailCalls)
	}

	accepted := sends.acceptedList()
	if len(accepted) != 1 || !slices.Equal(accepted[0].savedPageIDs, []string{"page-1"}) {
		t.Fatalf("accepted books = %+v, want only the first book", accepted)
	}

	completed := sends.completedList()
	if len(completed) != 1 || completed[0].status != domain.KindleStatusFailed {
		t.Fatalf("completed sends = %+v, want one failed send", completed)
	}

	if completed[0].errSummary == nil || *completed[0].errSummary != "smtp rejected book" {
		t.Fatalf("summary = %v, want %q", completed[0].errSummary, "smtp rejected book")
	}
}
