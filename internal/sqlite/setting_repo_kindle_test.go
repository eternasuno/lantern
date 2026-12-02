package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestSettingRepoKindle(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	repo := store.Settings()

	now := time.Date(2024, 6, 1, 8, 0, 0, 0, time.UTC)
	kindle := domain.KindleSettings{
		Language:    domain.KindleLanguageChinese,
		KindleEmail: "reader@kindle.com",
		Schedule:    &domain.KindleSchedule{Hour: 8, Minute: 30, Timezone: "Asia/Shanghai"},
	}

	if err := repo.UpdateKindle(ctx, kindle, now); err == nil {
		t.Fatal("expected an SMTP not configured error")
	} else {
		requireCode(t, err, domain.ErrSMTPNotConfigured)
	}

	settings, err := repo.Get(ctx)
	if err != nil {
		t.Fatalf("get settings after rejected kindle update: %v", err)
	}

	if settings.SMTP != nil || settings.Kindle != nil {
		t.Fatalf("settings after rejected kindle update = %+v", settings)
	}

	requireNextSendAt(t, store, nil)

	smtp := domain.SMTPSettings{
		SenderEmail: "sender@example.com",
		Host:        "smtp.example.com",
		Port:        587,
		Security:    domain.SMTPSecuritySTARTTLS,
		User:        ptr("smtp-user"),
		Password:    ptr("smtp-password"),
	}
	if err := repo.UpdateSMTP(ctx, smtp); err != nil {
		t.Fatalf("update smtp: %v", err)
	}

	if err := repo.UpdateKindle(ctx, kindle, now); err != nil {
		t.Fatalf("update kindle: %v", err)
	}

	settings, err = repo.Get(ctx)
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}

	if settings.SMTP == nil || settings.Kindle == nil {
		t.Fatalf("expected both smtp and kindle settings, got %+v", settings)
	}

	assertSMTPSettings(t, *settings.SMTP, smtp)
	assertKindleSettings(t, *settings.Kindle, kindle)

	// 08:30 Shanghai on 2024-06-01 is 00:30 UTC, already past at 08:00 UTC.
	requireNextSendAt(t, store, ptrTime(time.Date(2024, 6, 2, 0, 30, 0, 0, time.UTC)))

	manualOnly := domain.KindleSettings{Language: domain.KindleLanguageChinese, KindleEmail: "reader@kindle.com"}
	if err := repo.UpdateKindle(ctx, manualOnly, now.Add(time.Hour)); err != nil {
		t.Fatalf("update kindle without schedule: %v", err)
	}

	settings, err = repo.Get(ctx)
	if err != nil {
		t.Fatalf("get settings after clearing schedule: %v", err)
	}

	if settings.Kindle == nil {
		t.Fatal("kindle settings are missing after clearing the schedule")
	}

	assertKindleSettings(t, *settings.Kindle, manualOnly)
	requireNextSendAt(t, store, nil)

	scheduleColumnsSet := `SELECT COUNT(*) FROM setting WHERE send_hour IS NOT NULL OR send_minute IS NOT NULL OR timezone IS NOT NULL`
	if got := countRows(t, store, scheduleColumnsSet); got != 0 {
		t.Fatalf("schedule columns set after clearing the schedule = %d rows, want all NULL", got)
	}
}

func TestSettingRepoGetReportsCorruptStoredScheduleAsRepositoryError(t *testing.T) {
	t.Parallel()

	for name, assignment := range corruptScheduleAssignments {
		t.Run(name, func(t *testing.T) {
			store := newTestStore(t)
			configureDailyScheduleForTest(t, store, domain.KindleSchedule{Hour: 9, Minute: 0, Timezone: "UTC"}, time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC))
			corruptStoredSchedule(t, store, assignment)

			_, err := store.Settings().Get(context.Background())
			requireCode(t, err, domain.ErrSettingRepositoryError)
		})
	}
}

func TestSettingRepoKindleNextSendAt(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	configureManualKindleForTest(t, store)

	base := time.Date(2024, 6, 1, 8, 0, 0, 0, time.UTC)
	at := func(hours int) time.Time { return base.Add(time.Duration(hours) * time.Hour) }
	utc := func(day, hour, minute int) *time.Time {
		return ptrTime(time.Date(2024, 6, day, hour, minute, 0, 0, time.UTC))
	}

	// Each step builds on the previous one: the rule depends on the stored state.
	steps := []struct {
		name     string
		now      time.Time
		email    string
		schedule *domain.KindleSchedule
		want     *time.Time
	}{
		{"enable schedule", at(0), "reader@kindle.com", &domain.KindleSchedule{Hour: 8, Minute: 30, Timezone: "UTC"}, utc(1, 8, 30)},
		{"unchanged schedule keeps an overdue next send", at(1), "reader@kindle.com", &domain.KindleSchedule{Hour: 8, Minute: 30, Timezone: "UTC"}, utc(1, 8, 30)},
		{"hour change recomputes", at(2), "reader@kindle.com", &domain.KindleSchedule{Hour: 9, Minute: 30, Timezone: "UTC"}, utc(2, 9, 30)},
		{"minute change recomputes", at(3), "reader@kindle.com", &domain.KindleSchedule{Hour: 9, Minute: 35, Timezone: "UTC"}, utc(2, 9, 35)},
		{"timezone change recomputes", at(4), "reader@kindle.com", &domain.KindleSchedule{Hour: 9, Minute: 35, Timezone: "Asia/Tokyo"}, utc(2, 0, 35)},
		{"email change keeps the next send", at(5), "other@kindle.com", &domain.KindleSchedule{Hour: 9, Minute: 35, Timezone: "Asia/Tokyo"}, utc(2, 0, 35)},
		{"disable deletes the row", at(6), "other@kindle.com", nil, nil},
		{"re-enable the same schedule recomputes", at(48), "other@kindle.com", &domain.KindleSchedule{Hour: 9, Minute: 35, Timezone: "Asia/Tokyo"}, utc(4, 0, 35)},
	}

	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			kindle := domain.KindleSettings{
				Language:    domain.KindleLanguageChinese,
				KindleEmail: step.email,
				Schedule:    step.schedule,
				// Caller-supplied values are ignored: next_send_at is runtime state.
				NextSendAt: ptrTime(time.Unix(1, 0)),
			}
			if err := store.Settings().UpdateKindle(ctx, kindle, step.now); err != nil {
				t.Fatalf("update kindle: %v", err)
			}

			settings, err := store.Settings().Get(ctx)
			if err != nil || settings.Kindle == nil {
				t.Fatalf("get settings: (%+v, %v)", settings, err)
			}

			assertKindleSettings(t, *settings.Kindle, kindle)
			requireNextSendAt(t, store, step.want)
		})
	}
}

func TestSettingRepoKindleNextSendAtSkipsSpringForwardGap(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	configureManualKindleForTest(t, store)

	// 02:30 does not exist in America/New_York on 2024-03-10, when 02:00 jumps to 03:00.
	kindle := domain.KindleSettings{
		Language:    domain.KindleLanguageChinese,
		KindleEmail: "reader@kindle.com",
		Schedule:    &domain.KindleSchedule{Hour: 2, Minute: 30, Timezone: "America/New_York"},
	}
	now := time.Date(2024, 3, 9, 12, 0, 0, 0, time.UTC)
	if err := store.Settings().UpdateKindle(context.Background(), kindle, now); err != nil {
		t.Fatalf("update kindle: %v", err)
	}

	// The next send is 02:30 EDT on 2024-03-11 (UTC-4), not a shifted time on the gap day.
	requireNextSendAt(t, store, ptrTime(time.Date(2024, 3, 11, 6, 30, 0, 0, time.UTC)))
}

func TestSettingRepoKindleRejectsOutOfRangeScheduleWithoutHoldingTheWriter(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	configureManualKindleForTest(t, store)

	now := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	for _, schedule := range []domain.KindleSchedule{
		{Hour: 24, Minute: 0, Timezone: "UTC"},
		{Hour: 8, Minute: 60, Timezone: "UTC"},
	} {
		kindle := domain.KindleSettings{Language: domain.KindleLanguageChinese, KindleEmail: "reader@kindle.com", Schedule: &schedule}
		requireCode(t, store.Settings().UpdateKindle(context.Background(), kindle, now), domain.ErrInvalidKindleSetting)
	}

	requireNextSendAt(t, store, nil)

	if err := store.Settings().UpdateRetention(context.Background(), 50); err != nil {
		t.Fatalf("write after rejected schedule: %v", err)
	}
}
