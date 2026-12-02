// Package httpserver serves the reader JSON API, authentication, and the
// embedded single-page app.
package httpserver

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

const (
	maxRequestBodyBytes            = 10 << 20
	maxLoginBodyBytes              = 4 << 10
	maxConcurrentForegroundFetches = 4
	defaultForegroundFetchTimeout  = 55 * time.Second

	apiCacheControl       = "no-store"
	immutableCacheControl = "public, max-age=31536000, immutable"
	indexCacheControl     = "no-cache"
	indexReferrerPolicy   = "same-origin"
	indexCSP              = "default-src 'self'; " +
		"script-src 'self'; " +
		"style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' https: http: data:; " +
		"media-src https: http:; " +
		"frame-src https: http:; " +
		"connect-src 'self'; " +
		"object-src 'none'; " +
		"base-uri 'none'; " +
		"form-action 'self'; " +
		"frame-ancestors 'none'"
)

// FeedRefresher wakes the background refresh workers after the HTTP layer has
// made feeds due, without exposing the worker implementation.
type FeedRefresher interface {
	Wake()
}

// KindleDispatcher starts manual Send-to-Kindle jobs and reports whether a job
// is already running.
type KindleDispatcher interface {
	IsRunning() bool
	EnqueueManual(ctx context.Context) (domain.KindleSendRecord, error)
}

// Config carries the settings, repositories, adapters, and workers the HTTP
// layer needs.
type Config struct {
	AppPassword            string
	AppURL                 string
	SessionSecret          []byte
	Now                    domain.Clock
	ForegroundFetchTimeout time.Duration
	HealthCheck            func(ctx context.Context) error
	StaticFS               fs.FS

	Folders     domain.FolderRepository
	Feeds       domain.FeedRepository
	FeedItems   domain.FeedItemRepository
	SavedPages  domain.SavedPageRepository
	Settings    domain.SettingRepository
	KindleSends domain.KindleSendRepository

	FeedFetcher      domain.FeedFetcher
	FeedParser       domain.FeedParser
	WebpageExtractor domain.WebpageExtractor

	Refresher FeedRefresher
	Kindle    KindleDispatcher
}

type Server struct {
	cfg       Config
	appOrigin domain.Origin
	secure    bool
	limiter   *loginLimiter
	fetchSem  slotSemaphore
	extracts  *extractGroup
	mux       *http.ServeMux
}

type server = Server

// NewServer validates the static configuration and wires the route table.
func NewServer(cfg Config) (*Server, error) {
	if cfg.ForegroundFetchTimeout <= 0 {
		cfg.ForegroundFetchTimeout = defaultForegroundFetchTimeout
	}

	appOrigin, err := parseAppOrigin(cfg.AppURL)
	if err != nil {
		return nil, err
	}

	fetchSem := newSlotSemaphore(maxConcurrentForegroundFetches)
	s := &server{
		cfg:       cfg,
		appOrigin: appOrigin,
		secure:    appOrigin.Scheme == "https",
		limiter:   newLoginLimiter(cfg.Now),
		fetchSem:  fetchSem,
		extracts:  newExtractGroup(fetchSem, cfg.ForegroundFetchTimeout),
	}

	s.mux = s.routes()

	return s, nil
}

// ValidateAppURL checks that APP_URL is an http or https origin without credentials.
func ValidateAppURL(rawAppURL string) error {
	_, err := parseAppOrigin(rawAppURL)

	return err
}

func parseAppOrigin(rawAppURL string) (domain.Origin, error) {
	appURL, err := url.Parse(strings.TrimSpace(rawAppURL))
	if err != nil {
		// The raw URL may embed credentials, so never echo it or the parse error.
		return domain.Origin{}, errors.New("http: invalid APP_URL")
	}

	if appURL.User != nil || appURL.Host == "" || appURL.Opaque != "" || strings.HasSuffix(appURL.Host, ":") {
		return domain.Origin{}, errors.New("http: invalid APP_URL")
	}

	appOrigin, ok := domain.OriginFromURL(appURL)
	if !ok || (appOrigin.Scheme != "http" && appOrigin.Scheme != "https") {
		return domain.Origin{}, errors.New("http: invalid APP_URL")
	}

	return appOrigin, nil
}

func (s *server) routes() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.handleHealthz)

	mux.HandleFunc("GET /api/auth/session", s.handleSession)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)

	s.registerSavedPageRoutes(mux)
	s.registerFeedRoutes(mux)
	s.registerFolderAndSettingRoutes(mux)

	mux.HandleFunc("/api", s.handleAPINotFound)
	mux.HandleFunc("/api/", s.handleAPINotFound)
	mux.HandleFunc("/", s.handleStatic)

	return mux
}

func (s *server) registerSavedPageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/saved-pages", s.handleSavedPageBatch)
	mux.HandleFunc("GET /api/saved-pages/order", s.handleSavedPageSnapshot)
	mux.HandleFunc("POST /api/saved-pages", s.handleSavedPageCreate)
	mux.HandleFunc("GET /api/saved-pages/unread-count", s.handleSavedPageUnreadCount)
	mux.HandleFunc("POST /api/saved-pages/read", handleMarkIDsRead(s.cfg.SavedPages))
	mux.HandleFunc("POST /api/saved-pages/read-all", handleMarkAllRead(s.cfg.SavedPages))
	mux.HandleFunc("GET /api/saved-pages/{id}", s.handleSavedPageGet)
	mux.HandleFunc("PATCH /api/saved-pages/{id}", handleSetRead(s.cfg.SavedPages))
	mux.HandleFunc("DELETE /api/saved-pages/{id}", s.handleSavedPageDelete)
}

func (s *server) registerFeedRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/feeds", s.handleFeedList)
	mux.HandleFunc("POST /api/feeds", s.handleFeedSubscribe)
	mux.HandleFunc("POST /api/feeds/preview", s.handleFeedPreview)
	mux.HandleFunc("GET /api/feeds/unread-counts", s.handleFeedUnreadCounts)
	mux.HandleFunc("GET /api/feeds/{id}/items/order", s.handleFeedItemSnapshot)
	mux.HandleFunc("POST /api/feeds/{id}/refresh", s.handleFeedRefresh)
	mux.HandleFunc("PUT /api/feeds/{id}/reader-mode", s.handleFeedReaderMode)
	mux.HandleFunc("PUT /api/feeds/{id}/order", s.handleFeedOrder)
	mux.HandleFunc("PATCH /api/feeds/{id}", s.handleFeedMove)
	mux.HandleFunc("DELETE /api/feeds/{id}", s.handleFeedDelete)
	mux.HandleFunc("POST /api/feeds/{id}/read-all", handleMarkScopeRead(s.cfg.FeedItems, domain.FeedItemRepository.MarkFeedRead))

	mux.HandleFunc("GET /api/feed-items", s.handleFeedItemBatch)
	mux.HandleFunc("GET /api/feed-items/order", s.handleAllFeedItemSnapshot)
	mux.HandleFunc("POST /api/feed-items/read", handleMarkIDsRead(s.cfg.FeedItems))
	mux.HandleFunc("POST /api/feed-items/read-all", handleMarkAllRead(s.cfg.FeedItems))
	mux.HandleFunc("GET /api/feed-items/{id}", s.handleFeedItemGet)
	mux.HandleFunc("PATCH /api/feed-items/{id}", handleSetRead(s.cfg.FeedItems))
	mux.HandleFunc("POST /api/feed-items/{id}/save", s.handleFeedItemSave)
	mux.HandleFunc("POST /api/feed-items/{id}/extract", s.handleFeedItemExtract)

	mux.HandleFunc("GET /api/opml", s.handleOPMLExport)
	mux.HandleFunc("POST /api/opml", s.handleOPMLImport)
}

func (s *server) registerFolderAndSettingRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/folders", s.handleFolderList)
	mux.HandleFunc("POST /api/folders", s.handleFolderCreate)
	mux.HandleFunc("PATCH /api/folders/{id}", s.handleFolderRename)
	mux.HandleFunc("DELETE /api/folders/{id}", s.handleFolderDelete)
	mux.HandleFunc("POST /api/folders/{id}/read-all", handleMarkScopeRead(s.cfg.FeedItems, domain.FeedItemRepository.MarkFolderRead))
	mux.HandleFunc("GET /api/folders/{id}/items/order", s.handleFolderItemSnapshot)

	mux.HandleFunc("GET /api/settings", s.handleSettingsGet)
	mux.HandleFunc("PUT /api/settings/retention", s.handleRetentionUpdate)
	mux.HandleFunc("PUT /api/settings/services/browserless", s.handleBrowserlessSave)
	mux.HandleFunc("DELETE /api/settings/services/browserless", s.handleBrowserlessDelete)
	mux.HandleFunc("DELETE /api/settings/services/browserless/token", s.handleBrowserlessTokenDelete)
	mux.HandleFunc("PUT /api/settings/services/smtp", s.handleSMTPSave)
	mux.HandleFunc("DELETE /api/settings/services/smtp", s.handleSMTPDelete)
	mux.HandleFunc("DELETE /api/settings/services/smtp/password", s.handleSMTPPasswordDelete)
	mux.HandleFunc("PUT /api/settings/kindle", s.handleKindleSettingsUpdate)

	mux.HandleFunc("POST /api/kindle/send", s.handleKindleSend)
	mux.HandleFunc("GET /api/kindle/sends", s.handleKindleSends)
}

func (s *server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if err := s.cfg.HealthCheck(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, statusResponse{Status: "error"})

		return
	}

	writeJSON(w, http.StatusOK, statusResponse{Status: "ok"})
}

func (s *server) handleAPINotFound(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusNotFound, errorResponse{Error: string(domain.ErrRequestFailed)})
}
