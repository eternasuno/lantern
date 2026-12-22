---
name: lantern-deployment
description: Conditional file of lantern-engineering. Read when modifying Dockerfile, release-build, release.yml, go:embed asset serving, SPA fallback, or /healthz.
---

# Deployment Engineering

Operator setup, the `docker-compose.yml` example, and environment variables live in [README.md](../../../README.md) (human-facing; no compose file is committed and nothing is built locally); this file records build, runtime, and release mechanics for agents.

## Build & Image

- **Artifacts come from devenv**: the devenv `release-build` script builds `web/dist/`, then static binaries with the devenv Go toolchain (`CGO_ENABLED=0 GOOS=linux GOARCH={amd64,arm64} go build -trimpath -ldflags="-s -w"`) into `out/linux/<arch>/lantern`, and creates an empty `out/empty-data` (mode `0700`). Development, CI, e2e, and released images therefore share one toolchain. The `go` line in `go.mod` sets the exact Go version: when nixpkgs is older, `GOTOOLCHAIN=auto` (set in `devenv.nix`) downloads that release. Dependabot does not cover it, so bump it by hand for Go security releases. No Node or Go version lives in the `Dockerfile`.
- **`Dockerfile` only packages**: a single `gcr.io/distroless/static-debian12:nonroot` stage copies `out/${TARGETOS}/${TARGETARCH}/lantern` to `/lantern` and `COPY --chown=65532:65532 --chmod=0700 out/empty-data /data` (explicit numeric UID/GID ownership and `0700` mode since distroless has no shell). `.dockerignore` admits only `out/`, so `docker build` fails without running `release-build` first. Adding an architecture means adding it to both the `release-build` loop and `platforms` in `release.yml`.
- **Base image is unpinned**: the distroless tag floats without an `@sha256` digest so rebuilds pick up upstream security patches (CA certificates); if an upstream update breaks the image, fix it manually.
- `cmd/lantern` imports `_ "time/tzdata"` so user-selected IANA time zones (Kindle schedule) resolve without OS zoneinfo files; there is no `TZ` environment variable.
- **Container smoke check**: verify DB creation and a WAL write inside the built container running as UID `65532` with `/data` mounted as a directory.

## Runtime & Release

- **Vulnerability scan**: `.github/workflows/vulncheck.yml` runs `govulncheck` weekly and on demand, never on pull requests. When it reports a standard library vulnerability, upgrade Go to the fixed release.
- **Release**: pushing a `vX.Y.Z` tag runs `.github/workflows/release.yml`, which sets up devenv (`.github/actions/devenv`), runs `release-build`, runs `e2e` against the shipped `out/linux/amd64/lantern` (`E2E_LANTERN_BIN`), then packages `linux/amd64` + `linux/arm64` and pushes `ghcr.io/${{ github.repository }}` (currently `ghcr.io/eternasuno/lantern`) tagged `X.Y.Z`, plus `latest` for non-prerelease versions (metadata-action default `latest=auto`). The README example uses `:latest`. The workflow's verify job rejects tags whose commit is not an ancestor of `origin/main`, so tag merged `main` commits; before pushing any tag, read `release.yml` for its gates. A one-off build from another branch deletes that ancestry check in the branch's own `release.yml` (the workflow runs from the tagged commit) and must use a version below the next `main` release.
- **Single instance**: startup holds an exclusive advisory lock on `<DATA_DIR>/lantern.lock`; a second process exits with `another Lantern instance is already using DATA_DIR`, so a failed rebind during manual tests leaves the old binary serving.
- **Data**: `/data` must be a directory or named volume (SQLite needs `-wal`/`-shm`), writable by UID `65532`.
- **Shutdown & restarts**: `internal/app` caps graceful shutdown at `3s` (`shutdownTimeout` in `internal/app/shutdown.go`); Docker's default 10s `stop_grace_period` is only the SIGKILL backstop, so the compose example omits it (some deploy panels accept only an integer there). A persistent database failure exits non-zero and `restart: unless-stopped` restarts the container; `docker stop` never restarts it (`lantern-engineering` Fail fast rule).

## Static Serving & Routing (`internal/http`)

- Embed `web/dist/` with `//go:embed all:dist` in `web/embed.go` (`//go:build !dev`), exposed through `web.Assets()`. Because `go:embed` fails to compile if `web/dist/` is missing, default builds, lint, and tests need `pnpm --dir web build` first. The `dev` build tag (used by `devenv up`) swaps in `web/embed_dev.go`, whose `Assets()` returns an empty FS, so the backend serves no SPA (every static request is `404`) and `web/dist/` need not exist.
- Route dispatch order:
  1. `GET /healthz` — verifies SQLite `SELECT 1`; returns `200 ok` or `503`.
  2. `/external/api/*` — Bearer-token API, dispatched before the CSRF and session checks.
  3. `/api/*` — API handlers (unmatched `/api/*` returns `404` JSON, never SPA HTML).
  4. Embedded static assets — serve hashed assets (`/assets/*`) with long-lived `Cache-Control: public, max-age=31536000, immutable`; serve `index.html` with `Cache-Control: no-cache` for SPA fallback on extensionless `GET`/`HEAD` routes.
- In local development (`devenv.nix` + `secretspec.toml` with the `dotenv` provider), Vite serves `web/` on `http://localhost:5173` and proxies `/api/*` and `/external/api/*` to the Go server on `PORT` (`8080`), with `APP_URL` set to `http://localhost:5173`. `:8080` serves no SPA in that mode, and opening `127.0.0.1:5173` sends a mismatched `Origin` and fails CSRF (`403 Forbidden`); always open the exact `APP_URL` origin (`http://localhost:5173`).
