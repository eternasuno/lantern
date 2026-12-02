---
name: reader-engineering
description: How the Lantern target Go + SQLite + SolidJS 2 SPA reader is built. Read before writing or reviewing Go packages, HTTP handlers, background workers, webpage/feed fetchers, EPUB/SMTP adapters, frontend state, or tests. Database, UI styling, and Docker build details live in conditional files.
---

# Reader Engineering

Product behavior lives in `reader-spec`. This skill defines the Go + SQLite + SolidJS 2 architecture.

Dependency versions come from `web/package.json` and `go.mod`.

Conditional files:
- Read [database.md](database.md) when modifying SQLite connections, migrations, schema, indexes, or repositories.
- Read [ui.md](ui.md) when modifying styling, layout, shared UI controls, focus handling, or article body rendering.
- Read [upstream-issues.md](upstream-issues.md) before upgrading dependencies or adopting Solid `action` / optimistic APIs.
- Read [deployment.md](deployment.md) when modifying `Dockerfile`, `go:embed` static serving, SPA fallback, or container build stages.

## Technology Choices

| Concern | Choice | Why |
| --- | --- | --- |
| Backend | Go, stdlib `net/http.ServeMux` | single static binary, low RAM (~20–50 MB) |
| IDs | `github.com/google/uuid` (`uuid.NewV7`), called directly | RFC 9562 UUIDv7 with built-in monotonic sequence counter; never reimplement or wrap it |
| Database | SQLite via `modernc.org/sqlite` + `github.com/pressly/goose/v3` | pure Go (`CGO_ENABLED=0`), single file, tracked transactional migrations, no external DB process |
| Feed parsing | `github.com/mmcdole/gofeed` (`rss` / `atom` / `json` subparsers + `DetectFeedType`) | RSS/RDF, Atom, and JSON Feed in one library; format-specific parsers keep `FD-PARSE-*` exact |
| Readability | `codeberg.org/readeck/go-readability/v2` | Readability.js port, faster & lower memory than archived `go-shiori/go-readability`, preserves Tailwind utility classes |
| HTML sanitizing | `golang.org/x/net/html` + `github.com/microcosm-cc/bluemonday` | relative `href`/`src` resolution, strict allowlist sanitization, link `target="_blank"` |
| Webpage fetch | Go `net/http` direct fetch, then an optional Browserless `/unblock` REST fallback (plain `net/http` JSON call; no browser-automation dependency) | zero-dependency fast path; bot-checked or JS-heavy pages are delegated only when a Browserless service is configured |
| Kindle EPUB & Mail | stdlib `archive/zip` + `image/{jpeg,png}` (EPUB 3) + `github.com/wneessen/go-mail` | incremental EPUB assembly (compressed chapters/images spooled to temp files, final ZIP streamed) with stored `mimetype` zip entry and bounded-memory image downscaling (`<= 1200×1600`, JPEG quality 75); context-aware SMTP (`3m` timeout) with implicit TLS (`465`) & mandatory STARTTLS (`587`) |
| Frontend SPA | SolidJS 2 (`solid-js`, `@solidjs/web`), `@solidjs/router`, `@solid-primitives/i18n`, `@tanstack/virtual-core`. Dev tooling: `@solidjs/diagnostics` | async-in-graph reactivity, Solid i18n primitives, thin custom wrapper over framework-agnostic `@tanstack/virtual-core` avoids the `@tanstack/solid-virtual` peer mismatch |
| Styling & Build | Tailwind CSS 4 (`@tailwindcss/vite`), daisyUI 5, Vite (`@solidjs/vite-plugin`), TypeScript, Biome, Vitest | native OXC Solid compiler (no Babel needed), zero runtime CSS-in-JS |

## Package Layout & Dependencies

```text
cmd/lantern        ──> internal/app, internal/http, internal/worker, internal/sqlite, internal/content, internal/fetcher, internal/epub, internal/mail, web (go:embed)
internal/app      ──> Go stdlib only
internal/http     ──> internal/domain, internal/worker
internal/worker   ──> internal/domain, internal/fetcher, internal/content, internal/epub, internal/mail
internal/sqlite   ──> internal/domain, internal/sqlite/migrations
internal/sqlite/migrations ──> database/sql + goose only (never internal/domain)
internal/content  ──> internal/domain
internal/fetcher  ──> internal/domain
internal/epub     ──> internal/domain
internal/mail     ──> internal/domain
internal/domain   ──> Go stdlib + github.com/google/uuid only
```

- `internal/app` manages request admission and drain, and orders shutdown of HTTP, extractions, and workers.
- `internal/domain` defines entities, value objects (`NormalizedURL`, `Retention`, `FolderName`), pure selection/retention logic, and repository/adapter interfaces. It imports no DB, HTTP, or UI libraries.
- Adapters never import each other or `internal/http`.

## Backend Architecture & Security Rules

- **Time**: Business code reads the current time only through an injected `domain.Clock`. `cmd/lantern` binds `time.Now`. Shutdown deadlines and timers use real time.
- **Auth & CSRF**:
  - `POST /api/auth/login` hashes both the submitted password and `APP_PASSWORD` with `crypto/sha256` before calling `crypto/subtle.ConstantTimeCompare` (preventing length timing leaks), protected by per-IP rate limiting. Sets an HMAC-SHA256 signed `HttpOnly` cookie (`SameSite=Lax`, `Secure` when `APP_URL` is `https://`).
  - All state-changing `/api/*` endpoints (`POST`, `PUT`, `PATCH`, `DELETE`) verify `Origin` (falling back to `Referer` **only** when `Origin` is absent; rejecting missing, `"null"`, or malformed headers with `403`). Parse the header and `APP_URL` with `net/url` and require exact equality of lowercase `Scheme`, lowercase `Hostname()`, and effective port (`80`/`443` defaults normalized).
- **Known limitations**: the login rate limiter keys on `RemoteAddr` and ignores `X-Forwarded-For`, so behind a reverse proxy all clients share one bucket; the Browserless endpoint is not network-restricted (its URL may be private/Docker and its page egress runs outside Go's dialer, so its operator must firewall it).
- **Dynamic external service config & job snapshots**: `content.WebpageExtractor` (not `internal/fetcher`, which receives the Browserless settings as an argument) reads the current `setting` row on each extraction, and `KindleSender` reads and **snapshots** the delivery + SMTP settings into the job when creating a `running` send — never cached at startup, and never mutated mid-delivery.
- **SSRF & Credential Boundaries**:
  - `internal/fetcher` wraps `net.Dialer.Control` so direct Go HTTP fetches (feeds, direct webpage extraction, EPUB images) resolve and reject loopback, private, link-local, and multicast IPs unless `ALLOW_PRIVATE_NETWORK=true`. Redirects re-run the dial-time check; hard timeouts (`15s`–`30s`) and body size caps (`10 MiB`) always apply.
  - Browserless (its URL may itself point to a private/Docker service; the call is not SSRF-filtered and does not follow redirects, so the token never leaves that host) executes remote page/subresource fetches outside Go's dialer (`CM-FETCH-2`). Strip `user:pass@` URL credentials from API responses, OPML exports, and logs, and never retry a credentialed URL through Browserless (`CM-URL-5`).
- **Secrets**: the Browserless token, `SMTPPassword`, `APP_PASSWORD`, `SESSION_SECRET`, and URL credentials must never be returned in API responses or written to structured logs. Settings responses expose them only as `*Configured` booleans. The Browserless token travels in the `/unblock` query string, so strip the URL text from any `*url.Error` before wrapping it: errors and logs never carry the request URL. Persisted SMTP errors (`kindle_send.error`) must not carry server text on AUTH failures (`smtp authentication failed (<code>)`), and must redact base64 (`Std`/`RawStd`/`URL`/`RawURL`) forms of the password and `AUTH PLAIN` blob, since servers may echo them. Whitespace-only secret input is treated as blank by both frontend and SQLite; non-blank secrets are stored untrimmed.
- **Workers**:
  - `RefreshQueue` keeps no in-memory queue or dedupe map: the database is the queue (`feed_schedule.next_refresh_at` plus `running` `feed_refresh` rows). Each of the bounded pool's workers (default `5`) claims the oldest due feed with no running attempt in one write transaction (`ClaimDueRefresh`), refreshes it, and finishes it in one transaction (`SucceedRefresh` / `FailRefresh`) that also sets the next due time (finish + `30` min) and the stored `updatedAt` / `failureCount` / `lastError` aggregates, so repeated failures (`failureCount >= 3`) surface in the UI (`FD-SCHED-*`). Idle workers wake on `Wake()` (HTTP handlers call it after `Create`, `ImportOPML`, or `RequestRefresh`; each successful claim wakes another worker) or a 1-minute poll; startup refreshes only overdue feeds. Fetch and parse failures are external and recorded as failed attempts. An internal database error releases the claim (`ReleaseRefresh`, bounded retry, then `OnFatal`), leaving the feed due and its aggregates unchanged; shutdown writes nothing, and startup `RecoverRunningRefreshes` marks leftover `running` rows `failed` (`interrupted`).
  - `KindleSender` acquires a per-process mutex/slot (`KindleSendInProgress` on conflict), persists the `running` `kindle_send` row with snapshotted delivery config, and **then** spawns the background worker using an application-owned `context.Context` (never `r.Context()`, which cancels when `202` is written). Startup marks any leftover `running` rows as `failed`. The next scheduled send time is stored in `kindle_schedule.next_send_at`; the scheduler checks immediately at startup and then every minute, and `ClaimDueSend` claims in one write transaction only when `next_send_at <= now`, delivery is configured, and no send is running (including the in-process slot). It inserts the `running` row and advances `next_send_at` to the next future occurrence in that transaction, and otherwise writes nothing so the send stays due (`KD-SCHED-1`). The scheduled EPUB date is the schedule-local date of the latest due occurrence snapshotted at claim (`ClaimedKindleSend.ScheduledFor`), never the worker clock; manual sends are undated.
- **Fail fast**: do not limp along on unexpected or unresolvable errors (worker goroutines do not `recover()`, except a panic while parsing an untrusted feed body, which becomes an external `FeedParserError`, as the HTTP extraction path already does). Persistent failure of the internal persistence layer (SQLite via domain repositories) in background code exits the process non-zero through the workers' `OnFatal` callback (`context.WithCancelCause` in `serveApp`), after a bounded retry or `3` consecutive failures (consecutive-failure counter); Docker restarts it. External failures (feed sites, SMTP, page fetches) and shutdown cancellation are never fatal. A missing `kindle_send` row (`ErrKindleSendNotFound`) is logged, not fatal. HTTP handlers return `500` for database errors instead of crashing the process. Graceful shutdown is hard-capped at `3s` in total (`shutdownTimeout`); unfinished work is abandoned.
- **Kindle EPUB layout** (`KD-BOOK-*`): `chapterMeta` carries `sectionNumber`, set by `packer.buildCandidatePlan` from the book's previous chapter (1 when a section opens, so it restarts per section and per split book); `nav.xhtml`/`toc.ncx` print it as the `N. ` prefix. The nav `<li id>` (`tocEntryID`, `toc-%04d`) and chapter file names use the one-based per-book index, and both chapter backlinks (`../nav.xhtml#toc-NNNN`) point at it. Any byte change to nav/NCX/OPF output must be mirrored in `chapterNavOpfUncompressedBytes`, which `TestChapterNavOpfUncompressedBytesMatchesRenderedDelta` checks byte for byte (split sizing depends on it).
- **Structured values as fields**: a value with internal structure is separate typed fields in every representation — SQLite columns, Go domain types, API JSON, and frontend state/drafts — never one formatted string parsed at each use (the Kindle schedule is `{ hour, minute, timezone }` / `send_hour` + `send_minute` + `timezone`, not `"08:30"`). Format strings only for display; opaque whole strings (URLs, IANA zone names, error text) stay single strings.
- **Static data vs task records**: entities and user-edited configuration (feeds, folders, settings) are kept apart from task records and runtime state (refresh attempts, send history, scheduler state) in Go types, API shapes, and SQLite tables; static records carry no runtime fields.
- **HTTP Errors**: handlers decode/validate request bodies once, map domain errors to `{ "error": "<ErrorCode>" }`, and keep internal causes in server logs only (`writeError` logs every 5xx cause sanitized, bounded, single-line; 4xx are not logged).

## Frontend Architecture (`web/`)

- **Routing** uses router matches as the source of truth for scope, open article, and unread filtering. Define routes with `@solidjs/router`'s `createRouter({ routes })` and navigate through links or `useNavigate()`. `SessionGuard` owns route access (`AC-AUTH-4`).
- **Dependencies** flow from routes and components to state accessors and actions, then to `web/src/api/`. The API client validates wire data (including UUIDv7 IDs and boundaries) and signals session expiry to state (`AC-AUTH-5`). Translate error codes with the typed dictionaries in `web/src/i18n/`. Import reactivity from `solid-js` and JSX types and DOM APIs from `@solidjs/web`. Keep `web/src/ui/` free of domain imports.
- **Library reads**. `library.ts` coordinates scope loads, `library-live.ts` handles live replacement, and `library-motion.ts` handles in-place reloads. `library-snapshot.ts` owns membership, order, and the accepted boundary. `library-window.ts` loads records for the rendered range, and `library-store.ts` owns the cache. Keep lists as ordered IDs and store each article once by ID. Mutate store drafts and reconcile records by ID so field updates preserve row identity. Project active state by ID so selection updates affect only the relevant rows.
- **Library writes**. Send read intents and mark-all barriers through `read-sync.ts`. `read-sync-state.ts` owns entries and snapshot stamps, `read-sync-settle.ts` handles rollback, and `read-sync-transport.ts` owns network calls and post-drain recovery. Do not use Solid `action`, `createOptimistic`, or `createOptimisticStore` for user mutations ([upstream-issues.md](upstream-issues.md)).
- **Virtualization**. `ArticleListBody` owns the range reporting and saved position it passes to `VirtualList`. Key rows by article ID and unmount the virtualizer whenever the list is hidden (`LIB-VIEW-1`). `VirtualList` and `virtual-list-*` own measurement, anchoring, and restore.
- **Forms**. Refetch server-derived fields that a save response omits (e.g. Kindle `nextSendAt`). Guard unsaved drafts with `beforeunload` for reload or close and `useBeforeLeave` for in-app navigation and history traversal.

## Testing

Tests must run anywhere, CI included, without the outside environment. The whole Go suite runs under `go test -race -timeout=30s ./...`.

- **Go isolation**: tests never read or write the disk, use the network, open sockets, depend on external services, or wait on real time (`time.Sleep`, `time.After` hang guards, wall-clock `time.Now`/`time.Since`). Inject side-effecting dependencies and replace them in tests: `domain.Clock`, the fetcher dialer and DNS lookup (in-memory `net.Pipe` connections), the SMTP `Config.DialContext`, the EPUB spool store, and in-memory SQLite via `sqlite.OpenMemory` (memdb VFS, unique name per test, shared by the read and write pools). Wait on fake ticks, channel signals, or `testing/synctest` virtual time. Read golden files with `//go:embed`. ID generation is not injected: `github.com/google/uuid` (`uuid.NewV7`, `uuid.NewString`) is called directly, and tests never assert generated ID values. Behavior that only shows on a real disk or across processes (flock, file permissions, symlinks, WAL) gets no unit tests.
- **Frontend isolation**: UI and state tests mock the request objects in `src/api/` (`test/setup.ts` mocks `client`, `feeds`, `settings`). After `vi.resetModules()`, configure them through the same module registry as the code under test (`ctx.api`, `harness.api`). They never stub global `fetch` or fake HTTP routes. Only `test/api-*.test.ts` stub `fetch`, and they own the wire format (URL, method, body).
- **`internal/domain`**: Go `testing` unit tests for URL normalization/credential redaction, OPML parsing/atomicity, feed selection/retention table cases, and Kindle 20 MiB splitting.
- **`internal/sqlite`**: repository contract tests against in-memory SQLite (`OpenMemory`) verifying snapshot grouping, order, boundary, and overflow, batch request order and missing IDs, the saved-page cap and duplicate precedence, `ON DELETE SET NULL` folder deletion, startup migration (including migration 004), and foreign keys across pooled connections. Use `EXPLAIN QUERY PLAN` for snapshot variants and batch primary-key lookups (`database.md`).
- **`internal/content` & `internal/fetcher`**: parser rules (`FD-PARSE-*`), `bluemonday` sanitization, `go-readability/v2` extraction fixtures, and SSRF dialer blocking private IPs / redirects.
- **`internal/http`**: `httptest.NewRecorder` coverage for SHA-256 constant-time auth cookie, login rate limit, parsed `Origin`/`Referer` CSRF check, async `202` Kindle enqueue + `409` recovery, and secret redaction.
- **`web/`**: Vitest in a client/DOM posture (`environment: 'jsdom'` or `'happy-dom'`, since `@solidjs/vite-plugin` emits SSR/server code under explicit `environment: 'node'`) for reactive Solid 2 stores/effects (note: `useBeforeLeave` does not fire on `history.back()` under `memoryHistory()`; verify popstate guards in a browser after in-app navigation, since `navigate_page` entries exercise `beforeunload` instead) + manual browser checks for responsive 3-column layout, focus recovery, and article body typography. `test/setup.ts` stubs `matchMedia` as wide, so lists stay mounted. For narrow or breakpoint cases, use `test/support/media-query.ts` (`setWide`). Restore tests install viewport metrics and a clamping `scrollTo` before the list's first configure (`test/support/restore-helpers.ts`), and they deliver scroll events one frame later, as a browser does. Reproduce list scroll and visibility bugs in the engine the user reported: Chromium hid the Firefox/Safari hidden-list bug.
