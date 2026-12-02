package worker

import (
	"context"
	"errors"
	"github.com/eternasuno/reader/internal/domain"
	"sync"
	"testing"
	"time"
)

func TestCheckScheduleStartsDueSend(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 17, 0, 0, 0, time.UTC)

	settings := &fakeSettingRepository{settings: scheduledDeliverySettings(dueShanghaiOccurrence())}
	page := domain.SavedPage{ID: "page-1", URL: testURL(t, "https://example.com/page"), Title: "Page", Content: "body"}
	sends := &fakeKindleSendRepository{settingsRepo: settings, savedPages: []domain.SavedPage{page}}
	builder := &fakeEPUBBuilder{}

	sender := newTestKindleSender(t, KindleConfig{
		KindleSends: sends,
		EPUBBuilder: builder,
		MailSender:  &fakeMailSender{},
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

	// The claim advances the stored next send time, so the same occurrence is not due again.
	if got := storedNextSendAt(t, settings); !got.Equal(nextShanghaiOccurrence()) {
		t.Fatalf("stored next send time = %v, want %v", got, nextShanghaiOccurrence())
	}

	if err := sender.CheckSchedule(context.Background()); err != nil {
		t.Fatalf("second CheckSchedule() error = %v", err)
	}

	sender.Wait()

	if created := sends.createdList(); len(created) != 1 {
		t.Fatalf("created sends after second check = %d, want 1", len(created))
	}
}

func TestScheduledBookDateIgnoresClockCrossingLocalMidnightAfterClaim(t *testing.T) {
	t.Parallel()

	// The claim happens at 23:30 on 2026-03-14 in Shanghai; every later clock
	// reading is already past local midnight.
	claimedAt := time.Date(2026, 3, 14, 15, 30, 0, 0, time.UTC)
	afterMidnight := time.Date(2026, 3, 14, 16, 30, 0, 0, time.UTC)

	settings := &fakeSettingRepository{settings: scheduledDeliverySettings(dueShanghaiOccurrence())}
	page := domain.SavedPage{ID: "page-1", URL: testURL(t, "https://example.com/page"), Title: "Page", Content: "body"}
	sends := &fakeKindleSendRepository{settingsRepo: settings, savedPages: []domain.SavedPage{page}}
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

	now := time.Date(2026, 3, 14, 10, 30, 0, 0, time.UTC)

	cases := []struct {
		name      string
		configure func(settings *domain.Settings)
	}{
		{
			name: "missing smtp and kindle",
			configure: func(settings *domain.Settings) {
				settings.SMTP = nil
				settings.Kindle = nil
			},
		},
		{
			name: "smtp configured but kindle nil",
			configure: func(settings *domain.Settings) {
				settings.Kindle = nil
			},
		},
		{
			name: "kindle configured but smtp nil",
			configure: func(settings *domain.Settings) {
				settings.SMTP = nil
			},
		},
		{
			name: "next send time still in the future",
			configure: func(settings *domain.Settings) {
				settings.Kindle.NextSendAt = ptrTo(nextShanghaiOccurrence())
			},
		},
		{
			name: "schedule without a stored next send time",
			configure: func(settings *domain.Settings) {
				settings.Kindle.NextSendAt = nil
			},
		},
		{
			name: "scheduled sending off",
			configure: func(settings *domain.Settings) {
				settings.Kindle.Schedule = nil
				settings.Kindle.NextSendAt = nil
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			deliverySettings := scheduledDeliverySettings(dueShanghaiOccurrence())
			tc.configure(&deliverySettings)
			sends := &fakeKindleSendRepository{settingsRepo: &fakeSettingRepository{settings: deliverySettings}}

			sender := newTestKindleSender(t, KindleConfig{
				KindleSends: sends,
				Now:         func() time.Time { return now },
			})

			if err := sender.CheckSchedule(context.Background()); err != nil {
				t.Fatalf("CheckSchedule() error = %v", err)
			}

			if created := sends.createdList(); len(created) != 0 {
				t.Fatalf("created sends = %d, want 0", len(created))
			}
		})
	}
}

func TestCheckScheduleReturnsClaimError(t *testing.T) {
	t.Parallel()

	want := errors.New("claim failed")
	now := time.Date(2026, 3, 14, 10, 30, 0, 0, time.UTC)

	settings := &fakeSettingRepository{settings: scheduledDeliverySettings(dueShanghaiOccurrence())}
	sends := &fakeKindleSendRepository{settingsRepo: settings, claimErr: want}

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

func TestCheckScheduleDoesNotSendToOldAddressAfterSettingsChange(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 10, 30, 0, 0, time.UTC)
	deliverySettings := scheduledDeliverySettings(dueShanghaiOccurrence())
	deliverySettings.Kindle.KindleEmail = "old@kindle.com"

	settings := &fakeSettingRepository{settings: deliverySettings}
	page := domain.SavedPage{ID: "page-1", URL: testURL(t, "https://example.com/page"), Title: "Page", Content: "body"}
	mailer := &fakeMailSender{}

	sends := &fakeKindleSendRepository{
		settingsRepo: settings,
		savedPages:   []domain.SavedPage{page},
		beforeClaim: func() {
			// Simulate user editing Kindle email between scheduler wakeup and claim transaction.
			updated := *deliverySettings.Kindle
			updated.KindleEmail = "new@kindle.com"
			_ = settings.UpdateKindle(context.Background(), updated, now)
		},
	}

	sender := newTestKindleSender(t, KindleConfig{
		KindleSends: sends,
		EPUBBuilder: &fakeEPUBBuilder{build: func(ctx context.Context, dateStr string, articles []domain.KindleArticle) ([]domain.EPUBBook, error) {
			return []domain.EPUBBook{{SavedPageIDs: []string{"page-1"}, ArticleCount: 1}}, nil
		}},
		MailSender: mailer,
		Now:        func() time.Time { return now },
	})

	if err := sender.CheckSchedule(context.Background()); err != nil {
		t.Fatalf("CheckSchedule() error = %v", err)
	}

	sender.Wait()

	mails := mailer.sentList()
	if len(mails) != 1 || mails[0].delivery.KindleEmail != "new@kindle.com" {
		t.Fatalf("sent mails = %+v, want delivery to new@kindle.com only", mails)
	}
}

func TestCheckScheduleDefersWhileRunningThenFiresOnLaterTick(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 10, 30, 0, 0, time.UTC)

	settings := &fakeSettingRepository{settings: scheduledDeliverySettings(dueShanghaiOccurrence())}
	page := domain.SavedPage{ID: "page-1", URL: testURL(t, "https://example.com/page"), Title: "Page", Content: "body"}
	sends := &fakeKindleSendRepository{settingsRepo: settings, savedPages: []domain.SavedPage{page}}

	started := make(chan struct{}, 1)
	release := make(chan struct{})
	builder := &fakeEPUBBuilder{build: func(ctx context.Context, dateStr string, articles []domain.KindleArticle) ([]domain.EPUBBook, error) {
		started <- struct{}{}
		<-release

		return nil, nil
	}}

	sender := newTestKindleSender(t, KindleConfig{
		KindleSends: sends,
		EPUBBuilder: builder,
		MailSender:  &fakeMailSender{},
		Now:         func() time.Time { return now },
	})

	if _, err := sender.EnqueueManual(context.Background()); err != nil {
		t.Fatalf("EnqueueManual() error = %v", err)
	}

	select {
	case <-started:
	case <-time.After(testWaitTimeout):
		t.Fatal("timed out waiting for manual job to start")
	}

	if err := sender.CheckSchedule(context.Background()); err != nil {
		t.Fatalf("CheckSchedule() while busy error = %v", err)
	}

	created := sends.createdList()
	if len(created) != 1 || created[0].Trigger != domain.KindleTriggerManual {
		t.Fatalf("created sends = %+v, want the manual send only", created)
	}

	if got := storedNextSendAt(t, settings); !got.Equal(dueShanghaiOccurrence()) {
		t.Fatalf("stored next send time after a busy tick = %v, want %v (a busy tick must leave the schedule due)", got, dueShanghaiOccurrence())
	}

	close(release)
	sender.Wait()

	if err := sender.CheckSchedule(context.Background()); err != nil {
		t.Fatalf("CheckSchedule() after the manual send finished error = %v", err)
	}

	sender.Wait()

	created = sends.createdList()
	if len(created) != 2 || created[1].Trigger != domain.KindleTriggerScheduled {
		t.Fatalf("created sends = %+v, want manual then scheduled", created)
	}

	if got := storedNextSendAt(t, settings); !got.Equal(nextShanghaiOccurrence()) {
		t.Fatalf("stored next send time after the later tick = %v, want %v", got, nextShanghaiOccurrence())
	}
}

func TestCheckScheduleDoesNotOrphanRunningRowWhileJobReleasesSlot(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 10, 30, 0, 0, time.UTC)

	settings := &fakeSettingRepository{settings: scheduledDeliverySettings(dueShanghaiOccurrence())}
	sends := &fakeKindleSendRepository{settingsRepo: settings}

	// Pause the first job after its terminal status is committed but before it
	// can take the sender mutex to release the in-process slot.
	committed := make(chan struct{})
	release := make(chan struct{})

	var pauseOnce sync.Once

	sends.afterComplete = func() {
		pauseOnce.Do(func() {
			close(committed)
			<-release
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

	select {
	case <-committed:
	case <-time.After(testWaitTimeout):
		t.Fatal("timed out waiting for the first job to commit its terminal status")
	}

	if sends.hasRunningRow() || !sender.IsRunning() {
		t.Fatalf("precondition: running row = %v, slot busy = %v, want no row and a busy slot", sends.hasRunningRow(), sender.IsRunning())
	}

	if err := sender.CheckSchedule(context.Background()); err != nil {
		t.Fatalf("CheckSchedule() while the slot is releasing error = %v", err)
	}

	if created := sends.createdList(); len(created) != 1 {
		t.Fatalf("created sends = %d, want 1 (manual only)", len(created))
	}

	if sends.hasRunningRow() {
		t.Fatal("CheckSchedule inserted a running row that no job will ever complete")
	}

	close(release)
	sender.Wait()

	if sender.IsRunning() || sends.hasRunningRow() {
		t.Fatalf("after release: slot busy = %v, running row = %v, want both clear", sender.IsRunning(), sends.hasRunningRow())
	}

	// The deferred occurrence is still due and starts on the freed slot.
	if err := sender.CheckSchedule(context.Background()); err != nil {
		t.Fatalf("CheckSchedule() on the freed slot error = %v", err)
	}

	sender.Wait()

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
