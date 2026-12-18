# Development Guide

## Releases

Releases are managed by [release-please](https://github.com/googleapis/release-please), which watches commits on `main` and maintains an open Release PR. Merge the Release PR when you're ready to ship.

### Normal release

1. Merge one or more `feat:` or `fix:` PRs to `main`.
2. release-please opens (or updates) a PR titled `chore: release main` proposing the next version.
3. Review the `CHANGELOG.md` diff and version bumps in `Chart.yaml`, `docker-compose.yml`, and `flake.nix`. The notes are GitHub's generated release notes, grouped by the labels the `PR Labels` workflow sets from each PR's commit type (see `.github/release.yml`); fix a misfiled entry by correcting the merged PR's label or title.
4. Merge the Release PR. CI (`release-artifacts.yaml`) then builds, for both amd64 and arm64, the raw binary, the `.deb`, the `.rpm`, and the multi-arch container image — all from the same per-arch binary — smoke-tests every package, checks the amd64 image runs as it should, publishes the GitHub Release assets, pushes the image and Helm chart, and advances the `release` branch. There is no nightly or dev build flow; artifacts are produced only when a release is published.

### Forcing a specific version

If you want the next release to be a specific version (e.g. bump minor instead of patch), put a `BEGIN_COMMIT_OVERRIDE` block in the **PR description** before squash-merging. It must hold the full commit message (the title line, a blank line, then the trailer):

```
BEGIN_COMMIT_OVERRIDE
fix: whatever the PR title is

Release-As: 0.2.0
END_COMMIT_OVERRIDE
```

Squash commits carry only the PR title (`squash_merge_commit_message=BLANK`), so a bare `Release-As:` line in the description would never reach the commit. release-please reads the override block from the merged PR instead. The `PR Commit Message` check fails a PR that has a `Release-As:` line outside such a block. (Pushing an empty commit straight to `main` no longer works; `main` is protected.)

release-please will then update the open Release PR to propose the specified version.

### Version bump rules (pre-1.0)

| Commit prefix | Version bump |
|---|---|
| `fix:` | patch (0.1.0 → 0.1.1) |
| `feat:` | minor (0.1.0 → 0.2.0) |
| `feat!:` or `BREAKING CHANGE:` footer | 1.0.0 |
| `chore:`, `docs:`, `ci:`, etc. | no release |

Until 1.0 is intended, put a breaking change under `feat:` or `fix:` and describe it in the release notes.

## Prerequisites

- [devenv](https://devenv.sh) installed
- Run `devenv shell` to enter the development environment

## Building

Inside `devenv shell`, the toolchain (Go, Node, make, golangci-lint) is on `PATH`.

```bash
make             # build the frontend, then the Go binary
make frontend    # build only the React SPA into ui/frontend/dist/
make build       # compile only the Go binary (expects dist/ to exist)
```

`ui/frontend/dist/` is gitignored and embedded into the binary at build time, so `make frontend` (or a full `make`) must run before `make build`.

Common commands:

| Task | Command |
|---|---|
| Build everything | `make` |
| Build backend only | `make build` |
| Build frontend only | `make frontend` |
| Run server | `./nexorious serve` |
| Run migrations only | `./nexorious migrate` |
| Migration status | `./nexorious migrate status` |
| Run Go tests | `go test -timeout 600s ./...` |
| Run frontend tests | `npm run test` (from `ui/frontend/`) |
| Type check frontend | `npm run check` (from `ui/frontend/`) |
| Lint Go | `golangci-lint run` |

## Running a dev instance

Each checkout and worktree runs its own instance from devenv: its own PostgreSQL 19 cluster, server and Vite dev server, on ports of its own. [docs/agents/dev-instance.md](docs/agents/dev-instance.md) is the full guide (ports, logging in, IGDB credentials, Playwright, observability); the short version:

```bash
devenv up -d                     # PostgreSQL, the server (make build + serve --migrate) and Vite
echo $PORT $VITE_PORT            # this checkout's ports: 8000 and 3000 in the main checkout
devenv tasks run dev:reset       # reset the database to the committed fixture
devenv processes restart nexorious   # rebuild and restart the server after a Go change
devenv processes down            # stop everything
```

Open `http://localhost:$VITE_PORT` (hot reload) and log in as `admin` / `nexorious-dev`. The instance connects as the unprivileged app role `nexorious_app`, as production does; the shell's `DATABASE_URL` names it, and `psql nexorious` connects as you, the cluster's superuser. PostgreSQL listens on a Unix socket only, at `$PGHOST`.

IGDB credentials are optional: declare them with secretspec (`secretspec config global init`, then `secretspec set IGDB_CLIENT_ID` / `IGDB_CLIENT_SECRET`) and only the server process sees them.

> **Coming from PostgreSQL 18?** A data directory from an older major version won't start under 19. Wipe the cluster and let devenv recreate it (this deletes the dev data): `devenv processes down`, then `devenv tasks run db:wipe`, then `devenv up -d`.

### Stopping PostgreSQL

Due to a [known devenv bug](https://github.com/cachix/devenv/issues/2619), Ctrl+C on a foreground `devenv up` kills the process manager but can leave PostgreSQL running. Stop it cleanly with:

```bash
devenv tasks run db:stop
```

This is also how to test the DB-unavailability path in the app (Gate 1 redirects to `/db-error` within ~5 seconds of the DB going down).

### Resetting the database

- `devenv tasks run dev:reset` resets the database to the committed fixture through the running server (the instance must be up).
- `devenv tasks run db:wipe` deletes the whole cluster (after `devenv processes down`); the next `devenv up` recreates it with an empty database.
- `devenv tasks run dev:fixture` regenerates `dev/fixture.tar.gz`. Run it before a change moves the restore baseline past the fixture; `TestDevFixtureIsRestorable` fails once the fixture can no longer be restored.

## Database Migrations

Migrations live in `internal/db/migrations/` as paired SQL files named `YYYYMMDD<nnnnnn>_name.tx.up.sql` / `.tx.down.sql`, where `<nnnnnn>` is a zero-padded running number (e.g. `20260503000001_initial.tx.up.sql`). The `.tx` is required; what a file may contain is in `go doc ./internal/db/migrations`, and a test enforces it. They're discovered automatically (via `//go:embed`), but not applied silently — `serve` detects a pending schema and serves the `/migrate` page; apply them there or with `./nexorious migrate`. To add one:

```bash
touch internal/db/migrations/20260101000001_my_change.tx.up.sql
touch internal/db/migrations/20260101000001_my_change.tx.down.sql
```

Check status without applying:

```bash
./nexorious migrate status
```

## CLI Subcommands

The `nexorious` binary uses [cobra](https://github.com/spf13/cobra) subcommands:

| Subcommand       | What it does                                                   |
|------------------|----------------------------------------------------------------|
| `serve`          | Start the HTTP server                                          |
| `migrate`        | Apply all pending DB migrations and exit                       |
| `migrate status` | Print pending migrations without applying them                 |
| `ensure-db-role` | Make the `DATABASE_URL` role an unprivileged owner of the database, connecting as a superuser |
| `reset-password` | Reset a user's password directly in the database (offline)     |
| `version`        | Print build version and commit SHA                             |

Everything a user does against a running server (logging in, API keys, first-admin setup, setup restore, backups) belongs to the `nexctl` client; its command reference is `go doc ./cmd/nexctl`.

Running `./nexorious` with no subcommand prints the help overview and exits non-zero; `serve` must be explicit to start the server.

A persistent `--config <file>` flag on the root command loads a `.env`-style file before parsing environment variables.

## Observability

Nexorious ships an OpenTelemetry metrics pipeline, opt-in OTLP tracing, and an opt-in pprof endpoint.

**What's instrumented, and where:**

- `internal/observability` owns the OTel meter provider and a dedicated Prometheus registry, and exposes `MetricsHandler()` (mounted at `/metrics`) plus `RecordSyncOutcome` / `RecordSyncItems`.
- `cmd/nexorious/serve.go` calls `observability.Init(cfg, version)` early, attaches the `bunotel` query hook to the `*bun.DB` (database metrics), and adds the `otelriver` middleware to **both** River clients (job metrics, `river_work_*`).
- `internal/worker/tasks/sync.go` records the business metrics `nexorious_sync_total{source,status}` and `nexorious_sync_items_total{source,outcome}` at the `SyncCheckJobCompletion` finalization point.

**Scraping metrics in dev:**

```bash
./nexorious serve                                    # /metrics is on by default
curl -s localhost:$PORT/metrics | grep river_work     # River job metrics
curl -s localhost:$PORT/metrics | grep nexorious_     # sync business metrics (after a sync runs)
```

`nexorious_sync_*` series only appear once at least one sync job has completed. Set `OTEL_METRICS_ENABLED=false` to remove the endpoint.

**Adding a new metric:** create the instrument from the package meter in `initInstruments` (`internal/observability/observability.go`), expose a `Record…` helper that guards a nil instrument, and call it from the relevant code path. Keep labels **bounded** — never label by `user_id` or any unbounded/high-cardinality value. The package test asserts no `user_id` label leaks into the scrape; mirror that guard for new labels.

**Profiling with pprof:**

```bash
PPROF_ENABLED=true ./nexorious serve
go tool pprof -http=:8080 http://127.0.0.1:6060/debug/pprof/heap   # interactive heap flame graph
go tool pprof http://127.0.0.1:6060/debug/pprof/goroutine          # goroutine dump
```

The listener binds loopback only (`PPROF_ADDR`, default `127.0.0.1:6060`) and is off unless `PPROF_ENABLED=true`. In a cluster, reach it with `kubectl port-forward <pod> 6060:6060` first.

**Tracing:**

Set `OTEL_EXPORTER_OTLP_ENDPOINT` to an OTLP/HTTP endpoint and the drop-in span sources start exporting: `otelriver` (one root span per River job), `otelhttp` (outbound API calls — wired via `observability.HTTPTransport()`, which the service clients use (the PSN library's internal auth calls bypass it)), and `bunotel` (DB queries). A sync renders as one waterfall: `river.work` → external API spans → query spans.

```bash
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 ./nexorious serve
```

With tracing on, log lines emitted inside a traced job/request carry `trace_id`/`span_id` (added by `observability.NewTraceContextHandler`, chained in `serve.go`). Unset the variable and tracing is fully off — no exporter, noop tracer providers, plain log lines. Sampling and batching follow the standard OTel env vars (`OTEL_TRACES_SAMPLER`, `OTEL_TRACES_SAMPLER_ARG`, `OTEL_BSP_*`); the default samples everything. To see traces (and metrics) wired into Grafana with zero setup, use the local Grafana below.

**Local Grafana:**

`devenv tasks run otel:up` starts one shared `grafana/otel-lgtm` container (Grafana + Tempo + Prometheus + Loki) for every running dev instance: traces are pushed to it over OTLP, its Prometheus scrapes each instance's `/metrics`, and Grafana at <http://localhost:4000> provisions the committed dashboard `deploy/observability/nexorious-dashboard.json`. It needs Docker; `devenv tasks run otel:down` stops it. Restart a running server after `otel:up` so it sends traces. Details, including how instances are told apart: [docs/agents/dev-instance.md](docs/agents/dev-instance.md#observability-opt-in-needs-docker). The same dashboard JSON powers the Helm chart's opt-in `dashboard` object — see the admin guide's [Monitoring and operations](docs/admin/monitoring.md#metrics-in-production-helm) page for the production (ServiceMonitor + dashboard) side.

## Test Coverage

Run coverage across all packages:

```bash
go test -timeout 600s -cover ./...
```

Per-package detail (useful for finding gaps):

```bash
go test -timeout 600s -coverprofile=coverage.out ./internal/<pkg>/...
go tool cover -func=coverage.out | grep -v "100.0%"
```

## Project Layout

The packages, and the rule that guards each, are listed in the [Project Structure](AGENTS.md#project-structure) section of AGENTS.md. The route handlers in `internal/api/` are the source of truth for available API endpoints — each domain has its own handler file with the registered routes.

## Tech Stack

- **Backend**: Go 1.27, Echo v5, Bun ORM, River job queue, pgx/v5
- **Frontend**: React 19, Vite 8, TypeScript, TanStack Router + Query, Tailwind CSS v4, shadcn/ui
- **Database**: PostgreSQL; which versions Nexorious runs on, and which each deployment can back up and restore, are in [PostgreSQL versions](docs/admin/postgresql-versions.md). CI and the dev database run 19.
- **Testing**: stdlib `testing` + testcontainers-go (Go); Vitest + @testing-library/react (frontend)

## Container Image (Docker)

The repo ships a multi-stage `Dockerfile` that builds the React SPA, compiles the Go binary, and produces a minimal Alpine runtime image containing the `nexorious` binary, `ca-certificates`, the PostgreSQL client tools of every version its Alpine release packages (for backup/restore, see [PostgreSQL versions](docs/admin/postgresql-versions.md)), and `legendary-gl` and `nile` with their Python runtime (for Epic Games Store and Amazon Games sync). No Go or Node toolchain, source, or git is shipped in the final image.

**Build** (full source build — the default `runtime` target):

```bash
make docker   # builds the runtime target, tags nexorious:local
```

Or directly, e.g. to pass explicit version metadata:

```bash
docker build --target runtime \
  --build-arg VERSION="$(git describe --tags --always --dirty 2>/dev/null || echo dev)" \
  --build-arg COMMIT="$(git rev-parse --short HEAD)" \
  -t nexorious:local .
```

The `Dockerfile` shares a single `runtime-base` stage between `runtime` (the full source build above) and `runtime-ci` (used only by CI, which copies a prebuilt per-arch binary from a buildx named context instead of compiling). Building `runtime-ci` locally requires that named context — see `.github/workflows/release-artifacts.yaml`.

**Run the server:**

```bash
docker run --rm -p 8000:8000 \
  -e DATABASE_URL="postgres://user:pass@host:5432/nexorious?sslmode=disable" \
  nexorious:local serve
```

**Run migrations (one-shot):**

```bash
docker run --rm \
  -e DATABASE_URL="postgres://user:pass@host:5432/nexorious?sslmode=disable" \
  nexorious:local migrate
```

**Print version:**

```bash
docker run --rm nexorious:local version
```

All configuration is via environment variables (see `internal/config/`). The `ENTRYPOINT` is the `nexorious` binary, so the `CMD` (default `serve`) is the cobra subcommand — pass `migrate`, `migrate status`, `version`, etc. as arguments.


