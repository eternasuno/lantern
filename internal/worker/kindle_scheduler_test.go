package worker

import (
	"context"
	"errors"
	"github.com/eternasuno/reader/internal/domain"
	"strings"
	"testing"
	"time"
)

func TestStartSchedulerChecksImmediately(t *testing.T) {
	t.Parallel()

	beforeDue := time.Date(2026, 3, 14, 0, 30, 0, 0, time.UTC)
	afterDue := time.Date(2026, 3, 14, 10, 30, 0, 0, time.UTC)

	for _, tc := range []struct {
		name     string
		interval time.Duration
		clock    []time.Time
	}{
		{"startup", time.Hour, []time.Time{afterDue}},
		// The startup check finds nothing due; the clock then passes the stored
		// next send time and a later tick must pick it up.
		{"periodic", 10 * time.Millisecond, []time.Time{beforeDue, afterDue}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			settings := &fakeSettingRepository{settings: scheduledDeliverySettings(dueShanghaiOccurrence())}
			completed := make(chan struct{}, 100)
			sends := &fakeKindleSendRepository{settingsRepo: settings, afterComplete: func() { completed <- struct{}{} }}
			sender := newTestKindleSender(t, KindleConfig{KindleSends: sends, EPUBBuilder: &fakeEPUBBuilder{}, MailSender: &fakeMailSender{}, TickInterval: tc.interval, Now: sequenceClock(tc.clock...)})

			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})

			go func() { sender.StartScheduler(ctx); close(done) }()

			select {
			case <-completed:
			case <-time.After(testWaitTimeout):
				cancel()
				<-done
				sender.Wait()
				t.Fatal("scheduled send did not complete")
			}

			cancel()

			select {
			case <-done:
			case <-time.After(testWaitTimeout):
				t.Fatal("StartScheduler did not return after context cancellation")
			}

			sender.Wait()

			if got := len(sends.createdList()); got != 1 {
				t.Fatalf("created sends = %d, want exactly 1 (later ticks must not resend the occurrence)", got)
			}
		})
	}
}

func TestNewKindleSenderDefaultsToOneMinuteScheduleTick(t *testing.T) {
	t.Parallel()

	sender := newTestKindleSender(t, KindleConfig{})

	if sender.tickInterval != time.Minute {
		t.Fatalf("default tick interval = %v, want %v", sender.tickInterval, time.Minute)
	}
}

func TestCheckScheduleLoggedConsecutiveFailuresAndReset(t *testing.T) {
	t.Parallel()

	dbErr := domain.NewError(domain.ErrSettingRepositoryError, errors.New("db error for https://alice:secret@example.com/db"))
	settings := &fakeSettingRepository{}
	sends := &fakeKindleSendRepository{settingsRepo: settings}

	var fatals fatalRecorder

	sender := newTestKindleSender(t, KindleConfig{
		KindleSends: sends,
		EPUBBuilder: &fakeEPUBBuilder{},
		MailSender:  &fakeMailSender{},
		OnFatal:     fatals.Record,
	})

	// Direct CheckSchedule errors do not increment the scheduler streak.
	sends.setClaimError(dbErr)
	for range 3 {
		if err := sender.CheckSchedule(context.Background()); !errors.Is(err, dbErr) {
			t.Fatalf("CheckSchedule() error = %v, want %v", err, dbErr)
		}
	}

	if got := fatals.Count(); got != 0 {
		t.Fatalf("OnFatal calls after direct CheckSchedule = %d, want 0", got)
	}

	// Two consecutive failures followed by success (not claimed) resets the counter.
	sender.checkScheduleLogged(context.Background())
	sender.checkScheduleLogged(context.Background())
	sends.setClaimError(nil)
	sender.checkScheduleLogged(context.Background())

	if got := fatals.Count(); got != 0 {
		t.Fatalf("OnFatal calls after 2 failures + reset = %d, want 0", got)
	}

	// Three consecutive failures trigger OnFatal exactly once (4th stays 1).
	sends.setClaimError(dbErr)
	for range 4 {
		sender.checkScheduleLogged(context.Background())
	}

	got := fatals.Errors()
	if len(got) != 1 {
		t.Fatalf("OnFatal calls = %d, want 1", len(got))
	}

	if !errors.Is(got[0], dbErr) {
		t.Fatalf("fatal error = %v, want wrapping %v", got[0], dbErr)
	}

	if !strings.Contains(got[0].Error(), "3") {
		t.Fatalf("fatal error %q missing consecutive failure count", got[0].Error())
	}

	if strings.Contains(got[0].Error(), "alice:secret") {
		t.Fatalf("fatal error leaks credentials: %q", got[0].Error())
	}
}

func TestCheckScheduleLoggedIgnoresCanceledFailures(t *testing.T) {
	t.Parallel()

	dbErr := domain.NewError(domain.ErrSettingRepositoryError, errors.New("schedule query failed"))
	settings := &fakeSettingRepository{}
	sends := &fakeKindleSendRepository{settingsRepo: settings}

	var fatals fatalRecorder

	sender := newTestKindleSender(t, KindleConfig{
		KindleSends: sends,
		EPUBBuilder: &fakeEPUBBuilder{},
		MailSender:  &fakeMailSender{},
		OnFatal:     fatals.Record,
	})

	// Repeated context.Canceled errors never trigger OnFatal.
	sends.setClaimError(context.Canceled)
	for range 5 {
		sender.checkScheduleLogged(context.Background())
	}

	if got := fatals.Count(); got != 0 {
		t.Fatalf("OnFatal calls after context.Canceled = %d, want 0", got)
	}

	// Two real failures, then canceled calls (both context.Canceled and canceled ctx),
	// leave the streak at 2 so one more real failure reaches 3.
	sends.setClaimError(dbErr)
	sender.checkScheduleLogged(context.Background())
	sender.checkScheduleLogged(context.Background())

	sends.setClaimError(context.Canceled)
	sender.checkScheduleLogged(context.Background())

	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	sends.setClaimError(dbErr)
	sender.checkScheduleLogged(canceledCtx)

	if got := fatals.Count(); got != 0 {
		t.Fatalf("OnFatal calls before 3rd live failure = %d, want 0", got)
	}

	sender.checkScheduleLogged(context.Background())

	if got := fatals.Count(); got != 1 {
		t.Fatalf("OnFatal calls on 3rd live failure = %d, want 1", got)
	}
}

func TestCheckScheduleLoggedNeverFatalForNonDatabaseErrors(t *testing.T) {
	t.Parallel()

	sends := &fakeKindleSendRepository{settingsRepo: &fakeSettingRepository{}}

	sender := newTestKindleSender(t, KindleConfig{
		KindleSends: sends,
		EPUBBuilder: &fakeEPUBBuilder{},
		MailSender:  &fakeMailSender{},
	})

	validationErr := domain.NewError(domain.ErrInvalidKindleSetting, errors.New("stored send time invalid"))
	for _, failure := range []error{validationErr, errors.New("unclassified")} {
		sends.setClaimError(failure)
		for range 10 {
			sender.checkScheduleLogged(context.Background())
		}
	}
}
