package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestKindleSendRepoCreateAndRecover(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	repo := store.KindleSends()

	startedAt := time.Date(2024, 5, 1, 8, 0, 0, 0, time.UTC)
	if _, err := repo.ClaimManualSend(ctx, domain.NewID(), startedAt); err == nil {
		t.Fatal("expected KindleNotConfigured before settings exist")
	} else {
		requireCode(t, err, domain.ErrKindleNotConfigured)
	}

	// The schedule was set a day ago, so its stored next send (04-30 09:00 UTC) is overdue.
	configureKindleDeliveryForTest(t, store, domain.KindleSettings{
		Language:    domain.KindleLanguageChinese,
		KindleEmail: "reader@kindle.com",
		Schedule:    &domain.KindleSchedule{Hour: 9, Minute: 0, Timezone: "UTC"},
	}, startedAt.Add(-24*time.Hour))

	claimed, err := repo.ClaimManualSend(ctx, domain.NewID(), startedAt)
	if err != nil {
		t.Fatalf("claim manual send: %v", err)
	}

	record := claimed.Record
	if !claimed.Claimed || record.Status != domain.KindleStatusRunning || record.ArticleCount != 0 || record.BookCount != 0 || record.FinishedAt != nil {
		t.Fatalf("claimed manual send = %+v", claimed)
	}

	if claimed.Delivery.KindleEmail != "reader@kindle.com" || claimed.Delivery.SMTP.Host != "smtp.example.com" {
		t.Fatalf("claimed delivery = %+v", claimed.Delivery)
	}

	if claimed.ScheduleLocation != nil || !claimed.ScheduledFor.IsZero() {
		t.Fatalf("manual claim carries schedule data: %+v", claimed)
	}

	overdueAt := time.Date(2024, 4, 30, 9, 0, 0, 0, time.UTC)
	requireNextSendAt(t, store, &overdueAt)

	if _, err := repo.ClaimManualSend(ctx, domain.NewID(), startedAt.Add(time.Minute)); err == nil {
		t.Fatal("expected a send in progress error")
	} else {
		requireCode(t, err, domain.ErrKindleSendInProgress)
	}

	// A due scheduled claim skips without writing while a manual send runs.
	skipped, err := repo.ClaimDueSend(ctx, domain.NewID(), startedAt.Add(time.Minute), false)
	if err != nil {
		t.Fatalf("claim due send while active: %v", err)
	}

	if skipped.Claimed {
		t.Fatalf("expected due send to skip while manual send is running: %+v", skipped)
	}

	// A skipped scheduled claim leaves the occurrence due.
	requireNextSendAt(t, store, &overdueAt)

	recent, err := repo.ListRecent(ctx)
	if err != nil {
		t.Fatalf("list recent sends: %v", err)
	}

	if len(recent) != 1 || recent[0].ID != record.ID {
		t.Fatalf("recent sends = %+v", recent)
	}

	finishedAt := startedAt.Add(2 * time.Minute)
	if err := repo.CompleteSend(ctx, record.ID, domain.KindleStatusSucceeded, nil, finishedAt); err != nil {
		t.Fatalf("complete send: %v", err)
	}

	recent, err = repo.ListRecent(ctx)
	if err != nil {
		t.Fatalf("list recent sends after completion: %v", err)
	}

	if len(recent) != 1 || recent[0].Status != domain.KindleStatusSucceeded || recent[0].Error != nil {
		t.Fatalf("recent sends after completion = %+v", recent)
	}

	if recent[0].FinishedAt == nil || !recent[0].FinishedAt.Equal(finishedAt) {
		t.Fatalf("completed send finished at = %v, want %v", recent[0].FinishedAt, finishedAt)
	}

	requireNextSendAt(t, store, &overdueAt)

	// With the manual send finished, the still-unclaimed occurrence fires once the slot is free.
	dueClaimAt := time.Date(2024, 5, 1, 9, 30, 0, 0, time.UTC)
	dueClaim, err := repo.ClaimDueSend(ctx, domain.NewID(), dueClaimAt, false)
	if err != nil {
		t.Fatalf("claim due send: %v", err)
	}

	if !dueClaim.Claimed || dueClaim.Record.Trigger != domain.KindleTriggerScheduled {
		t.Fatalf("due claim = %+v", dueClaim)
	}

	crashed := dueClaim.Record

	if want := time.Date(2024, 5, 1, 9, 0, 0, 0, time.UTC); !dueClaim.ScheduledFor.Equal(want) {
		t.Fatalf("due claim scheduled for = %v, want %v", dueClaim.ScheduledFor, want)
	}

	requireNextSendAt(t, store, ptrTime(time.Date(2024, 5, 2, 9, 0, 0, 0, time.UTC)))

	recoveredAt := startedAt.Add(time.Hour)
	if err := repo.RecoverRunningOnStartup(ctx, recoveredAt); err != nil {
		t.Fatalf("recover running sends: %v", err)
	}

	recent, err = repo.ListRecent(ctx)
	if err != nil {
		t.Fatalf("list recent sends after recovery: %v", err)
	}

	if len(recent) != 2 || recent[0].ID != crashed.ID {
		t.Fatalf("recent sends after recovery = %+v", recent)
	}

	if recent[0].Status != domain.KindleStatusFailed {
		t.Fatalf("recovered send status = %q, want failed", recent[0].Status)
	}

	if recent[0].Error == nil || *recent[0].Error != "server restarted while send was in progress" {
		t.Fatalf("recovered send error = %v", recent[0].Error)
	}

	if recent[0].FinishedAt == nil || !recent[0].FinishedAt.Equal(recoveredAt) {
		t.Fatalf("recovered send finished at = %v, want %v", recent[0].FinishedAt, recoveredAt)
	}

	failure := "smtp rejected https://user:secret@example.com/feed"
	if err := repo.CompleteSend(ctx, crashed.ID, domain.KindleStatusFailed, &failure, recoveredAt.Add(time.Minute)); err != nil {
		t.Fatalf("complete failed send: %v", err)
	}

	recent, err = repo.ListRecent(ctx)
	if err != nil {
		t.Fatalf("list recent sends after failure: %v", err)
	}

	if recent[0].Error == nil || *recent[0].Error != "smtp rejected https://example.com/feed" {
		t.Fatalf("sanitized send error = %v", recent[0].Error)
	}
}
