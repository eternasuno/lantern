package worker

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestRefreshClaimDatabaseErrorStopsWorker(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		dbErr := domain.NewError(domain.ErrFeedRepositoryError, errors.New("claim failed for https://alice:secret@example.com/db"))
		fx := newRefreshFixture(testRefreshFeed(t, "feed-1"))
		fx.concurrency = 1
		fx.cfg.OnFatal = fx.fatals.Record
		fx.feeds.claimErr = dbErr
		fx.feeds.claimFinished = make(chan struct{}, 2)

		queue, stop := fx.start(t)
		synctest.Wait()
		assertRefreshFatal(t, fx, dbErr)

		queue.Wake()
		synctest.Wait()
		stop()

		if got := len(fx.feeds.claimFinished); got != 1 {
			t.Fatalf("claim calls = %d, want 1", got)
		}

		assertRefreshFatal(t, fx, dbErr)
	})
}

func TestRefreshFinishDatabaseErrorStopsWorker(t *testing.T) {
	for _, outcome := range []string{"success", "unchanged", "failure"} {
		t.Run(outcome, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				logs, _ := captureLogs(t, "feed refresh failed")
				dbErr := domain.NewError(domain.ErrFeedRepositoryError, errors.New("finish failed for https://alice:secret@example.com/db"))
				fx := newRefreshFixture(testRefreshFeed(t, "feed-1"), testRefreshFeed(t, "feed-2"))
				fx.concurrency = 1
				fx.cfg.OnFatal = fx.fatals.Record
				if outcome != "failure" {
					fx.fetcher.fetched.NotModified = outcome == "unchanged"
					fx.feeds.succeedErr = dbErr
				} else {
					fx.fetcher.err = domain.NewError(domain.ErrFetchFeedError, errors.New("upstream 502"))
					fx.feeds.failErr = dbErr
				}

				queue, stop := fx.start(t)
				synctest.Wait()
				assertRefreshFatal(t, fx, dbErr)

				queue.Wake()
				synctest.Wait()
				stop()

				assertRefreshFatal(t, fx, dbErr)
				if claims := fx.feeds.claimList(); len(claims) != 1 {
					t.Fatalf("claims = %+v, want 1", claims)
				}

				if fx.recordedCount() != 0 {
					t.Fatal("database failures must never be recorded as feed outcomes")
				}

				assertRefreshDBLog(t, logs())
			})
		})
	}
}

func assertRefreshDBLog(t *testing.T, out string) {
	t.Helper()

	if !strings.Contains(out, `level=ERROR msg="feed refresh failed"`) {
		t.Fatalf("expected ERROR log for DB failure, got:\n%s", out)
	}

	if strings.Contains(out, "alice:secret") {
		t.Fatalf("log leaked credentials:\n%s", out)
	}
}

func assertRefreshFatal(t *testing.T, fx *refreshFixture, want error) {
	t.Helper()

	fatals := fx.fatals.Errors()
	if len(fatals) != 1 || !errors.Is(fatals[0], want) {
		t.Fatalf("fatals = %v, want exactly one wrapping %v", fatals, want)
	}

	if strings.Contains(fatals[0].Error(), "alice:secret") {
		t.Fatalf("fatal error leaks credentials: %q", fatals[0].Error())
	}
}

func TestRefreshShutdownDuringFetchWritesNothing(t *testing.T) {
	t.Parallel()

	fx := newRefreshFixture(testRefreshFeed(t, "feed-1"), testRefreshFeed(t, "feed-2"), testRefreshFeed(t, "feed-3"))
	fx.concurrency = 1
	fx.cfg.OnFatal = fx.fatals.Record

	entered := make(chan struct{}, 1)
	fx.fetcher.fetch = func(ctx context.Context, url domain.NormalizedURL, validators domain.FeedValidators) (domain.FetchedFeed, error) {
		entered <- struct{}{}

		<-ctx.Done()

		return domain.FetchedFeed{}, ctx.Err()
	}

	_, stop := fx.start(t)

	<-entered

	stop()

	if fx.recordedCount() != 0 {
		t.Fatalf("succeeded = %v, unchanged = %v, failed = %v, want no writes on shutdown",
			fx.feeds.succeededList(), fx.feeds.unchangedList(), fx.feeds.failedList())
	}

	if got := fx.fatals.Count(); got != 0 {
		t.Fatalf("OnFatal calls = %d, want 0", got)
	}

	if claims := fx.feeds.claimList(); len(claims) != 1 {
		t.Fatalf("claims = %+v, want 1 (pending feeds must not be claimed after shutdown)", claims)
	}

	if got := fx.fetcher.callCount(); got != 1 {
		t.Fatalf("fetch calls = %d, want 1", got)
	}
}

func TestRefreshLogsClaimFailureWithoutSecretsAndTruncated(t *testing.T) {
	logs, logged := captureLogs(t, "claim due feed refresh failed")
	dbErr := domain.NewError(domain.ErrFeedRepositoryError, errors.New("claim failed for https://alice:secret@example.com/db "+strings.Repeat("x", 600)))

	fx := newRefreshFixture()
	fx.concurrency = 1
	fx.cfg.OnFatal = fx.fatals.Record
	fx.feeds.claimErr = dbErr

	_, stop := fx.start(t)

	<-logged
	stop()

	out := logs()
	if strings.Contains(out, "alice:secret") {
		t.Fatalf("logs leaked credentials:\n%s", out)
	}

	if !strings.Contains(out, "...") {
		t.Fatalf("expected oversized log error to be truncated:\n%s", out)
	}
}
