# Lantern

A lightweight, single-user, self-hosted RSS reader and read-later app with Send-to-Kindle.

- **Read later**: save a URL (in the app or through the external API) and read a cleaned-up version of the article, with browser bookmark (HTML) import/export.
- **Feeds**: RSS / Atom / RDF / JSON Feed, single-level folders, OPML import/export, per-feed sort order and default view, automatic pruning to the latest N articles per feed.
- **Unread filter**: the open article stays in the list after you read it, even if you reload the page.
- **Send to Kindle**: bundle unread articles into EPUB 3 (split at 20 MiB) and mail them over SMTP daily or on demand.
- **Installable PWA**: the app shell works offline; API data is never cached.
- **One container**: a single static Go binary with the web app embedded and SQLite storage.

## Quick start

Images are published to GitHub Container Registry for every release (`ghcr.io/eternasuno/lantern`, tagged with the version; `latest` follows stable releases; `linux/amd64` and `linux/arm64`). Save this as `docker-compose.yml` and run `APP_PASSWORD='a-strong-password' docker compose up -d`:

```yaml
services:
  lantern:
    image: ghcr.io/eternasuno/lantern:latest
    restart: unless-stopped
    ports:
      - "8080:8080"
    environment:
      APP_PASSWORD: ${APP_PASSWORD:?set APP_PASSWORD}
      APP_URL: http://localhost:8080
      # SESSION_SECRET: <32+ random bytes>  # keeps logins valid across restarts
    volumes:
      - lantern-data:/data

volumes:
  lantern-data:
```

Open <http://localhost:8080> and sign in with `APP_PASSWORD`. Behind a reverse proxy, terminate HTTPS there, set `APP_URL` to the public `https://` origin, and forward the `Origin` and `Host` headers.

## Configuration

Only bootstrap options are environment variables. The Browserless fallback (optional) and Kindle / SMTP settings are configured in the web UI (**Settings**) and take effect immediately.

| Variable | Default | Purpose |
| --- | --- | --- |
| `APP_PASSWORD` | required | Login password |
| `APP_URL` | `http://localhost:8080` | Public origin; used for the cookie `Secure` flag and CSRF `Origin` checks |
| `PORT` | `8080` | HTTP listen port |
| `DATA_DIR` | `/data` in Docker, `.data` locally | Directory holding `lantern.db` |
| `SESSION_SECRET` | random per start | 32+ bytes; set it so logins survive restarts |
| `ALLOW_PRIVATE_NETWORK` | `false` | Allow feeds, saved pages, and article images to be fetched from LAN / loopback addresses. This turns off SSRF protection for all of them, so any feed or page can reach your local network |

## Operations

- **Data**: mount `/data` as a directory or named volume (never a single file) and keep one instance per database. The container runs as UID `65532`; bind mounts must be writable by it.
- **Upgrading from 0.4.x**: the schema was reset and old databases are not migrated. Export OPML from the old version first (**Settings → 文章与订阅 → 导出 OPML**), deploy the new version, sign in, and import it. Saved pages, read state, and settings are not carried over. The new version stores its data in `lantern.db` and ignores the old `reader.db`, which you can delete afterwards.
- **Health check**: `GET /healthz` returns `200` when the server and database are healthy.
- **Shutdown and restarts**: shutdown is capped at 3 seconds and unfinished work is abandoned. If the database keeps failing, the process exits non-zero and `restart: unless-stopped` brings it back; `docker stop` never restarts it.
- **Browserless (optional)**: pages are fetched directly first; when that fails (for example on a bot check) and Browserless is configured, Lantern retries once through its `/unblock` API. Inside Docker, `localhost` is the Lantern container itself, so point the URL at the Browserless container or service name. Firewall Browserless's egress if you fetch untrusted pages, because the SSRF filter only covers Lantern's own HTTP fetches.

## Development

```sh
pnpm --dir web install
devenv up              # Go API on :8080 + Vite on :5173 (log in with dev-password)
```

Open http://localhost:5173. Development builds skip embedding the frontend; building the binary, linting, and tests need `pnpm --dir web build` first (Go embeds `web/dist`).

Without devenv, run `pnpm --dir web dev` and `APP_PASSWORD=dev-password APP_URL=http://localhost:5173 DATA_DIR=.data go run -tags dev ./cmd/lantern`.

Development variables live in `secretspec.toml` (values in the gitignored `.env`). Inside the devenv shell, `check` runs golangci-lint and the web typecheck/lint, and `tests` runs the Go (race) and web tests. End-to-end tests are opt-in: `devenv --profile e2e shell` adds a headless browser and the `e2e` command, which builds the app and runs the Playwright tests. Without devenv, install the browser once with `pnpm --dir web exec playwright install --only-shell chromium`.

## External API

Generate a token in **Settings → API** (up to 20; each token is shown once). Scripts, iOS Shortcuts, or browser extensions can then add a link to Read Later:

```sh
curl -X POST <APP_URL>/external/api/saved-pages \
  -H 'Authorization: Bearer <token>' \
  -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com/post"}'
```

It answers `201` with the saved page, `409` if the URL is already saved, and `401` for a missing or revoked token.
