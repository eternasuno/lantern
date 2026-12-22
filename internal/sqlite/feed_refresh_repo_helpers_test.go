package sqlite

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

var refreshBase = time.Date(2024, 5, 1, 8, 0, 0, 0, time.UTC)

func refreshAt(minutes int) time.Time {
	return refreshBase.Add(time.Duration(minutes) * time.Minute)
}

func recordFailure(t *testing.T, store *Store, feed domain.Feed, summary string, finishedAt time.Time) {
	t.Helper()

	attemptID := startRefresh(t, store, feed, finishedAt.Add(-time.Second))
	err := store.Feeds().FailRefresh(context.Background(), attemptID, feed.ID, summary, finishedAt, finishedAt.Add(testRefreshInterval))
	if err != nil {
		t.Fatalf("record refresh failure: %v", err)
	}
}

func recordSuccess(t *testing.T, store *Store, feed domain.Feed, finishedAt time.Time) {
	t.Helper()

	succeedRefresh(t, store, feed, domain.FeedSyncMeta{Title: feed.Title}, nil, finishedAt)
}

func claimDue(t *testing.T, store *Store, now time.Time) (*domain.Feed, string) {
	t.Helper()

	attemptID := domain.NewID()
	claimed, err := store.Feeds().ClaimDueRefresh(context.Background(), attemptID, now)
	if err != nil {
		t.Fatalf("claim due refresh: %v", err)
	}

	if claimed == nil {
		return nil, attemptID
	}

	return &claimed.Feed, attemptID
}

func claimWithValidators(t *testing.T, store *Store, now time.Time, feed domain.Feed, want domain.FeedValidators) (domain.Feed, string) {
	t.Helper()

	attemptID := domain.NewID()
	claimed, err := store.Feeds().ClaimDueRefresh(context.Background(), attemptID, now)
	if err != nil || claimed == nil {
		t.Fatalf("claim feed %q: (%v, %v)", feed.Title, claimed, err)
	}

	requireClaimed(t, &claimed.Feed, feed)
	if !reflect.DeepEqual(claimed.Validators, want) {
		t.Fatalf("validators for %q = %+v, want %+v", feed.Title, claimed.Validators, want)
	}

	return claimed.Feed, attemptID
}

func requireClaimed(t *testing.T, claimed *domain.Feed, want domain.Feed) {
	t.Helper()

	if claimed == nil || claimed.ID != want.ID {
		t.Fatalf("claimed feed = %+v, want feed %q", claimed, want.Title)
	}
}

func requireNothingDue(t *testing.T, store *Store, now time.Time) {
	t.Helper()

	if claimed, _ := claimDue(t, store, now); claimed != nil {
		t.Fatalf("claimed feed %q at %v, want nothing due", claimed.Title, now)
	}
}

func nextRefreshAt(t *testing.T, store *Store, feed domain.Feed) time.Time {
	t.Helper()

	var millis int64
	err := store.ReadDB().QueryRowContext(context.Background(), `SELECT next_refresh_at FROM feed_schedule WHERE feed_id = ?`, feed.ID).Scan(&millis)
	if err != nil {
		t.Fatalf("read next refresh of feed %q: %v", feed.Title, err)
	}

	return millisToTime(millis)
}

func requireNextRefreshAt(t *testing.T, store *Store, feed domain.Feed, want time.Time) {
	t.Helper()

	if got := nextRefreshAt(t, store, feed); !got.Equal(want) {
		t.Fatalf("next refresh of feed %q = %v, want %v", feed.Title, got, want)
	}
}

func countRefreshRows(t *testing.T, store *Store, feed domain.Feed, status string) int {
	t.Helper()

	return countRows(t, store, `SELECT COUNT(*) FROM feed_refresh WHERE feed_id = ? AND status = ?`, feed.ID, status)
}

func requireFeedState(t *testing.T, store *Store, feed domain.Feed, updatedAt *time.Time, failureCount int, lastError *string) {
	t.Helper()

	got, err := store.Feeds().GetByID(context.Background(), feed.ID)
	if err != nil || got == nil {
		t.Fatalf("get feed %q: (%v, %v)", feed.Title, got, err)
	}

	requireRefreshState(t, *got, updatedAt, failureCount, lastError)
}

func requireRefreshState(t *testing.T, got domain.Feed, updatedAt *time.Time, failureCount int, lastError *string) {
	t.Helper()

	if (got.UpdatedAt == nil) != (updatedAt == nil) || (got.UpdatedAt != nil && !got.UpdatedAt.Equal(*updatedAt)) {
		t.Fatalf("updated at = %v, want %v", got.UpdatedAt, updatedAt)
	}

	if got.FailureCount != failureCount {
		t.Fatalf("failure count = %d, want %d", got.FailureCount, failureCount)
	}

	if (got.LastError == nil) != (lastError == nil) || (got.LastError != nil && *got.LastError != *lastError) {
		t.Fatalf("last error = %v, want %v", got.LastError, lastError)
	}
}
