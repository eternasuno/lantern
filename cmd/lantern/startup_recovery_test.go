package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/eternasuno/reader/internal/domain"
	"github.com/eternasuno/reader/internal/sqlite"
)

func TestRecoverStartupStateCleansSpoolAndRecoversRunningWork(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	dataDir := t.TempDir()
	store, err := sqlite.Open(ctx, filepath.Join(dataDir, databaseFileName))
	if err != nil {
		t.Fatalf("sqlite.Open() error = %v", err)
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

	spoolDir := filepath.Join(dataDir, epubSpoolDirName)
	if err := os.MkdirAll(spoolDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}

	if err := os.WriteFile(filepath.Join(spoolDir, "lantern-epub-crashed.spool"), []byte("leftover"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	recoveredAt := startedAt.Add(time.Minute)
	if err := recoverStartupState(ctx, store, spoolDir, func() time.Time { return recoveredAt }); err != nil {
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

	info, err := os.Stat(spoolDir)
	if err != nil {
		t.Fatalf("Stat(spoolDir) error = %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Fatalf("spoolDir mode = %o, want 0700", perm)
	}

	entries, err := os.ReadDir(spoolDir)
	if err != nil {
		t.Fatalf("ReadDir(spoolDir) error = %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("leftover spool files after startup recovery: %v", entries)
	}
}
