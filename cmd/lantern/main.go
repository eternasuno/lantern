// Command reader starts the single-user reader: it opens SQLite, recovers
// interrupted Kindle sends, starts the background workers, and serves the API
// and embedded SPA until SIGINT/SIGTERM.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/eternasuno/reader/internal/app"
	"github.com/eternasuno/reader/internal/content"
	"github.com/eternasuno/reader/internal/domain"
	"github.com/eternasuno/reader/internal/epub"
	"github.com/eternasuno/reader/internal/fetcher"
	httpserver "github.com/eternasuno/reader/internal/http"
	"github.com/eternasuno/reader/internal/mail"
	"github.com/eternasuno/reader/internal/sqlite"
	"github.com/eternasuno/reader/internal/worker"
	"github.com/eternasuno/reader/web"
)

const (
	defaultAppURL         = "http://localhost:8080"
	defaultPort           = "8080"
	defaultDataDir        = ".data"
	sessionSecretBytes    = 32
	shutdownTimeout       = 3 * time.Second
	databaseFileName      = "reader.db"
	epubSpoolDirName      = "spool"
	staticAssetsDirectory = "dist"
)

// envConfig is the bootstrap configuration read from environment variables.
// External service settings (Browserless URL/token, Kindle/SMTP credentials)
// live in SQLite and are read dynamically instead.
type envConfig struct {
	AppPassword         string
	AppURL              string
	Port                string
	DataDir             string
	SessionSecret       []byte
	AllowPrivateNetwork bool
}

type appDependencies struct {
	fetchClient      *fetcher.Client
	feedParser       *content.Parser
	webpageExtractor *content.WebpageExtractor
	refreshQueue     *worker.RefreshQueue
	kindleSender     *worker.KindleSender
}

func main() {
	if err := run(); err != nil {
		slog.Error("lantern exited", "error", err)

		os.Exit(1)
	}
}

func run() (err error) {
	cfg, err := loadConfig(os.Getenv)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	lockFile, err := acquireDataDirLock(cfg.DataDir)
	if err != nil {
		return err
	}

	defer func() {
		if closeErr := lockFile.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close data directory lock: %w", closeErr)
		}
	}()

	store, err := sqlite.Open(ctx, filepath.Join(cfg.DataDir, databaseFileName))
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}

	defer func() {
		if closeErr := store.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close database: %w", closeErr)
		}
	}()

	clock := domain.Clock(time.Now)
	spoolDir := filepath.Join(cfg.DataDir, epubSpoolDirName)
	if err := recoverStartupState(ctx, store, spoolDir, clock); err != nil {
		return err
	}

	return serveApp(ctx, cfg, store, clock)
}

func serveApp(ctx context.Context, cfg envConfig, store *sqlite.Store, clock domain.Clock) error {
	runCtx, cancelRun := context.WithCancelCause(ctx)
	defer cancelRun(nil)

	// Workers use an application-owned context so a canceled HTTP request can
	// never abort a background job.
	appCtx, cancelApp := context.WithCancel(context.Background())
	defer cancelApp()

	deps := buildAppDependencies(appCtx, cfg, store, clock, func(err error) {
		slog.Error("fatal error; shutting down", "error", err)
		cancelRun(err)
	})
	handler, err := buildAppHandler(cfg, store, deps, clock)
	if err != nil {
		return err
	}

	listener, err := (&net.ListenConfig{}).Listen(runCtx, "tcp", ":"+cfg.Port)
	if err != nil {
		return fmt.Errorf("listen %s: %w", ":"+cfg.Port, err)
	}

	stopWorkers := startWorkers(appCtx, cancelApp, deps)
	shutdownErr := app.Serve(runCtx, listener, handler, stopWorkers, shutdownTimeout)

	return fatalExitError(runCtx, shutdownErr)
}

func fatalExitError(runCtx context.Context, shutdownErr error) error {
	if cause := context.Cause(runCtx); cause != nil && !errors.Is(cause, context.Canceled) {
		return errors.Join(cause, shutdownErr)
	}

	return shutdownErr
}

func recoverStartupState(ctx context.Context, store *sqlite.Store, spoolDir string, clock domain.Clock) error {
	now := clock().UTC()

	// Mark leftover "running" Kindle sends as failed before workers start so a
	// crash cannot leave an in-progress job blocking future deliveries.
	if err := store.KindleSends().RecoverRunningOnStartup(ctx, now); err != nil {
		return fmt.Errorf("recover kindle sends: %w", err)
	}

	// Likewise for feed refreshes: a leftover running attempt would keep its
	// feed from ever being claimed again.
	if err := store.Feeds().RecoverRunningRefreshes(ctx, now); err != nil {
		return fmt.Errorf("recover feed refreshes: %w", err)
	}

	if err := epub.PrepareSpoolDir(spoolDir); err != nil {
		return fmt.Errorf("prepare epub spool: %w", err)
	}

	return nil
}

func startWorkers(appCtx context.Context, cancelApp context.CancelFunc, deps appDependencies) func() {
	var schedulerWG sync.WaitGroup
	deps.refreshQueue.Start(appCtx)
	schedulerWG.Add(1)
	go func() {
		defer schedulerWG.Done()
		deps.kindleSender.StartScheduler(appCtx)
	}()

	return func() {
		cancelApp()
		deps.refreshQueue.Wait()
		schedulerWG.Wait()
		deps.kindleSender.Wait()
	}
}

func buildAppDependencies(appCtx context.Context, cfg envConfig, store *sqlite.Store, clock domain.Clock, onFatal func(error)) appDependencies {
	sanitizer := content.NewSanitizer()
	feedParser := content.NewFeedParser(sanitizer)
	settings := store.Settings()
	fetchClient := fetcher.New(fetcher.Config{AllowPrivateNetwork: cfg.AllowPrivateNetwork})
	webpageExtractor := content.NewWebpageExtractor(fetchClient, content.NewArticleExtractor(sanitizer), settings)

	return appDependencies{
		fetchClient:      fetchClient,
		feedParser:       feedParser,
		webpageExtractor: webpageExtractor,
		refreshQueue: worker.NewRefreshQueue(worker.RefreshConfig{
			Feeds:   store.Feeds(),
			Fetcher: fetchClient,
			Parser:  feedParser,
			Now:     clock,
			OnFatal: onFatal,
		}),
		kindleSender: worker.NewKindleSender(worker.KindleConfig{
			BaseCtx:          appCtx,
			KindleSends:      store.KindleSends(),
			FeedItems:        store.FeedItems(),
			WebpageExtractor: webpageExtractor,
			EPUBBuilder: epub.NewBuilder(epub.Config{
				ImageFetcher: fetchClient,
				Now:          clock,
				SpoolDir:     filepath.Join(cfg.DataDir, epubSpoolDirName),
			}),
			MailSender: mail.NewSender(mail.Config{}),
			Now:        clock,
			OnFatal:    onFatal,
		}),
	}
}

func buildAppHandler(cfg envConfig, store *sqlite.Store, deps appDependencies, clock domain.Clock) (*httpserver.Server, error) {
	staticFS, err := fs.Sub(web.DistFS, staticAssetsDirectory)
	if err != nil {
		return nil, fmt.Errorf("prepare static assets: %w", err)
	}

	handler, err := httpserver.NewServer(httpserver.Config{
		AppPassword:      cfg.AppPassword,
		AppURL:           cfg.AppURL,
		SessionSecret:    cfg.SessionSecret,
		Now:              clock,
		HealthCheck:      func(ctx context.Context) error { return store.ReadDB().PingContext(ctx) },
		StaticFS:         staticFS,
		Folders:          store.Folders(),
		Feeds:            store.Feeds(),
		FeedItems:        store.FeedItems(),
		SavedPages:       store.SavedPages(),
		Settings:         store.Settings(),
		KindleSends:      store.KindleSends(),
		FeedFetcher:      deps.fetchClient,
		FeedParser:       deps.feedParser,
		WebpageExtractor: deps.webpageExtractor,
		Refresher:        deps.refreshQueue,
		Kindle:           deps.kindleSender,
	})
	if err != nil {
		return nil, fmt.Errorf("build http server: %w", err)
	}

	return handler, nil
}

func loadConfig(getenv func(string) string) (envConfig, error) {
	appPassword := getenv("APP_PASSWORD")
	if err := httpserver.ValidateAppPassword(appPassword); err != nil {
		return envConfig{}, err
	}

	appURL := envOrDefault(getenv, "APP_URL", defaultAppURL)
	if err := httpserver.ValidateAppURL(appURL); err != nil {
		return envConfig{}, err
	}

	sessionSecret, err := loadSessionSecret(getenv)
	if err != nil {
		return envConfig{}, err
	}

	return envConfig{
		AppPassword:         appPassword,
		AppURL:              appURL,
		Port:                envOrDefault(getenv, "PORT", defaultPort),
		DataDir:             envOrDefault(getenv, "DATA_DIR", defaultDataDir),
		SessionSecret:       sessionSecret,
		AllowPrivateNetwork: isTruthy(getenv("ALLOW_PRIVATE_NETWORK")),
	}, nil
}

func loadSessionSecret(getenv func(string) string) ([]byte, error) {
	sessionSecret := []byte(getenv("SESSION_SECRET"))
	switch {
	case len(sessionSecret) == 0:
		sessionSecret = make([]byte, sessionSecretBytes)
		if _, err := rand.Read(sessionSecret); err != nil {
			return nil, fmt.Errorf("generate session secret: %w", err)
		}
	case len(sessionSecret) < sessionSecretBytes:
		return nil, fmt.Errorf("SESSION_SECRET must be at least %d bytes", sessionSecretBytes)
	}

	return sessionSecret, nil
}

func envOrDefault(getenv func(string) string, key string, fallback string) string {
	if value := getenv(key); value != "" {
		return value
	}

	return fallback
}

func isTruthy(value string) bool {
	return strings.EqualFold(value, "true") || value == "1"
}
