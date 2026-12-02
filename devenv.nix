{pkgs, ...}: {
  languages = {
    go = {
      enable = true;
      package = pkgs.go_1_27;
    };
    javascript = {
      enable = true;
      pnpm.enable = true;
    };
  };

  # .env is managed by SecretSpec's dotenv provider, not devenv's dotenv
  # integration, so silence the "found .env but not enabled" hint.
  dotenv.disableHint = true;

  # `devenv up` starts the Go server (:8080) and Vite HMR (:5173) together.
  # Open http://localhost:5173; dev variables live in secretspec.toml and .env.
  processes.backend.exec = "exec secretspec run --provider dotenv -- go run ./cmd/lantern";
  processes.frontend.exec = "exec pnpm --dir web dev";

  # Playwright runs the browsers built by nixpkgs. The `@playwright/test`
  # version in web/package.json must equal `pkgs.playwright-driver.version`.
  env = {
    PLAYWRIGHT_BROWSERS_PATH = "${pkgs.playwright-driver.browsers-chromium}";
    PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD = "1";
    PLAYWRIGHT_SKIP_VALIDATE_HOST_REQUIREMENTS = "true";
  };

  # Static checks and tests. `test` is avoided because the shell builtin would
  # shadow the script in PATH.
  scripts.check.exec = "go tool golangci-lint run ./... && pnpm --dir web check";
  scripts.tests.exec = "go test -race -timeout=30s ./... && pnpm --dir web test";

  # End-to-end tests: build the SPA and the binary, then run Playwright against
  # it. A prebuilt binary in E2E_LANTERN_BIN skips the build. Extra arguments
  # go to `playwright test`.
  scripts.e2e.exec = ''
    set -euo pipefail
    work=$(mktemp -d)
    trap 'rm -rf "$work"' EXIT
    bin=''${E2E_LANTERN_BIN:-}
    if [ -z "$bin" ]; then
      pnpm --dir "$DEVENV_ROOT/web" build
      go build -C "$DEVENV_ROOT" -o "$work/lantern" ./cmd/lantern
      bin="$work/lantern"
    fi
    E2E_LANTERN_BIN=$(realpath "$bin") E2E_DATA_DIR="$work/data" \
      pnpm --dir "$DEVENV_ROOT/web" exec playwright test "$@"
  '';

  # Release artifacts for the Dockerfile: the SPA, static linux/amd64 and
  # linux/arm64 binaries, and the empty /data directory, all under out/.
  scripts.release-build.exec = ''
    set -euo pipefail
    out="$DEVENV_ROOT/out"
    rm -rf "$out"
    pnpm --dir "$DEVENV_ROOT/web" build
    for arch in amd64 arm64; do
      CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -C "$DEVENV_ROOT" \
        -trimpath -ldflags="-s -w" -o "$out/linux/$arch/lantern" ./cmd/lantern
    done
    mkdir -m 0700 "$out/empty-data"
  '';
}
