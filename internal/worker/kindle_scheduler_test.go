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

func TestStartSchedulerChecksImmediatelyAndEveryMinute(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"startup", "periodic"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				claims := []domain.ClaimedKindleSend{scheduledClaim()}
				if name == "periodic" {
					claims = append([]domain.ClaimedKindleSend{{}}, claims...)
				}

				sends := &fakeKindleSendRepository{dueClaims: claims}
				sender := newTestKindleSender(t, KindleConfig{
					KindleSends: sends,
					EPUBBuilder: &fakeEPUBBuilder{},
					MailSender:  &fakeMailSender{},
					Now:         time.Now,
				})

				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				startedAt := time.Now()
				go sender.StartScheduler(ctx)

				synctest.Wait()
				if got := sends.dueCalls; got != 1 {
					t.Fatalf("startup schedule checks = %d, want 1", got)
				}

				wantStartedAt := startedAt
				if name == "periodic" {
					time.Sleep(time.Minute - time.Nanosecond)
					synctest.Wait()
					if sends.dueCalls != 1 || len(sends.createdList()) != 0 {
						t.Fatal("scheduler checked again before one minute elapsed")
					}

					time.Sleep(time.Nanosecond)
					synctest.Wait()
					if got := sends.dueCalls; got != 2 {
						t.Fatalf("schedule checks at one minute = %d, want 2", got)
					}

					wantStartedAt = startedAt.Add(time.Minute)
				}

				created := sends.createdList()
				if len(created) != 1 || !created[0].StartedAt.Equal(wantStartedAt) {
					t.Fatalf("created sends = %+v, want one started at %v", created, wantStartedAt)
				}

				if completed := sends.completedList(); len(completed) != 1 || completed[0].status != domain.KindleStatusSucceeded {
					t.Fatalf("completed sends = %+v, want one successful send", completed)
				}
			})
		})
	}
}

func TestCheckScheduleLoggedConsecutiveFailuresAndReset(t *testing.T) {
	t.Parallel()

	dbErr := domain.NewError(domain.ErrSettingRepositoryError, errors.New("db error for https://alice:secret@example.com/db"))
	sends := &fakeKindleSendRepository{}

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
	sender.checkScheduleLogged(context.Background())
	sender.checkScheduleLogged(context.Background())

	if got := fatals.Count(); got != 0 {
		t.Fatalf("OnFatal calls after 2 new failures = %d, want 0", got)
	}

	sender.checkScheduleLogged(context.Background())
	sender.checkScheduleLogged(context.Background())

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

func TestCheckScheduleLoggedKeepsFailureStreakWhenBusy(t *testing.T) {
	t.Parallel()

	dbErr := domain.NewError(domain.ErrSettingRepositoryError, errors.New("schedule query failed"))
	sends := &fakeKindleSendRepository{}
	var fatals fatalRecorder

	sender := newTestKindleSender(t, KindleConfig{KindleSends: sends, OnFatal: fatals.Record})
	sends.setClaimError(dbErr)
	sender.checkScheduleLogged(t.Context())
	sender.checkScheduleLogged(t.Context())

	sender.running = true
	sender.checkScheduleLogged(t.Context())
	sender.running = false

	if got := sends.dueCalls; got != 2 {
		t.Fatalf("ClaimDueSend calls after busy tick = %d, want 2", got)
	}

	if got := fatals.Count(); got != 0 {
		t.Fatalf("OnFatal calls after busy tick = %d, want 0", got)
	}

	sender.checkScheduleLogged(t.Context())

	got := fatals.Errors()
	if len(got) != 1 || !errors.Is(got[0], dbErr) {
		t.Fatalf("OnFatal errors after third database failure = %v, want one wrapping %v", got, dbErr)
	}
}

func TestCheckScheduleLoggedIgnoresCanceledFailures(t *testing.T) {
	t.Parallel()

	dbErr := domain.NewError(domain.ErrSettingRepositoryError, errors.New("schedule query failed"))
	sends := &fakeKindleSendRepository{}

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

	sends := &fakeKindleSendRepository{}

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
