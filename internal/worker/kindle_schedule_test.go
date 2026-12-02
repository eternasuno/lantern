package worker

import (
	"context"
	"errors"
	"github.com/eternasuno/lantern/internal/domain"
	"sync"
	"testing"
	"time"
)

func TestCheckScheduleStartsDueSend(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 17, 0, 0, 0, time.UTC)

	claim := scheduledClaim()
	claim.Delivery.KindleEmail = "new@kindle.com"
	page := domain.SavedPage{ID: "page-1", URL: testURL(t, "https://example.com/page"), Title: "Page", Content: "body"}
	sends := &fakeKindleSendRepository{dueClaims: []domain.ClaimedKindleSend{claim}, savedPages: []domain.SavedPage{page}}
	builder := &fakeEPUBBuilder{build: func(ctx context.Context, dateStr string, articles []domain.KindleArticle) ([]domain.EPUBBook, error) {
		return []domain.EPUBBook{{SavedPageIDs: []string{"page-1"}, ArticleCount: 1}}, nil
	}}
	mailer := &fakeMailSender{}

	sender := newTestKindleSender(t, KindleConfig{
		KindleSends: sends,
		EPUBBuilder: builder,
		MailSender:  mailer,
		Now:         func() time.Time { return now },
	})

	if err := sender.CheckSchedule(context.Background()); err != nil {
		t.Fatalf("CheckSchedule() error = %v", err)
	}

	sender.Wait()

	created := sends.createdList()
	if len(created) != 1 {
		t.Fatalf("created sends = %d, want 1", len(created))
	}

	if created[0].Trigger != domain.KindleTriggerScheduled || created[0].Status != domain.KindleStatusRunning {
		t.Fatalf("created send = %+v", created[0])
	}

	if !created[0].StartedAt.Equal(now) {
		t.Fatalf("created startedAt = %v, want %v", created[0].StartedAt, now)
	}

	completed := sends.completedList()
	if len(completed) != 1 || completed[0].status != domain.KindleStatusSucceeded {
		t.Fatalf("completed sends = %+v", completed)
	}

	// The worker clock is already on 2026-03-15 in Shanghai; the book carries the
	// date of the occurrence it was claimed for.
	if got := builder.captured().dateStr; got != "2026-03-14" {
		t.Fatalf("epub date = %q, want 2026-03-14 (the claimed occurrence's date in the schedule timezone)", got)
	}

	mails := mailer.sentList()
	if len(mails) != 1 || mails[0].delivery.KindleEmail != claim.Delivery.KindleEmail {
		t.Fatalf("sent mails = %+v, want one delivery to %s", mails, claim.Delivery.KindleEmail)
	}
}

func TestScheduledBookDateIgnoresClockCrossingLocalMidnightAfterClaim(t *testing.T) {
	t.Parallel()

	// The claim happens at 23:30 on 2026-03-14 in Shanghai; every later clock
	// reading is already past local midnight.
	claimedAt := time.Date(2026, 3, 14, 15, 30, 0, 0, time.UTC)
	afterMidnight := time.Date(2026, 3, 14, 16, 30, 0, 0, time.UTC)

	page := domain.SavedPage{ID: "page-1", URL: testURL(t, "https://example.com/page"), Title: "Page", Content: "body"}
	sends := &fakeKindleSendRepository{dueClaims: []domain.ClaimedKindleSend{scheduledClaim()}, savedPages: []domain.SavedPage{page}}
	builder := &fakeEPUBBuilder{}

	sender := newTestKindleSender(t, KindleConfig{
		KindleSends: sends,
		EPUBBuilder: builder,
		MailSender:  &fakeMailSender{},
		Now:         sequenceClock(claimedAt, afterMidnight),
	})

	if err := sender.CheckSchedule(context.Background()); err != nil {
		t.Fatalf("CheckSchedule() error = %v", err)
	}

	sender.Wait()

	if builder.callCount() != 1 {
		t.Fatalf("epub builds = %d, want 1", builder.callCount())
	}

	if got := builder.captured().dateStr; got != "2026-03-14" {
		t.Fatalf("epub date = %q, want 2026-03-14 (the claimed occurrence's date, not the later worker clock's 2026-03-15)", got)
	}
}

func TestCheckScheduleSkipsWhenNotDueOrUnconfigured(t *testing.T) {
	t.Parallel()

	sends := &fakeKindleSendRepository{dueClaims: []domain.ClaimedKindleSend{{}}}
	sender := newTestKindleSender(t, KindleConfig{KindleSends: sends})

	if err := sender.CheckSchedule(context.Background()); err != nil {
		t.Fatalf("CheckSchedule() error = %v", err)
	}

	sender.Wait()

	if len(sends.dueSlotBusy) != 1 || sends.dueSlotBusy[0] {
		t.Fatalf("claim slot flags = %v, want one idle claim attempt", sends.dueSlotBusy)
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

	if err := sender.CheckSchedule(context.Background()); !errors.Is(err, want) {
		t.Fatalf("CheckSchedule() error = %v, want %v", err, want)
	}

	if sender.IsRunning() {
		t.Fatal("IsRunning() = true after ClaimDueSend failure")
	}
}

func TestCheckScheduleDoesNotOrphanRunningRowWhileJobReleasesSlot(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 10, 30, 0, 0, time.UTC)

	sends := &fakeKindleSendRepository{dueClaims: []domain.ClaimedKindleSend{{}, scheduledClaim()}}

	// Pause the first job after its terminal status is committed but before it
	// can take the sender mutex to release the in-process slot.
	committed := make(chan struct{})
	release := make(chan struct{})

	var pauseOnce sync.Once

	sends.afterComplete = func() {
		pauseOnce.Do(func() {
			close(committed)
			select {
			case <-release:
			case <-t.Context().Done():
			}
		})
	}

	sender := newTestKindleSender(t, KindleConfig{
		KindleSends: sends,
		EPUBBuilder: &fakeEPUBBuilder{},
		MailSender:  &fakeMailSender{},
		Now:         func() time.Time { return now },
	})

	if _, err := sender.EnqueueManual(context.Background()); err != nil {
		t.Fatalf("EnqueueManual() error = %v", err)
	}

	<-committed

	if sends.hasRunningRow() || !sender.IsRunning() {
		t.Fatalf("precondition: running row = %v, slot busy = %v, want no row and a busy slot", sends.hasRunningRow(), sender.IsRunning())
	}

	if err := sender.CheckSchedule(context.Background()); err != nil {
		t.Fatalf("CheckSchedule() while the slot is releasing error = %v", err)
	}

	if len(sends.dueSlotBusy) != 1 || !sends.dueSlotBusy[0] {
		t.Fatalf("claim slot flags = %v, want one busy claim attempt", sends.dueSlotBusy)
	}

	if completed := sends.completedList(); len(completed) != 1 || !sender.IsRunning() {
		t.Fatalf("completed sends = %+v, slot busy = %v, want only the manual send and a busy slot", completed, sender.IsRunning())
	}

	if sends.hasRunningRow() {
		t.Fatal("CheckSchedule inserted a running row that no job will ever complete")
	}

	close(release)
	sender.Wait()

	if sender.IsRunning() || sends.hasRunningRow() {
		t.Fatalf("after release: slot busy = %v, running row = %v, want both clear", sender.IsRunning(), sends.hasRunningRow())
	}

	if err := sender.CheckSchedule(context.Background()); err != nil {
		t.Fatalf("CheckSchedule() on the freed slot error = %v", err)
	}

	sender.Wait()

	if len(sends.dueSlotBusy) != 2 || sends.dueSlotBusy[1] {
		t.Fatalf("claim slot flags = %v, want a second attempt with a free slot", sends.dueSlotBusy)
	}

	created := sends.createdList()
	if len(created) != 2 || created[1].Trigger != domain.KindleTriggerScheduled {
		t.Fatalf("created sends = %+v, want manual then scheduled", created)
	}

	completed := sends.completedList()
	if len(completed) != 2 || completed[1].sendID != created[1].ID || completed[1].status != domain.KindleStatusSucceeded {
		t.Fatalf("completed sends = %+v, want the scheduled send completed", completed)
	}

	if sender.IsRunning() || sends.hasRunningRow() {
		t.Fatalf("final state: slot busy = %v, running row = %v, want both clear", sender.IsRunning(), sends.hasRunningRow())
	}
}
