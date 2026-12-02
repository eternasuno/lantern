package sqlite

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestKindleSendRepoPrunesHistory(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	repo := store.KindleSends()
	configureManualKindleForTest(t, store)

	base := time.Date(2024, 5, 1, 8, 0, 0, 0, time.UTC)
	ids := make([]string, 21)
	for i := range ids {
		startedAt := base.Add(time.Duration(i) * time.Minute)
		claimed, err := repo.ClaimManualSend(ctx, domain.NewID(), startedAt)
		if err != nil {
			t.Fatalf("claim manual send %d: %v", i, err)
		}

		record := claimed.Record
		ids[i] = record.ID

		if err := repo.CompleteSend(ctx, record.ID, domain.KindleStatusSucceeded, nil, startedAt.Add(30*time.Second)); err != nil {
			t.Fatalf("complete send %d: %v", i, err)
		}
	}

	recent, err := repo.ListRecent(ctx)
	if err != nil {
		t.Fatalf("list recent sends: %v", err)
	}

	if len(recent) != 20 {
		t.Fatalf("recent sends = %d, want %d", len(recent), 20)
	}

	if recent[0].ID != ids[20] || recent[len(recent)-1].ID != ids[1] {
		t.Fatalf("recent sends range = %s..%s", recent[len(recent)-1].ID, recent[0].ID)
	}

	var stored int
	if err := store.ReadDB().QueryRowContext(ctx, `SELECT COUNT(*) FROM kindle_send`).Scan(&stored); err != nil {
		t.Fatalf("count kindle sends: %v", err)
	}

	if stored != 20 {
		t.Fatalf("stored kindle sends = %d, want %d", stored, 20)
	}
}

func TestKindleSendRepoPruneKeepsOnlyNewestTwentyCompleted(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	repo := store.KindleSends()

	day := func(day int) time.Time { return time.Date(2024, 5, day, 9, 0, 0, 0, time.UTC) }
	configureDailyScheduleForTest(t, store, domain.KindleSchedule{Hour: 9, Minute: 0, Timezone: "UTC"}, day(1).Add(-2*time.Hour))

	for _, scheduledAt := range []time.Time{day(1), day(2)} {
		claimed, err := repo.ClaimDueSend(ctx, domain.NewID(), scheduledAt, false)
		if err != nil || !claimed.Claimed {
			t.Fatalf("ClaimDueSend(%v) = (%+v, %v), want a claim", scheduledAt, claimed, err)
		}

		if err := repo.CompleteSend(ctx, claimed.Record.ID, domain.KindleStatusSucceeded, nil, scheduledAt.Add(time.Minute)); err != nil {
			t.Fatalf("complete scheduled send: %v", err)
		}
	}

	// Enough newer manual history to push every scheduled row out of the newest twenty.
	for i := 1; i <= 25; i++ {
		startedAt := day(2).Add(time.Duration(i) * time.Minute)
		claimed, err := repo.ClaimManualSend(ctx, domain.NewID(), startedAt)
		if err != nil {
			t.Fatalf("claim manual send %d: %v", i, err)
		}

		if err := repo.CompleteSend(ctx, claimed.Record.ID, domain.KindleStatusSucceeded, nil, startedAt.Add(time.Second)); err != nil {
			t.Fatalf("complete manual send %d: %v", i, err)
		}
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM kindle_send WHERE trigger = 'manual'`); got != 20 {
		t.Fatalf("manual sends kept = %d, want the newest 20", got)
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM kindle_send WHERE trigger = 'scheduled'`); got != 0 {
		t.Fatalf("scheduled sends kept = %d, want none: no scheduled row is exempt from pruning", got)
	}

	// The next send time lives in kindle_schedule, so pruned history cannot make a fired occurrence due again.
	requireNextSendAt(t, store, ptrTime(day(3)))

	again, err := repo.ClaimDueSend(ctx, domain.NewID(), day(2).Add(time.Hour), false)
	if err != nil || again.Claimed {
		t.Fatalf("ClaimDueSend() after pruning = (%+v, %v), want no claim", again, err)
	}
}

func TestKindleSendRepoRecoverRunningOnStartupPrunesAndIsIdempotent(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	repo := store.KindleSends()
	configureManualKindleForTest(t, store)

	base := time.Date(2024, 5, 1, 8, 0, 0, 0, time.UTC)
	completed := make([]string, kindleSendLimit)
	for i := range completed {
		startedAt := base.Add(time.Duration(i) * time.Minute)
		claimed, err := repo.ClaimManualSend(ctx, domain.NewID(), startedAt)
		if err != nil {
			t.Fatalf("claim manual send %d: %v", i, err)
		}

		completed[i] = claimed.Record.ID

		if err := repo.CompleteSend(ctx, claimed.Record.ID, domain.KindleStatusSucceeded, nil, startedAt.Add(30*time.Second)); err != nil {
			t.Fatalf("complete send %d: %v", i, err)
		}
	}

	// Twenty completed rows plus one running row: recovery turns the running row
	// into a twenty-first completed one.
	crashed, err := repo.ClaimManualSend(ctx, domain.NewID(), base.Add(time.Hour))
	if err != nil {
		t.Fatalf("claim crashed send: %v", err)
	}

	recoveredAt := base.Add(2 * time.Hour)
	if err := repo.RecoverRunningOnStartup(ctx, recoveredAt); err != nil {
		t.Fatalf("recover running sends: %v", err)
	}

	recent, err := repo.ListRecent(ctx)
	if err != nil {
		t.Fatalf("list recent sends after recovery: %v", err)
	}

	if len(recent) != kindleSendLimit || recent[0].ID != crashed.Record.ID || recent[0].Status != domain.KindleStatusFailed {
		t.Fatalf("recent sends after recovery = %+v, want the recovered send first among %d rows", recent, kindleSendLimit)
	}

	// ListRecent is capped at the same limit, so check the stored rows.
	if got := countRows(t, store, `SELECT COUNT(*) FROM kindle_send`); got != kindleSendLimit {
		t.Fatalf("stored sends after recovery = %d, want %d: recovery should prune in the same transaction", got, kindleSendLimit)
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM kindle_send WHERE id = ?`, completed[0]); got != 0 {
		t.Fatalf("oldest completed send still stored after recovery")
	}

	if err := repo.RecoverRunningOnStartup(ctx, recoveredAt.Add(time.Hour)); err != nil {
		t.Fatalf("recover running sends again: %v", err)
	}

	again, err := repo.ListRecent(ctx)
	if err != nil {
		t.Fatalf("list recent sends after second recovery: %v", err)
	}

	if !reflect.DeepEqual(again, recent) {
		t.Fatalf("recent sends after second recovery = %+v, want unchanged %+v", again, recent)
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM kindle_send`); got != kindleSendLimit {
		t.Fatalf("stored sends after second recovery = %d, want %d", got, kindleSendLimit)
	}
}

func TestKindleSendRepoPruneKeepsRunningSendWithNewerHistory(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	repo := store.KindleSends()
	configureManualKindleForTest(t, store)

	page, err := store.SavedPages().Create(ctx, domain.SavedPage{
		ID:      domain.NewID(),
		URL:     mustURL(t, "https://example.com/saved/"+domain.NewID()),
		Title:   "Saved",
		Content: "<p>body</p>",
	})
	if err != nil {
		t.Fatalf("create saved page: %v", err)
	}

	now := time.Date(2024, 5, 1, 8, 0, 0, 0, time.UTC)
	for i := range kindleSendLimit {
		future := now.Add(time.Duration(i+1) * time.Minute)
		claimed, err := repo.ClaimManualSend(ctx, domain.NewID(), future)
		if err != nil {
			t.Fatalf("claim seeded send %d: %v", i, err)
		}

		if err := repo.CompleteSend(ctx, claimed.Record.ID, domain.KindleStatusSucceeded, nil, future.Add(30*time.Second)); err != nil {
			t.Fatalf("complete seeded send %d: %v", i, err)
		}
	}

	claimed, err := repo.ClaimManualSend(ctx, domain.NewID(), now)
	if err != nil {
		t.Fatalf("claim new send: %v", err)
	}

	var status string
	if err := store.ReadDB().QueryRowContext(ctx, `SELECT status FROM kindle_send WHERE id = ?`, claimed.Record.ID).Scan(&status); err != nil {
		t.Fatalf("running send missing after claim: %v", err)
	}

	if status != string(domain.KindleStatusRunning) {
		t.Fatalf("running send status = %q, want running", status)
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM kindle_send WHERE status != 'running'`); got != kindleSendLimit {
		t.Fatalf("completed sends beside the running one = %d, want %d", got, kindleSendLimit)
	}

	if err := repo.RecordBookAccepted(ctx, claimed.Record.ID, 0, []string{page.ID}, nil, 1); err != nil {
		t.Fatalf("record accepted book on running send: %v", err)
	}

	if err := repo.CompleteSend(ctx, claimed.Record.ID, domain.KindleStatusSucceeded, nil, now.Add(30*time.Second)); err != nil {
		t.Fatalf("complete running send: %v", err)
	}

	gotPage, err := store.SavedPages().GetByID(ctx, page.ID)
	if err != nil || gotPage == nil || !gotPage.Read {
		t.Fatalf("saved page after accepted send = (%+v, %v), want read", gotPage, err)
	}

	if err := repo.CompleteSend(ctx, domain.NewID(), domain.KindleStatusSucceeded, nil, now); !errors.Is(err, domain.ErrKindleSendNotFound) {
		t.Fatalf("completing nonexistent send: got %v, want ErrKindleSendNotFound", err)
	}

	if err := repo.RecordBookAccepted(ctx, domain.NewID(), 0, nil, nil, 1); !errors.Is(err, domain.ErrKindleSendNotFound) {
		t.Fatalf("recording book on nonexistent send: got %v, want ErrKindleSendNotFound", err)
	}

	if err := repo.RecordBookAccepted(ctx, claimed.Record.ID, 1, nil, nil, 1); !errors.Is(err, domain.ErrKindleSendNotFound) {
		t.Fatalf("recording book on completed send: got %v, want ErrKindleSendNotFound", err)
	}
}
