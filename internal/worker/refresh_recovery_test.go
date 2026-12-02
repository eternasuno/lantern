package worker

import (
	"context"
	"errors"
	"github.com/eternasuno/reader/internal/domain"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRefreshReleasesClaimOnDatabaseErrorAndRetriesWithoutRestart(t *testing.T) {
	cases := []struct {
		name       string
		inject     func(fx *refreshFixture, err error)
		wantFailed bool
	}{
		{
			name: "succeed write",
			inject: func(fx *refreshFixture, err error) {
				fx.feeds.succeedScript.steps = []error{err}
			},
		},
		{
			name: "fail write",
			inject: func(fx *refreshFixture, err error) {
				fx.fetcher.err = domain.NewError(domain.ErrFetchFeedError, errors.New("upstream 502"))
				fx.feeds.failScript.steps = []error{err}
			},
			wantFailed: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			logs := captureLogs(t)
			dbErr := domain.NewError(domain.ErrFeedRepositoryError, errors.New("db failed for https://alice:secret@example.com/db"))

			fx := newRefreshFixture(testRefreshFeed(t, "feed-1"))
			fx.cfg.PollInterval = 5 * time.Millisecond
			tc.inject(fx, dbErr)

			_, stop := fx.start(t)

			waitFor(t, func() bool { return fx.recordedCount() == 1 }, "refresh recorded after the release")
			stop()

			assertReleasedThenRecorded(t, fx, tc.wantFailed)

			out := logs()
			if !strings.Contains(out, "level=ERROR") || !strings.Contains(out, "feed refresh failed") {
				t.Fatalf("expected ERROR log for DB failure, got:\n%s", out)
			}

			if strings.Contains(out, "alice:secret") {
				t.Fatalf("log leaked credentials:\n%s", out)
			}
		})
	}
}

// assertReleasedThenRecorded checks that the first attempt was released
// without any write and that a second attempt of the same feed recorded the
// outcome.
func assertReleasedThenRecorded(t *testing.T, fx *refreshFixture, wantFailed bool) {
	t.Helper()

	claims := fx.feeds.claimList()
	if len(claims) != 2 || claims[0].attemptID == claims[1].attemptID || claims[0].feedID != claims[1].feedID {
		t.Fatalf("claims = %+v, want two attempts of the same feed", claims)
	}

	released := fx.feeds.releasedList()
	if want := (releasedRefresh{attemptID: claims[0].attemptID, feedID: "feed-1"}); len(released) != 1 || released[0] != want {
		t.Fatalf("released = %+v, want [%+v]", released, want)
	}

	var recorded []string
	for _, refresh := range fx.feeds.succeededList() {
		recorded = append(recorded, refresh.attemptID)
	}

	for _, refresh := range fx.feeds.failedList() {
		recorded = append(recorded, refresh.attemptID)
	}

	if !slices.Equal(recorded, []string{claims[1].attemptID}) {
		t.Fatalf("recorded attempts = %v, want only the second attempt %s", recorded, claims[1].attemptID)
	}

	if gotFailed := len(fx.feeds.failedList()) == 1; gotFailed != wantFailed {
		t.Fatalf("failure recorded = %t, want %t", gotFailed, wantFailed)
	}
}

func TestRefreshReleaseRetriesUntilItSucceeds(t *testing.T) {
	t.Parallel()

	releaseErr := domain.NewError(domain.ErrFeedRepositoryError, errors.New("release failed"))
	dbErr := domain.NewError(domain.ErrFeedRepositoryError, errors.New("succeed refresh failed"))

	fx := newRefreshFixture(testRefreshFeed(t, "feed-1"))
	fx.cfg.PollInterval = 5 * time.Millisecond
	fx.feeds.succeedScript.steps = []error{dbErr}
	fx.feeds.releaseScript.steps = []error{releaseErr, releaseErr}

	_, stop := fx.start(t)

	waitFor(t, func() bool { return fx.recordedCount() == 1 }, "refresh recorded after the release")
	stop()

	if got := fx.feeds.releaseScript.calls; got != releaseMaxAttempts {
		t.Fatalf("ReleaseRefresh calls = %d, want %d", got, releaseMaxAttempts)
	}

	if released := fx.feeds.releasedList(); len(released) != 1 {
		t.Fatalf("released = %+v, want exactly one successful release", released)
	}
}

func TestRefreshFatalWhenReleaseKeepsFailing(t *testing.T) {
	t.Parallel()

	dbErr := domain.NewError(domain.ErrFeedRepositoryError, errors.New("succeed refresh failed"))
	releaseErr := domain.NewError(domain.ErrFeedRepositoryError, errors.New("release failed for https://alice:secret@example.com/db"))

	fx := newRefreshFixture(testRefreshFeed(t, "feed-1"))
	fx.cfg.OnFatal = fx.fatals.Record
	fx.feeds.succeedScript.after = dbErr
	fx.feeds.releaseScript.after = releaseErr

	_, stop := fx.start(t)

	waitFor(t, func() bool { return fx.fatals.Count() >= 1 }, "OnFatal after the release budget is exhausted")
	stop()

	fatals := fx.fatals.Errors()
	if len(fatals) != 1 || !errors.Is(fatals[0], releaseErr) {
		t.Fatalf("fatals = %v, want one wrapping %v", fatals, releaseErr)
	}

	if strings.Contains(fatals[0].Error(), "alice:secret") {
		t.Fatalf("fatal error leaks credentials: %q", fatals[0].Error())
	}

	if got := fx.feeds.releaseScript.calls; got != releaseMaxAttempts {
		t.Fatalf("ReleaseRefresh calls = %d, want %d", got, releaseMaxAttempts)
	}

	if fx.recordedCount() != 0 || len(fx.feeds.releasedList()) != 0 {
		t.Fatal("nothing may be recorded or released when the release keeps failing")
	}
}

func TestRefreshShutdownDuringFetchWritesNothing(t *testing.T) {
	t.Parallel()

	fx := newRefreshFixture(testRefreshFeed(t, "feed-1"), testRefreshFeed(t, "feed-2"), testRefreshFeed(t, "feed-3"))
	fx.cfg.Concurrency = 1

	entered := make(chan struct{}, 1)
	fx.fetcher.fetch = func(ctx context.Context, url domain.NormalizedURL) ([]byte, string, error) {
		entered <- struct{}{}

		<-ctx.Done()

		return nil, "", ctx.Err()
	}

	_, stop := fx.start(t)

	select {
	case <-entered:
	case <-time.After(testWaitTimeout):
		t.Fatal("timed out waiting for the refresh to start")
	}

	stop()

	if fx.recordedCount() != 0 || len(fx.feeds.releasedList()) != 0 {
		t.Fatalf("succeeded = %v, failed = %v, released = %v, want no writes on shutdown",
			fx.feeds.succeededList(), fx.feeds.failedList(), fx.feeds.releasedList())
	}

	if claims := fx.feeds.claimList(); len(claims) != 1 {
		t.Fatalf("claims = %+v, want 1 (pending feeds must not be claimed after shutdown)", claims)
	}

	if got := fx.fetcher.callCount(); got != 1 {
		t.Fatalf("fetch calls = %d, want 1", got)
	}
}

func TestRefreshClaimFailuresAreFatalAfterThreeConsecutive(t *testing.T) {
	t.Parallel()

	dbErr := domain.NewError(domain.ErrFeedRepositoryError, errors.New("claim failed for https://alice:secret@example.com/db"))

	fx := newRefreshFixture()
	fx.cfg.Concurrency = 1
	fx.cfg.PollInterval = 2 * time.Millisecond
	fx.cfg.OnFatal = fx.fatals.Record
	fx.feeds.claimScript.after = dbErr

	_, stop := fx.start(t)

	waitFor(t, func() bool { return fx.fatals.Count() >= 1 }, "OnFatal after consecutive claim failures")
	stop()

	fatals := fx.fatals.Errors()
	if len(fatals) != 1 || !errors.Is(fatals[0], dbErr) {
		t.Fatalf("fatals = %v, want exactly one wrapping %v", fatals, dbErr)
	}

	if strings.Contains(fatals[0].Error(), "alice:secret") {
		t.Fatalf("fatal error leaks credentials: %q", fatals[0].Error())
	}
}

func TestRefreshEmptyClaimResetsFailureStreak(t *testing.T) {
	t.Parallel()

	dbErr := domain.NewError(domain.ErrFeedRepositoryError, errors.New("claim failed"))

	fx := newRefreshFixture()
	fx.cfg.Concurrency = 1
	fx.cfg.PollInterval = 2 * time.Millisecond
	fx.feeds.claimScript.steps = []error{dbErr, dbErr, nil, dbErr, dbErr}

	_, stop := fx.start(t)

	waitFor(t, func() bool { return fx.feeds.claimCallCount() >= 7 }, "claims past the scripted failures")
	stop()

	if got := fx.fatals.Count(); got != 0 {
		t.Fatalf("OnFatal calls = %d, want 0 (a successful claim resets the streak)", got)
	}
}

func TestRefreshDatabaseFailuresDuringRefreshAreFatalAfterThreeConsecutive(t *testing.T) {
	t.Parallel()

	dbErr := domain.NewError(domain.ErrFeedRepositoryError, errors.New("succeed refresh failed for https://alice:secret@example.com/db"))

	fx := newRefreshFixture(testRefreshFeed(t, "feed-1"))
	fx.cfg.PollInterval = 2 * time.Millisecond
	fx.cfg.OnFatal = fx.fatals.Record
	fx.feeds.succeedScript.after = dbErr

	_, stop := fx.start(t)

	waitFor(t, func() bool { return fx.fatals.Count() >= 1 }, "OnFatal after consecutive refresh database failures")
	stop()

	fatals := fx.fatals.Errors()
	if len(fatals) != 1 || !errors.Is(fatals[0], dbErr) {
		t.Fatalf("fatals = %v, want exactly one wrapping %v", fatals, dbErr)
	}

	if strings.Contains(fatals[0].Error(), "alice:secret") {
		t.Fatalf("fatal error leaks credentials: %q", fatals[0].Error())
	}

	if claims := fx.feeds.claimList(); len(claims) < fatalFailureStreak {
		t.Fatalf("claims = %d, want at least %d before going fatal", len(claims), fatalFailureStreak)
	}

	if fx.recordedCount() != 0 {
		t.Fatal("database failures must never be recorded as feed failures")
	}
}

func TestRefreshLogsClaimFailureWithoutSecretsAndTruncated(t *testing.T) {
	logs := captureLogs(t)
	dbErr := domain.NewError(domain.ErrFeedRepositoryError, errors.New("claim failed for https://alice:secret@example.com/db "+strings.Repeat("x", 600)))

	fx := newRefreshFixture()
	fx.cfg.Concurrency = 1
	fx.cfg.PollInterval = 2 * time.Millisecond
	fx.cfg.OnFatal = fx.fatals.Record
	fx.feeds.claimScript.after = dbErr

	_, stop := fx.start(t)

	waitFor(t, func() bool { return strings.Contains(logs(), "claim due feed refresh failed") }, "claim failure logged")
	stop()

	out := logs()
	if strings.Contains(out, "alice:secret") {
		t.Fatalf("logs leaked credentials:\n%s", out)
	}

	if !strings.Contains(out, "...") {
		t.Fatalf("expected oversized log error to be truncated:\n%s", out)
	}
}
