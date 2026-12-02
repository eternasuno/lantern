package sqlite

import (
	"context"
	"testing"
	"time"
)

// requireNextSendAt checks the stored next send time seen through Settings.Get
// and that a kindle_schedule row exists exactly while one is expected.
func requireNextSendAt(t *testing.T, store *Store, want *time.Time) {
	t.Helper()

	settings, err := store.Settings().Get(context.Background())
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}

	var got *time.Time
	if settings.Kindle != nil {
		got = settings.Kindle.NextSendAt
	}

	if (got == nil) != (want == nil) || (got != nil && !got.Equal(*want)) {
		t.Fatalf("next send at = %v, want %v", got, want)
	}

	wantRows := 0
	if want != nil {
		wantRows = 1
	}

	if rows := countRows(t, store, `SELECT COUNT(*) FROM kindle_schedule`); rows != wantRows {
		t.Fatalf("kindle_schedule rows = %d, want %d", rows, wantRows)
	}
}
