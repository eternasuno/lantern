package worker

import (
	"context"
	"errors"
	"github.com/eternasuno/lantern/internal/domain"
	"testing"
	"time"
)

func TestCheckScheduleStartsDueSend(t *testing.T) {
	t.Parallel()

	claimedAt := time.Date(2026, 3, 15, 15, 30, 0, 0, time.UTC)
	afterMidnight := time.Date(2026, 3, 15, 16, 30, 0, 0, time.UTC)

	claim := scheduledClaim()
	claim.Delivery.KindleEmail = "new@kindle.com"
	page := domain.SavedPage{ID: "page-1", URL: testURL(t, "https://example.com/page"), Title: "Page", Content: "body"}
	sends := &fakeKindleSendRepository{dueClaims: []domain.ClaimedKindleSend{claim}, savedPages: []domain.SavedPage{page}}
	builder := &fakeEPUBBuilder{build: func(dateStr string) ([]domain.EPUBBook, error) {
		return []domain.EPUBBook{{SavedPageIDs: []string{"page-1"}, ArticleCount: 1}}, nil
	}}
	mailer := &fakeMailSender{}

	sender := newTestKindleSender(t, KindleConfig{
		KindleSends: sends,
		EPUBBuilder: builder,
		MailSender:  mailer,
		Now:         sequenceClock(claimedAt, afterMidnight),
	})

	if _, err := sender.checkSchedule(context.Background()); err != nil {
		t.Fatalf("checkSchedule() error = %v", err)
	}

	sender.Wait()

	created := sends.createdList()
	if len(created) != 1 {
		t.Fatalf("created sends = %d, want 1", len(created))
	}

	if created[0].Trigger != domain.KindleTriggerScheduled || created[0].Status != domain.KindleStatusRunning {
		t.Fatalf("created send = %+v", created[0])
	}

	if !created[0].StartedAt.Equal(claimedAt) {
		t.Fatalf("created startedAt = %v, want %v", created[0].StartedAt, claimedAt)
	}

	completed := sends.completedList()
	if len(completed) != 1 || completed[0].status != domain.KindleStatusSucceeded {
		t.Fatalf("completed sends = %+v", completed)
	}

	if builder.callCount() != 1 {
		t.Fatalf("epub builds = %d, want 1", builder.callCount())
	}

	// In Shanghai, the occurrence, claim, and later clock reading fall on March 14, 15, and 16.
	if got := builder.captured().dateStr; got != "2026-03-14" {
		t.Fatalf("epub date = %q, want 2026-03-14 (the claimed occurrence's date in the schedule timezone)", got)
	}

	mails := mailer.sentList()
	if len(mails) != 1 || mails[0].delivery.KindleEmail != claim.Delivery.KindleEmail {
		t.Fatalf("sent mails = %+v, want one delivery to %s", mails, claim.Delivery.KindleEmail)
	}
}

func TestCheckScheduleSkipsWhenNotDueOrUnconfigured(t *testing.T) {
	t.Parallel()

	sends := &fakeKindleSendRepository{dueClaims: []domain.ClaimedKindleSend{{}}}
	sender := newTestKindleSender(t, KindleConfig{KindleSends: sends})

	if _, err := sender.checkSchedule(context.Background()); err != nil {
		t.Fatalf("checkSchedule() error = %v", err)
	}

	sender.Wait()

	if calls := sends.dueCalls; calls != 1 {
		t.Fatalf("ClaimDueSend calls = %d, want 1", calls)
	}

	if completed := sends.completedList(); len(completed) != 0 || sender.IsRunning() {
		t.Fatalf("completed sends = %+v, slot busy = %v after an empty claim", completed, sender.IsRunning())
	}
}

func TestCheckScheduleReturnsClaimError(t *testing.T) {
	t.Parallel()

	want := errors.New("claim failed")
	now := time.Date(2026, 3, 14, 10, 30, 0, 0, time.UTC)

	sends := &fakeKindleSendRepository{claimErr: want}

	sender := newTestKindleSender(t, KindleConfig{
		KindleSends: sends,
		Now:         func() time.Time { return now },
	})

	if _, err := sender.checkSchedule(context.Background()); !errors.Is(err, want) {
		t.Fatalf("checkSchedule() error = %v, want %v", err, want)
	}

	if sender.IsRunning() {
		t.Fatal("IsRunning() = true after ClaimDueSend failure")
	}
}

func TestCheckScheduleSkipsBusySlotAndClaimsWhenFree(t *testing.T) {
	t.Parallel()

	sends := &fakeKindleSendRepository{dueClaims: []domain.ClaimedKindleSend{scheduledClaim()}}
	sender := newTestKindleSender(t, KindleConfig{KindleSends: sends})
	sender.running = true

	if _, err := sender.checkSchedule(t.Context()); err != nil {
		t.Fatalf("checkSchedule() with a busy slot: %v", err)
	}

	if calls := sends.dueCalls; calls != 0 {
		t.Fatalf("ClaimDueSend calls with a busy slot = %d, want 0", calls)
	}

	sender.running = false

	if _, err := sender.checkSchedule(t.Context()); err != nil {
		t.Fatalf("checkSchedule() with a free slot: %v", err)
	}

	sender.Wait()

	if calls := sends.dueCalls; calls != 1 {
		t.Fatalf("ClaimDueSend calls after slot release = %d, want 1", calls)
	}

	if created := sends.createdList(); len(created) != 1 || created[0].Trigger != domain.KindleTriggerScheduled {
		t.Fatalf("created sends = %+v, want one scheduled send", created)
	}
}
