# Project Guide

Lantern is a single-user self-hosted RSS reader, read-later app, and Kindle EPUB mailer built as a single Go binary with an embedded SolidJS 2 SPA (`web/`) and SQLite.

## Repository Layout

- `cmd/lantern/` — application entrypoint for configuration, SQLite startup migration and recovery, and dependency wiring.
- `internal/app/` — process lifecycle for request admission and drain, and ordered shutdown of HTTP and workers.
- `internal/domain/` — core entities, value normalization/validation, selection/retention logic, and repository/adapter interfaces.
- `internal/sqlite/` — SQLite connection (`modernc.org/sqlite`), goose Go migrations (`migrations/`), and repository implementations.
- `internal/content/` — feed parsing (`gofeed` for XML and `encoding/json` for JSON Feed), Readability extraction (`codeberg.org/readeck/go-readability/v2`), HTML sanitization (`bluemonday`), and the webpage extractor (direct fetch, then Browserless fallback).
- `internal/fetcher/` — SSRF-safe HTTP client and the Browserless `/unblock` REST client.
- `internal/epub/` — EPUB 3 builder (`archive/zip`) with bounded-concurrency image embedding and 20 MiB splitting.
- `internal/mail/` — SMTP mail sender (`github.com/wneessen/go-mail`).
- `internal/http/` — HTTP handlers (`net/http.ServeMux`), password auth + HMAC session cookie, CSRF Origin/Referer check, OPML import/export, `/healthz`.
- `internal/worker/` — feed refresh queue/scheduler and Kindle async sender/scheduler.
- `web/` — SolidJS 2 (`solid-js`, `@solidjs/web`, `@solidjs/router`, `@solid-primitives/i18n`, `@tanstack/virtual-core`) with Tailwind CSS 4 and daisyUI 5. Vite (`@solidjs/vite-plugin`) builds the SPA to `web/dist/` for `go:embed`; `devenv up` runs the backend with the `dev` build tag (`web/embed_dev.go`), which embeds nothing, so it only needs `pnpm --dir web install`.
- `web/e2e/` — Playwright end-to-end tests and the local fixture site they fetch from.

## Project Skills

Read the relevant skill before making changes:

- [`lantern-spec`](.agents/skills/lantern-spec/SKILL.md) — product behavior: numbered rules, routes, UI behavior, API endpoints, Chinese copy, and key acceptance scenarios.
- [`lantern-engineering`](.agents/skills/lantern-engineering/SKILL.md) — engineering architecture: Go packages, dependency direction, error/security rules, testing; database, UI, and Docker build details live in conditional files indexed there.

## Workflow & Engineering Guardrails

- **Docs split**: `README.md` is for humans (what it is, how to run it, configuration). Anything agents need (architecture, rules, release mechanics, gotchas) lives here and in the project skills, never in the README.
- **Deployed**: Lantern is deployed; schema changes add a new goose Go migration (one file per version in `internal/sqlite/migrations`). A migration may change freely until a release ships it from `main`; after that it is frozen, and migrations must preserve existing data. The database enforces only structure (types, keys, `UNIQUE`, `NOT NULL`); business rules live in Go. Keep application code free of legacy compatibility shims or lenient-read paths outside migrations.
- **Fail fast**: unexpected or unresolvable errors exit the process. Internal database failures in background work can trigger worker `OnFatal`. External failures and shutdown cancellation stay nonfatal. See `lantern-engineering` for each worker’s failure handling.

- **Handoff**: a cross-session or cross-machine handoff lives at the repository root as `HANDOFF.md`, is committed with the branch, and is deleted before the branch merges into `main`.
- **Spec & code in sync**: update the matching `lantern-spec` file in the same change when product behavior changes.
- **Security**: never log or return secrets (`APP_PASSWORD`, `SESSION_SECRET`, Browserless token, SMTP password, API token secrets after their one-time create response, or URL `user:pass@` credentials). Keep Go SSRF IP filtering enabled unless `ALLOW_PRIVATE_NETWORK=true`. Enforce parsed `Origin` (or fallback `Referer` origin when `Origin` is absent) matching `APP_URL` on every state-changing `/api/*` endpoint; `/external/api/*` is Bearer-token only and exempt. The SPA page CSP forbids inline scripts (`script-src 'self'`) and article HTML renders in the page itself, so keep sanitization strict; never set page-wide `Referrer-Policy: no-referrer` (browsers then send `Origin: null` on same-origin POSTs and the CSRF check rejects them).
- **UI decisions**: no thumbnails, no per-list summary-line setting (summary is fixed at 3 lines), no keyboard shortcuts at all (no global hotkeys, shortcuts dialog, or user-menu item), no end-of-article next card (the transient touch pull hint of `RD-GESTURE-2` is the only end-of-article affordance), no manual refresh menu item, no "open in new page" list option; `+` beside `订阅源` opens the add-feed dialog directly and folders are created only from `移动到`. Details live in `lantern-spec`.
- **Test layers**: fast isolated tests run during development and on every pull request push; Playwright end-to-end tests in `web/e2e/` run against the built binary and gate merging. Put each behavior in the cheapest layer that proves it. Details in `lantern-engineering` Testing.
- **Test isolation**: Go tests never touch disk, network, sockets, or real time; inject clocks, dialers, spools, and in-memory SQLite instead, and the suite must pass under `-race -timeout=30s`. Frontend UI/state tests `vi.mock` the `src/api/` modules; only `test/api-*` tests stub `fetch`. End-to-end tests are the only exception.
- **Resource bounds**: every outbound HTTP request, feed parse, image download, list `limit`, and refresh worker pool must have explicit bounds/timeouts.

## Verification

| Command | Runs |
| --- | --- |
| `devenv shell -- check` | golangci-lint (including `govet`) and web typecheck and lint |
| `devenv shell -- tests` | Go race tests and web tests |
| `devenv --profile e2e shell -- e2e` | SPA and binary build, then Playwright end-to-end tests (extra arguments go to `playwright test`); the browser and the `e2e` command exist only in the `e2e` profile |
| `pnpm --dir web build` | Production SPA build (required before `go build` because of `go:embed`) |
| `devenv shell -- release-build` | SPA plus static linux/amd64 and linux/arm64 binaries in `out/`, the only input the `Dockerfile` packages |

CI runs in the same devenv shell (`.github/actions/devenv`). The `ci` workflow runs `check` and `tests` on every pull request push. The `e2e` workflow runs once a pull request is ready for review (drafts skip it), on `main`, and on demand. A release tag runs `release-build`, then `e2e` against the shipped amd64 binary, before pushing the image. Keep a pull request in draft while iterating.

Verify UI changes in a browser when touching layout or article rendering.
