package sqlite

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestSettingRepoRetention(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	repo := store.Settings()

	settings, err := repo.Get(ctx)
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}

	if settings.Retention != 100 || settings.Browserless != nil {
		t.Fatalf("default settings = %+v, want retention 100 and no browserless", settings)
	}

	if err := repo.UpdateRetention(ctx, 250); err != nil {
		t.Fatalf("update retention: %v", err)
	}

	settings, err = repo.Get(ctx)
	if err != nil {
		t.Fatalf("get settings after retention: %v", err)
	}

	if settings.Retention != 250 {
		t.Fatalf("retention = %d, want 250", settings.Retention)
	}
}

func TestSettingRepoRetentionChangeClearsAllFeedValidators(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		retention int
		clear     bool
	}{
		{"equal", 100, false},
		{"lower", 50, true},
		{"higher", 150, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			store := newTestStore(t)
			first := createFeed(t, store, "First", nil)
			second := createFeed(t, store, "Second", nil)
			validators := domain.FeedValidators{ETag: new(`"v1"`), LastModified: new("Wed, 01 May 2024 08:00:00 GMT")}
			succeedRefresh(t, store, first, domain.FeedSyncMeta{Title: first.Title, Validators: validators}, nil, refreshAt(0))
			succeedRefresh(t, store, second, domain.FeedSyncMeta{Title: second.Title, Validators: validators}, nil, refreshAt(1))

			if err := store.Settings().UpdateRetention(context.Background(), tc.retention); err != nil {
				t.Fatalf("update retention: %v", err)
			}

			want := validators
			if tc.clear {
				want = domain.FeedValidators{}
			}

			claimWithValidators(t, store, refreshAt(31), first, want)
			claimWithValidators(t, store, refreshAt(31), second, want)
		})
	}
}

func TestSettingRepoRetentionOverBudgetLeavesSettingsAndItems(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeed(t, store, "First", nil)
	createFeed(t, store, "Second", nil)
	items := addItems(t, store, feed, 1)

	err := store.Settings().UpdateRetention(ctx, domain.FeedItemBudget/2+1)
	requireCode(t, err, domain.ErrFeedItemBudgetExceeded)

	settings, err := store.Settings().Get(ctx)
	if err != nil || settings.Retention != 100 {
		t.Fatalf("settings after budget rejection = (%+v, %v), want retention 100", settings, err)
	}

	if got := itemIDs(loadTestFeedItems(t, store, feed.ID)); !slices.Equal(got, []string{items[0].ID}) {
		t.Fatalf("items after budget rejection = %v, want original item", got)
	}
}

func TestSettingRepoLowerRetentionPrunesNewestByIDPerFeed(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	first := createFeed(t, store, "First", nil)
	second := createFeed(t, store, "Second", nil)
	addSnapshotItems(t, store, first, 1, 4, 6)
	addSnapshotItems(t, store, second, 2, 3, 5)

	for _, id := range snapshotTestIDs(6, 5) {
		if err := store.FeedItems().SetRead(ctx, id, true); err != nil {
			t.Fatalf("mark newest item read: %v", err)
		}
	}

	if err := store.Settings().UpdateRetention(ctx, 2); err != nil {
		t.Fatalf("lower retention: %v", err)
	}

	settings, err := store.Settings().Get(ctx)
	if err != nil || settings.Retention != 2 {
		t.Fatalf("settings after pruning = (%+v, %v), want retention 2", settings, err)
	}

	for _, test := range []struct {
		feed domain.Feed
		want []string
	}{
		{feed: first, want: snapshotTestIDs(6, 4)},
		{feed: second, want: snapshotTestIDs(5, 3)},
	} {
		got := loadTestFeedItems(t, store, test.feed.ID)
		if !slices.Equal(itemIDs(got), test.want) || !got[0].Read || got[1].Read {
			t.Fatalf("items after pruning %q = %+v, want %v with only newest read", test.feed.Title, got, test.want)
		}
	}
}

func TestSettingRepoEqualOrHigherRetentionDoesNotPrune(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	feed := createFeed(t, store, "Feed", nil)
	if err := store.Settings().UpdateRetention(ctx, 1); err != nil {
		t.Fatalf("set initial retention: %v", err)
	}

	// An upgraded database can still contain rows above its configured retention.
	items := addItems(t, store, feed, 3)
	for _, retention := range []int{1, 2} {
		if err := store.Settings().UpdateRetention(ctx, retention); err != nil {
			t.Fatalf("set retention to %d: %v", retention, err)
		}

		if got, want := itemIDs(loadTestFeedItems(t, store, feed.ID)), []string{items[2].ID, items[1].ID, items[0].ID}; !slices.Equal(got, want) {
			t.Fatalf("items after setting retention to %d = %v, want %v", retention, got, want)
		}
	}
}

func TestSettingRepoServices(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	repo := store.Settings()

	smtp := testSMTPSettings()

	if err := repo.UpdateSMTP(ctx, smtp); err != nil {
		t.Fatalf("update smtp: %v", err)
	}

	settings, err := repo.Get(ctx)
	if err != nil {
		t.Fatalf("get settings after smtp: %v", err)
	}

	if settings.SMTP == nil {
		t.Fatal("smtp settings are missing")
	}

	if settings.Kindle != nil {
		t.Fatalf("kindle settings should be nil before UpdateKindle: %+v", settings.Kindle)
	}

	assertSMTPSettings(t, *settings.SMTP, smtp)

	smtpWithoutPassword := smtp
	smtpWithoutPassword.Password = nil
	if err := repo.UpdateSMTP(ctx, smtpWithoutPassword); err != nil {
		t.Fatalf("update smtp without password: %v", err)
	}

	settings, err = repo.Get(ctx)
	if err != nil {
		t.Fatalf("get settings after nil smtp password: %v", err)
	}

	if settings.SMTP == nil || settings.SMTP.Password == nil || *settings.SMTP.Password != "smtp-password" {
		t.Fatalf("password was not preserved: %+v", settings.SMTP)
	}

	rotated := smtp
	rotated.Password = new("rotated-password")
	if err := repo.UpdateSMTP(ctx, rotated); err != nil {
		t.Fatalf("update smtp with rotated password: %v", err)
	}

	settings, err = repo.Get(ctx)
	if err != nil {
		t.Fatalf("get settings after rotated smtp password: %v", err)
	}

	if settings.SMTP == nil || settings.SMTP.Password == nil || *settings.SMTP.Password != "rotated-password" {
		t.Fatalf("rotated password = %+v", settings.SMTP)
	}

	if err := repo.DeleteSMTPPassword(ctx); err != nil {
		t.Fatalf("delete smtp password: %v", err)
	}

	settings, err = repo.Get(ctx)
	if err != nil {
		t.Fatalf("get settings after deleting smtp password: %v", err)
	}

	if settings.SMTP == nil || settings.SMTP.Password != nil {
		t.Fatalf("smtp password after delete = %+v", settings.SMTP)
	}

	kindle := domain.KindleSettings{
		Language:    domain.KindleLanguageChinese,
		KindleEmail: "reader@kindle.com",
		Schedule:    &domain.KindleSchedule{Hour: 8, Minute: 30, Timezone: "UTC"},
	}
	if err := repo.UpdateKindle(ctx, kindle, time.Date(2024, 6, 1, 8, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("update kindle before deleting smtp: %v", err)
	}

	if err := repo.DeleteSMTP(ctx); err != nil {
		t.Fatalf("delete smtp: %v", err)
	}

	settings, err = repo.Get(ctx)
	if err != nil {
		t.Fatalf("get settings after deleting smtp: %v", err)
	}

	if settings.SMTP != nil {
		t.Fatalf("smtp after delete = %+v, want nil", settings.SMTP)
	}

	if settings.Kindle == nil {
		t.Fatal("kindle settings were cleared by DeleteSMTP")
	}

	assertKindleSettings(t, *settings.Kindle, kindle)
}
