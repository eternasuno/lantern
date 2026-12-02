package main

import (
	"context"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
	"github.com/eternasuno/lantern/internal/sqlite"
)

func TestRecoverStartupStateRecoversRunningWork(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store, err := sqlite.OpenMemory(ctx, t.Name())
	if err != nil {
		t.Fatalf("sqlite.OpenMemory() error = %v", err)
	}
	defer func() { _ = store.Close() }()

	if err := store.Settings().UpdateSMTP(ctx, domain.SMTPSettings{
		SenderEmail: "sender@example.com",
		Host:        "smtp.example.com",
		Port:        587,
		Security:    domain.SMTPSecuritySTARTTLS,
	}); err != nil {
		t.Fatalf("UpdateSMTP() error = %v", err)
	}

	startedAt := time.Date(2026, 3, 15, 8, 0, 0, 0, time.UTC)
	if err := store.Settings().UpdateKindle(ctx, domain.KindleSettings{Language: domain.KindleLanguageChinese, KindleEmail: "reader@kindle.com"}, startedAt); err != nil {
		t.Fatalf("UpdateKindle() error = %v", err)
	}
	if _, err := store.KindleSends().ClaimManualSend(ctx, domain.NewID(), startedAt); err != nil {
		t.Fatalf("ClaimManualSend() error = %v", err)
	}

	feedURL, err := domain.ParseNormalizedURL("https://feeds.example.com/rss", domain.ErrFeedUrlInvalid)
	if err != nil {
		t.Fatalf("ParseNormalizedURL() error = %v", err)
	}

	feed, err := store.Feeds().Create(ctx, domain.Feed{
		ID:         domain.NewID(),
		URL:        feedURL,
		Title:      "Example",
		ReaderMode: domain.ReaderModeDefault,
		Order:      domain.SortOrderNewest,
	}, startedAt)
	if err != nil {
		t.Fatalf("Feeds().Create() error = %v", err)
	}

	if claimed, err := store.Feeds().ClaimDueRefresh(ctx, domain.NewID(), startedAt); err != nil || claimed == nil || claimed.ID != feed.ID {
		t.Fatalf("ClaimDueRefresh() = %+v, %v; want the new feed claimed as running", claimed, err)
	}

	recoveredAt := startedAt.Add(time.Minute)
	if err := recoverStartupState(ctx, store, func() time.Time { return recoveredAt }); err != nil {
		t.Fatalf("recoverStartupState() error = %v", err)
	}

	recent, err := store.KindleSends().ListRecent(ctx)
	if err != nil {
		t.Fatalf("ListRecent() error = %v", err)
	}
	if len(recent) != 1 || recent[0].Status != domain.KindleStatusFailed {
		t.Fatalf("recent sends after recovery = %+v, want 1 failed row", recent)
	}

	if recent[0].FinishedAt == nil || !recent[0].FinishedAt.Equal(recoveredAt) {
		t.Fatalf("recovered send finishedAt = %v, want %v", recent[0].FinishedAt, recoveredAt)
	}

	// The interrupted attempt no longer blocks the feed, which is still due.
	if claimed, err := store.Feeds().ClaimDueRefresh(ctx, domain.NewID(), recoveredAt); err != nil || claimed == nil || claimed.ID != feed.ID {
		t.Fatalf("ClaimDueRefresh() after recovery = %+v, %v; want the interrupted feed claimable again", claimed, err)
	}
}
