# AGENTS.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Quick Reference

### Common Commands

| Task                     | Command                                                  |
|--------------------------|----------------------------------------------------------|
| Run cmd in dev shell     | `devenv shell -- <command>` (only if truly necessary)    |
| Build backend            | `make build`                                             |
| Build frontend           | `make frontend`                                          |
| Build everything         | `make`                                                   |
| Run server               | `./nexorious serve`                                      |
| Run migrations           | `./nexorious migrate`                                    |
| Migration status         | `./nexorious migrate status`                             |
| Run tests (Go)           | `go test -timeout 600s ./...`                            |
| Run single test          | `go test ./internal/api/... -run TestGamesList -v`       |
| Run tests with coverage  | `go test -timeout 600s -cover ./...`                     |
| Type check (frontend)    | `npm run check`  (from `ui/frontend/`)                   |
| Dead-code check (frontend)| `npm run knip`   (from `ui/frontend/`)                   |
| Run frontend tests       | `npm run test`   (from `ui/frontend/`)                   |
| Run one frontend test    | `npm run test game-card.test.tsx` (from `ui/frontend/`)  |
| Lint Go                  | `golangci-lint run`                                      |

### Environment Validation
```bash
go version   # expect go 1.27+
make --version
```

## Setup & Development

### Development Environment
Uses devenv for a reproducible shell (Go 1.27, golangci-lint, make, Node 26, TypeScript).

> **Run commands directly** — `go`, `make`, `npm`, etc. are all on PATH in the devenv-activated shell. Only use `devenv shell -- <command>` when a tool is genuinely not available in the current environment. The separator is `--` (never `devenv shell --command`).

To run the app and check a change in it (start, ports, reset, login, Playwright), use this worktree's dev instance: [docs/agents/dev-instance.md](docs/agents/dev-instance.md).

### Build
```bash
make             # frontend → guides → go build
make frontend    # builds React SPA into ui/frontend/dist/
make guides      # builds the help served at /help/ into docs/dist/
make build       # compiles the Go binary
```

`ui/frontend/dist/` and `docs/dist/` are gitignored and must be populated by `make frontend` and `make guides` before `go build`; the binary embeds them (`ui/ui.go`, `docs/embed.go`). Each holds a placeholder, so `go build` works without them.

### Initial Setup
```bash
devenv shell
make                     # builds everything
export DATABASE_URL="postgres://..."
export DB_ENCRYPTION_KEY="<random-secret>"  # required; generate: openssl rand -base64 32
# Optional: IGDB_CLIENT_ID + IGDB_CLIENT_SECRET for metadata enrichment
# Optional: PORT (default 8000), LOG_LEVEL (default info), WORKER_COUNT (default 4)
./nexorious serve        # starts server; visits /migrate if schema is pending
```

## Project Structure

One line per package: what it owns and the rule that guards it. Where a package has a doc comment (`go doc ./internal/<pkg>`), the details live there; read it before changing the package. A new package gets one line here, a new rule one sentence — never a list of its functions.

- `cmd/nexorious/` — the server binary, with the commands that need direct DB access (e.g. `migrate`, `restore`, `ensure-db-role`).
- `cmd/nexctl/` — the REST client binary; its command reference is the package doc (`cmd/nexctl/doc.go`). It talks to the server only over REST (`cliclient`), puts operations shared with MCP in `internal/clientops`, and never links the MCP SDK or `internal/mcptools` (`TestNexctlDoesNotLinkMCPSDK`).
- `internal/clientops/` — the one implementation of operations both nexctl and MCP run. Never prompts, imports neither cobra nor the MCP SDK.
- `internal/mcptools/` — the MCP tools at `/api/mcp`, mirroring nexctl's game/pool/tag/sync/doctor trees on `clientops`. Every tool declares its scope in `toolScopes` (`scope.go`), or `addTool` panics.
- `internal/cliclient/` — the REST client nexctl and MCP share. Holds no business rules: an operation that combines several calls goes in `internal/clientops`.
- `internal/cliui/`, `internal/cliauth/`, `internal/clicfg/` — nexctl's terminal helpers, the login/setup/migrate orchestration, and its local config file.
- `internal/api/` — Echo route handlers per domain and the request gates in `router.go`. Handlers translate HTTP to the owning modules, never own rules.
- `internal/apierror/` — the API error codes the SPA translates, each declared once with its status and English message; a handler answers with one through `apierror.New`. `guard_test.go` fails on a declared message as a string literal elsewhere, and on a code missing from the SPA's English `errors` catalog.
- `internal/db/` — `migrations/` (SQL, see [Migrations](#essential-workflow), and `NewMigrator`, the only constructor of a Bun migrator) and `models/` (hand-edited Bun structs).
- `internal/migrate/` — the app state machine, the one place it is computed (`DetermineState`), the `/migrate` handlers, and the database locks a migration run, a Ready server and `nexorious restore` hold against each other.
- `internal/restoremarker/` — the restore-in-progress marker in the database: `internal/backup` sets it, `internal/migrate` reads it and clears it once the restored database is up to date, and no migration run touches the database while it says restoring (a restore builds the schema itself).
- `internal/joblifecycle/` — the **only** writer of `jobs.status`, `job_items.status`, `dispatch_complete` and `river_job_id`, the creator of Jobs, items and their River jobs, and the only deleter of Jobs (spec: `docs/job-lifecycle.md`). Imports neither `internal/worker/tasks` nor `internal/api`; `guard_test.go` fails on a `jobs` delete or a raw `river_job` / `jobs.status` write outside it.
- `internal/jobfailure/` — the job and item failure codes the SPA translates, declared once; a failure with a known cause passes its code to `internal/joblifecycle`. Its test fails on a code missing from the SPA's English `errors` catalog.
- `internal/worker/tasks/` — the River workers that do a Job's work; every Job kind registers with the lifecycle in `tasks.RegisterLifecycleKinds`.
- `internal/scheduler/` — periodic River jobs (`BuildPeriodicJobs`).
- `internal/services/` — IGDB client, storefront clients, game matching.
- `internal/usergame/` — the **only** place user games are mutated: API, sync and import all call its operations.
- `internal/customcover/` — Custom covers: checking and converting an uploaded image, the files under `STORAGE_PATH`, and the one choice between a user's cover and IGDB's. Every read of a user's Game takes its cover through `Columns` or `Pick`, and its file is opened only through `Open`, since the name is not trusted after a restore (`guard_test.go`); `internal/usergame` sets and removes it.
- `internal/exportfile/` — the files of Export jobs under `STORAGE_PATH`. `jobs.file_path` is not trusted, since a restore loads it as the Backup has it: open or remove an export file only through this package (`guard_test.go`).
- `internal/importer/` — owns Import: the Import source registry, the CSV rules (Preset detection, Mapping), the Nexorious export format, a Job item's metadata and the per-field rules every source shares. The import handlers only translate HTTP to it; it imports neither `internal/api` nor `internal/worker/tasks`, and no other non-test code writes the format's name, its current version or the pools item's key as a literal (`guard_test.go`).
- `internal/notehtml/` — what a personal note may contain; `internal/usergame` cleans every note with it before storing, and it changes together with the SPA's sanitizer.
- `internal/externalgame/` — the **only** non-test code that writes `external_games` / `external_game_platforms` or row-locks them, and the one definition of editions (ADR 0008, ADR 0009). Imports neither `internal/joblifecycle`, `internal/worker/tasks` nor `internal/api`; `guard_test.go` enforces the write and import rules, not the locks.
- `internal/decision/` — the one owner of a user's Decision (Match, Skip, Unskip): the Jobs it touches, their items and Diff rows, around `internal/externalgame`'s editions lock (ADR 0014). Imports neither `internal/api` nor `internal/worker/tasks`; `guard_test.go` fails on a call to `externalgame.LockEditions` or the lifecycle's `SkipItems` outside it and `internal/externalgame`.
- `internal/igdbgame/` — the **only** non-test code that writes a `games` row, and the one mapping from IGDB metadata to it (ADR 0011). Imports neither `internal/joblifecycle`, `internal/worker/tasks` nor `internal/api`; `guard_test.go` enforces both.
- `internal/jobdiff/` — the **only** non-test code that reads or writes `changes`, a Job's Diff, and the one place it lists each game once (ADR 0007). Imports neither `internal/joblifecycle`, `internal/worker/tasks` nor `internal/api`; `guard_test.go` enforces both.
- `internal/pool/` — the **only** non-test code that writes `pools` / `pool_games`, and the one place their rules live (ADR 0012). Imports neither `internal/joblifecycle`, `internal/worker/tasks` nor `internal/api`; `guard_test.go` enforces both.
- `internal/pricetracking/` — price tracking of wishlisted games: the **only** non-test code that writes `price_tracking_defaults`, `price_targets`, `price_target_sellers`, `price_listings`, `price_quotes`, `price_seller_outages`, `price_wanted_platforms`, `price_wanted_storefronts` and `price_tracking_switch`, and the one place their rules live (ADR 0024). Imports none of `internal/usergame`, `internal/joblifecycle`, `internal/worker/tasks` and `internal/api`; `guard_test.go` enforces both.
- `internal/pricetracking/seller/` — the Sellers price tracking asks, one implementation each in the registry `All`. Prices come only from the seller itself, through the `Client` it is given, naming Nexorious, or the seller's own client where its API answers no other, and never around a bot check (ADR 0023); every Seller passes `TestSellerContract` on recorded answers.
- `internal/platformchoice/` — which Platforms a user is offered: the **only** non-test code that writes `user_platform_choices` (`guard_test.go`), and the one place the server decides whether a Platform is on or locked for a user. It is a display preference: no other server code asks it.
- `internal/storefront/` — owns a storefront Connection (`user_sync_configs.storefront_credentials`): its stored shape, connecting and disconnecting it, storing and loading it, and building the library adapter from it, and its store links (ADR 0010). Battle.net has no Connection: the module stores the library a browser hands over instead, and nothing in Nexorious connects to Battle.net (ADR 0027). Read and write the stored sign-in through it: `guard_test.go` fails on a string literal naming the column outside it, and on the module importing `internal/api`, `internal/worker/tasks` or `internal/joblifecycle`.
- `internal/dlcimport/` — imports the DLC a storefront says the user owns: stores its Owned extras (the **only** writer of `owned_extras`) and imports those IGDB has as DLC, outside Job work. Imports neither `internal/joblifecycle`, `internal/worker/tasks` nor `internal/api`; `guard_test.go` enforces both.
- `internal/gamedlc/` — a game's DLC as the user sees it, and a DLC's parent game, read from the database alone: a game's page never asks IGDB. Which IGDB game types count as DLC is `enum.DLCGameTypes`.
- `internal/gameversion/` — a game's Versions as the user sees them: listing each game once, and a game's page's versions, remakes and remasters, read from the database alone. Which steps lead from a version to its original is `enum.NextVersionStep`; the IGDB fetch follows them and stores the original.
- `internal/librarysmells/` — library health: the Checks and their fixes, which go through `internal/usergame`.
- `internal/auth/` — session + API-key auth. A read-scoped key may only use non-mutating methods; the exemptions are the lists in `scope.go` (`TestScopeAllowsRequest`).
- `internal/loginlimit/` — the failed-login attempt limit: the **only** writer of `login_failures` (`guard_test.go`); both steps of signing in count each attempt before checking the password or code.
- `internal/twofactor/` — Two-factor sign-in: the **only** writer of `user_two_factor`, `recovery_codes` and `pending_logins` (`guard_test.go`). Whatever changes a password or disables a user calls its `VoidPendingLogins` in the same transaction.
- `internal/dbrole/` — keeps the app's DB role unprivileged.
- `internal/filter/` — Bun query builder for user-game list filters, and the one place the list's sort rules and the title-matching rule (`TitleMatches`, for every search of the Collection) live.
- `internal/ratelimit/` — limiter interface: local (`x/time/rate`) and PostgreSQL (`SELECT FOR UPDATE`, multi-instance, opt-in).
- `internal/backup/` — backup and restore. A Backup holds rows and no schema: a restore builds the schema from the migrations and runs no SQL from the archive (ADR 0022), so an applied migration is never edited. Every operation runs under the service lock, and a restore in the server always ends by restarting the process.
- `internal/notify/` — notification events: the event-type registry, emitting events and delivering them to subscribed channels. An event that must commit with a change is emitted inside the caller's transaction.
- `internal/logging/` — the slog handler, `Key*` constants and error categories ([docs/logging-conventions.md](docs/logging-conventions.md)). Correlation ids come from `ctx`, never by hand (`TestNoCodeAddsCorrelationIDsByHand`).
- `internal/observability/` — the OpenTelemetry metrics and tracing setup.
- `internal/config/`, `internal/enum/`, `internal/middleware/`, `internal/crypto/`, `internal/dbutil/` — env config, shared enums, maintenance-mode middleware, at-rest encryption of secrets, and SQL `LIKE` escaping.
- `internal/repotest/` — what a guard test needs to check a rule across the repository or against the SPA's catalogs; a new guard uses it rather than finding the module root itself.
- `internal/testdb/` — the PostgreSQL test container and the one place its image is named; the `crossversion` build tag adds one of the oldest supported version. Only test code imports it (its guard test).
- `internal/changelog/`, `internal/dealregion/` — the embedded CHANGELOG parsed for the in-app changelog, and the psprices.com deal regions.
- `ui/` — `frontend/` (React SPA), plus the standalone `migrate/`, `db-error/`, `setup/` pages, embedded into the binary (`ui/ui.go`).
- `extension/` — the Browser helper add-on for Firefox and Chrome (`extension/README.md`): plain JavaScript with JSDoc types and no bundler, so the files shipped are the source files; every source reaches the browser's API through `api` (`src/browser-api.js`), which tests replace with a fake.
- `site/` — the public site, nexorious.org (Astro Starlight). It publishes the guides (a page per file in `docs/user/` and `docs/admin/`) and the Browser helper privacy policy from their single source in `docs/` (`site/scripts/sync-docs.mjs`), so those files carry no front-matter beyond a guide page's `sidebar`, and builds them a second time (`NEXORIOUS_SITE=help`, pages in `site/src-help/`) as the help the binary embeds. A nexorious.org page link anywhere else in the repository must reach a page and section of the build, and its file must be in the site job's path filter (`site/test-dist/`).
- `docs/` — guides (`user/`, `admin/`) and reference docs. The guides and the Browser helper privacy policy are built by `site/` into `docs/dist/`, which the binary embeds and serves at `/help/` in every app state (`docs/embed.go`, ADR 0016); every app link into them comes from `ui/frontend/src/lib/help-links.ts` or a standalone page, and the site CI job fails on one that no longer resolves.

## Architecture

### Startup & App State Machine
The app state machine is described in `go doc ./internal/migrate`; the request gates that hold every other route until it is `Ready`, in `go doc ./internal/api`; how `serve` starts River and the scheduler only once it is `Ready`, and drains River jobs on shutdown, in `go doc ./cmd/nexorious`.

### Database Layer
- **ORM**: Bun (`uptrace/bun`) with the `pgdriver` driver; queries use Bun's query builder, except in `internal/auth` (see its package doc).

### Frontend Stack
- Vite 8 + React 19 + TypeScript
- TanStack Router (file-based routes in `ui/frontend/src/routes/`)
- TanStack Query, Tailwind CSS v4, shadcn/ui, React Hook Form + Zod, TipTap
- Vitest + @testing-library/react

### Route Zones
The migration, setup and API zones, and the `/api/mcp` rules (API key only, never the session cookie; Origin check; absent when `MCP_ENABLED=false`), are described in `go doc ./internal/api`.

## Testing

### Policy

Write a test when:
- The behaviour is security-sensitive (auth, token validation, permission checks)
- There are multiple meaningful edge cases (missing fields, wrong types, not found, conflict)
- The logic is non-obvious or involves a subtle invariant
- A real bug was found — the test documents that it cannot regress

Skip a test when:
- The function is a thin wrapper or a struct field accessor
- The test only verifies that calling the function returns what it computes (tautology)
- The only assertion is "no panic on happy path" with no behavioural verification
- Coverage percentage is the motivation

There is no coverage gate in CI. The quality gate is: does the PR touching non-trivial logic include a test that would have caught a plausible bug in that logic?

### Shared database

Each package that needs a real database uses a shared PostgreSQL container that its `TestMain` gets from `internal/testdb`: it starts once per package per `go test` run, with migrations applied once. Each test calls `truncateAllTables(t)` at the top for isolation (it empties the package's tables with `testdb.Empty`, never `TRUNCATE`, which costs tens of milliseconds a call) and uses the shared `testDB` package variable — a per-test helper that starts its own container is too slow.

## Development Rules

> **Always ask questions if you are uncertain about something!**

### Essential Workflow
1. **Planning**: Design decisions, plans and follow-up tasks are recorded in GitHub issues (and their epics); repo docs describe only how things are. Read the issue and its epic before starting; the landed code is the authority. Domain terms live in `GLOSSARY.md`.
2. **Working on an issue**: When asked to work on an issue ("work on #825"), read it with `gh issue view <n> --comments` — later comments often correct the original — and treat every claim in it (diagnosis, proposed fix, file/function references) as a hypothesis to verify against the code; tell the user when the issue is wrong or stale instead of implementing against a false premise. Then present what you found and the change you intend, and **wait for explicit approval before making any change** — creating the branch and writing the first test count as changes. Verified ≠ approved; an explicit "just fix it" in the session overrides this. Cross-references in issue and epic bodies go stale: a hand-written list of child or related issues does not update when one closes or is re-scoped, so check a referenced issue's live state (`gh issue view <n> --json state`) and treat its current body as the authority.
3. **Claiming**: An issue is taken when it has an assignee or an open PR linked to it with `Closes #<n>` or `Part of #<n>` (`gh issue view <n> --json assignees,closedByPullRequestsReferences` shows only the `Closes` links; find `Part of` links with `gh pr list --search '"Part of #<n>" in:body'`). Check this before presenting a plan; if someone else holds the issue, stop and tell the user instead of starting. Once the user approves, claim it before any other change by commenting `/assign` (`gh issue comment <n> --body /assign`); the claim bot assigns the user and confirms. Open the PR with `Closes #<n>` when the work is ready for review. A claim with no open PR expires after 14 days; comment `/assign` again to renew it. When triaging an issue the user means to work on, claim it for them at triage the same way. The full rules: [CONTRIBUTING.md](CONTRIBUTING.md#claiming-an-issue).
4. **Branching**: Create a feature branch before starting any task.
5. **Migrations**: Add a new `.tx.up.sql` / `.tx.down.sql` pair in `internal/db/migrations/` named `YYYYMMDD<nnnnnn>_name.tx.up.sql`, where `<nnnnnn>` is a zero-padded running number (e.g. `20260503000001_name.tx.up.sql`); Bun discovers them via `Migrations.Discover(FS)`. What a file may contain, and how a Bun migrator is built: `go doc ./internal/db/migrations`.
6. **Testing**: The mechanical gates run automatically via hooks (see [Automated Checks](#automated-checks)). Run targeted tests (e.g. `go test ./internal/api/... -run TestX -v`) for the logic you're actively changing.
7. **Dead code**: After a Go change that **removes or renames a caller, deletes a code path, or refactors across package boundaries**, run `make deadcode` and reconcile any *new* entries against your diff — `staticcheck`'s `unused` only flags unexported symbols, so a newly-orphaned **exported** method slips past CI. Pure additions don't need it. The tool can't see reflection / `//go:embed` / interface-dispatch-only calls, so verify before deleting.
8. **Issues** you write describe behaviour and rules; they never ask for an `AGENTS.md` inventory update. A new package's doc comment carries its details.

### Out-of-Scope Findings
Most of what you notice outside the task is not a finding. Raise one only when you can state a concrete failure: given these inputs or this state, the code does the wrong thing (wrong result, data loss, crash, security hole, a guarded rule broken). Style, naming, "could be simpler", untested-but-working code, and risks you have not traced through the code are not findings: say nothing. Before raising one, confirm it in the code and search closed issues for a recorded decision. Report what survives once, at the end of the task, as a short list with each failure scenario, and offer to file a follow-up GitHub issue; create it only once the user agrees. Reporting nothing is the normal outcome.

This bar filters only what you raise unprompted during another task. It is not the test of whether work is worth doing: an architecture improvement, refactor or idea you are asked to review or work on is judged on what it improves against what it costs, not on whether it fixes a failure.

Give an issue its type and labels at creation (`gh issue create --type <Type> --label ...`): the type says what kind of work it is, the labels say everything else and never repeat the type. How to choose: [docs/agents/issue-tracker.md](docs/agents/issue-tracker.md#issue-types-and-labels).

### Branch Workflow (MANDATORY)
- ✅ Always create a branch before starting task work.
- ✅ **Every change lands through a PR.** `main` is protected by a ruleset with no bypass (require PR, squash-only); a direct push fails with `GH013`. This covers docs, CI workflows and one-line fixes alike.
- ✅ Merge with `--squash --delete-branch`, and only when the user explicitly says to.
- ✅ Put a closing keyword before **each** issue number in the PR body (`Closes #846, closes #847`).
- ✅ Keep the required `CI Gate` job in `.github/workflows/test.yaml` green and reporting when editing that file.

What `gh pr merge` does to the local checkout, the closing-keyword details and the `CI Gate` wiring: [docs/agents/pull-requests.md](docs/agents/pull-requests.md).

Renovate PRs (grouping, post-upgrade scripts, merging a major and a group PR of the same ecosystem): [docs/agents/renovate.md](docs/agents/renovate.md).

### Code Style

**Go (Backend)**
- Standard Go conventions: `camelCase` unexported, `PascalCase` exported, `UPPER_CASE` constants
- Errors returned, not panicked; wrap with `fmt.Errorf("context: %w", err)`
- Echo handler signature: `func (h *Handler) ListGames(c *echo.Context) error` — note `*echo.Context` (pointer) in v5; middleware is `func(echo.HandlerFunc) echo.HandlerFunc`
- Use `*bun.DB` for DB access; pass via dependency injection
- **Logging:** in request/job code use `slog.*Context(ctx, …)` (not bare `slog.*`) and the `internal/logging` `Key*` constants; set `logging.Cat(...)` on error/warn boundaries. Correlation ids (`request_id`/`job_id`/`river_job_id`/`user_id`) are injected automatically from `ctx` — never add them by hand. Never log secrets or bodies. Full conventions: [docs/logging-conventions.md](docs/logging-conventions.md).

**TypeScript (Frontend)**
- TanStack Query for server state; `useState` for local state only
- `routeTree.gen.ts` is generated by the TanStack Router Vite plugin and committed; never edit it by hand. After adding, moving, renaming or removing a route, run `npm run build` and commit the regenerated file with the route edit (the `Route tree is up to date` CI step fails on any difference). If a build dirties it while you haven't touched `src/routes/`, the committed copy is stale: leave it out of your commit, keep the change, and tell the user so it lands in its own `chore(frontend): regenerate route tree` PR.
- **Look and feel** follows [docs/frontend-style.md](docs/frontend-style.md): theme tokens instead of palette classes or hex colours (`palette-guard.test.ts` fails on them), the shared components, and one focus style.
- Stage files explicitly, not with `git add -A`.
- shadcn/ui components in `ui/frontend/src/components/ui/` follow an "include and prune" policy — knip removes any unused component or sub-export. If a feature needs a missing one, re-add it via `npx shadcn@latest add <component>`.
- **Responsive card-vs-table swaps** use the `useMediaQuery` hook (`@/hooks`) and render a single layout tree (`isMobile ? <cards> : <table>`), so the inactive layout isn't mounted and jsdom tests (which ignore CSS) don't see duplicated nodes. Examples: `game-list.tsx` and `admin/users/index.tsx`. CSS-only `hidden lg:block` toggles are for purely *presentational* tweaks (sidebars, info boxes, icon-only buttons, grid column counts).

### Automated Checks

Hooks enforce the quality bar (zero Go build/`golangci-lint` errors, zero `npm run check`/knip findings, all tests passing), so you rarely run the gates by hand. **Launch Claude Code from inside `devenv shell`** (or an active direnv); without `go`, `golangci-lint`, `node` and `jq` on `PATH` the Claude Code hooks silently no-op.

- **Each edit** (`.claude/hooks/post-edit.sh`): `gofmt` + `golangci-lint` on the Go package, or `prettier` + `eslint --fix` on the frontend file. Fix what it reports.
- **Turn end** (`.claude/hooks/stop-check.sh`): `go build ./...` / `tsc --noEmit` for dirty code — a nudge, not the gate.
- **`git push`** (devenv pre-push): the full Go and frontend suites — the hard gate. `git push --no-verify` bypasses it in a pinch.

### Nix

After any `go.mod` / `go.sum` change, run `./nix/update-go-vendor-hash.sh` and commit the updated `goVendorHash` in `flake.nix`; the `Nix Build` job fails `CI Gate` on a stale hash. Details: [docs/agents/nix.md](docs/agents/nix.md).

## Agent skills

### Issue tracker

Issues are tracked in GitHub Issues on `drzero42/nexorious` via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default five-role vocabulary (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`). See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one root `GLOSSARY.md` + `docs/adr/` (created lazily). See `docs/agents/domain.md`.

## Release Process (MANDATORY commit convention)

release-please cuts releases from the Conventional Commits on `main`. PRs are squash-merged as `<PR title> (#N)` with no body, so the **PR title** is the commit message: write it as a Conventional Commit (`feat:` minor, `fix:` patch, `feat!:` major; `chore:`/`ci:`/`docs:`/`refactor:`/`test:` no release). The PR description never reaches the commit.

The literal override start token belongs in a PR description only when you mean to override the release (release-please splits on it even inside prose or backticks); a `Release-As:` / `BREAKING CHANGE:` line outside an override block fails the `PR Commit Message` check.

Release notes and labels, cutting a release, overrides, skipping a release, 1.0.0: [docs/agents/releasing.md](docs/agents/releasing.md).

## Known Gotchas

- **`sql.ErrNoRows` vs DB errors** — always `errors.Is(err, sql.ErrNoRows)` to distinguish "not found" (→ 404/401) from real connection failures (→ 500); import `"database/sql"` for the sentinel. Bun wraps pgx errors into `sql.ErrNoRows`, so use the stdlib sentinel (not `pgx.ErrNoRows`)
- **`//go:embed all:dir`** — use `all:` prefix when the directory contains dot-files (e.g. `.gitkeep`); without it, Go silently excludes them and the build fails
- **Package name `migrate`** — `internal/migrate` uses package name `migrate`; when importing `uptrace/bun/migrate` inside that package, alias it: `bunmigrate "github.com/uptrace/bun/migrate"` to avoid the collision
- **`os.Exit` skips deferred calls** — call `pool.Close()` explicitly before any `os.Exit` in main; deferred `pool.Close()` will not run
- **Background goroutines** — use `context.Background()`, not `c.Request().Context()`, for work that outlives an HTTP handler
- **`errcheck` runs with `check-blank`** — every `_ =` error discard fails CI (`_test.go` exempt). **Handle** the error: an API handler logs and returns `echo.NewHTTPError(500, …)`, a worker logs. A discard that is genuinely fine is covered by the `std-error-handling` preset (`Close`/`Fprint`), the `(bun.Tx).Rollback` allowlist, or a per-site `//nolint:errcheck // <reason>`.
- **`gosec` is enabled** — findings fail CI (`_test.go` excluded). Fix genuine ones (tighten perms to `0600`/`0750`, guard user-derived paths against traversal); a confirmed false positive gets a per-site `//nolint:gosec // <why it's safe>`, never a config-wide exclusion.
- **`jobs` / `job_items` columns** — `jobs` has **no `updated_at`**; `job_items` has **no `error`** column (it's `error_message`). Check the migrations before naming a column.
- **Job and item status belong to `internal/joblifecycle`** — a raw `UPDATE` of `jobs.status`, `job_items.status`, `dispatch_complete` or `river_job_id` breaks ownership (an item can sit `pending` with no River job forever). Ask the module for a transition; `docs/job-lifecycle.md` defines when a Job waits on the user, completes or is recovered.
- **External games belong to `internal/externalgame`** — a write to `external_games` or `external_game_platforms` anywhere else fails the module's write guard test. Add an operation to the module instead; test fixtures write rows through `egtest`. Explicit row locks on these tables belong in the module too, but the guard does not check them (ADR 0009).
- **User-game mutations belong to `internal/usergame`** — hand-chaining platform inserts skips the invariant tail (wishlist, promotion, pools, tags). Call the module's operation.
- **Priority type mismatch** — `jobs.priority` is TEXT (`'high'`/`'low'`); `pending_tasks.priority` is INTEGER; keep the two columns apart
- **Service package import cycles** — if `internal/api` imports `internal/services/steam` and vice-versa, break the cycle by having each service package define its own local summary types; `router.go` bridges them with adapter structs that satisfy the handler's interface
- **Platform/storefront `icon` field** — DB stores bare filename (e.g. `steam-icon-light.svg`); API responses must construct `icon_url` as `/logos/storefronts/<name>/<filename>` (or `platforms/`). Logos are bundled in the SPA dist and served at `/logos/...` — not `/static/logos/`.
- **`user_game_platforms.platform` / `.storefront` are FKs** to `platforms(name)` / `storefronts(name)` (`ON DELETE RESTRICT`). `platform` is NOT NULL; `storefront` is nullable (a row with no storefront is never matched by a `storefront = ?` filter). Tests inserting platform rows must use **seeded** names (e.g. platform `pc-windows`, storefront `steam`), not arbitrary strings like `pc`, or the insert fails with a foreign-key violation.
- **bun raw scan struct tags** — when scanning raw SQL into a struct, bun maps columns by snake_casing the field name. If the column alias doesn't match exactly (e.g. `is_new_addition` → field `IsNewAdd` → bun expects `is_new_add`), the scan silently returns nil rows. Use explicit `bun:"column_name"` tags on all fields in raw-query result structs.
- **MCP `jsonschema` struct tags** are bare description strings; the `description=…` form panics at `AddTool`.
- **Links in the guides** — a guide page links to another published page (`sync.md`, `../admin/helm.md#…`, `../browser-helper-privacy.md`) relatively; `site/scripts/sync-docs.mjs` rewrites it to its page on nexorious.org and under `/help/`. A relative link to any other repository file becomes that file on GitHub at the release tag.
- **IGDB credentials are in secretspec, not the shell** — an unset `IGDB_CLIENT_ID` does not mean there are none. To ask IGDB something yourself, run a script through `secretspec run` with a reason: [docs/agents/dev-instance.md](docs/agents/dev-instance.md#igdb-credentials).
- **psql dev connection** — `psql nexorious` connects as you, the dev cluster's superuser. `psql "${DATABASE_URL/\/.s.PGSQL.5432/}"` connects as the unprivileged app role `nexorious_app`, as the server does: `DATABASE_URL` includes the full socket path, and this substitution strips the socket filename so psql gets just the directory as `host`.
- **Helm `values.schema.json` must stay in sync** — `additionalProperties: false` on `nexorious` means a field added to `values.yaml` under `nexorious:` must be registered in `deploy/helm/values.schema.json`, or `helm lint --strict` fails. A field with a `fail` guard on its placeholder default also needs `--set nexorious.<field>=x` in the lint step of `.github/workflows/test.yaml`; removing the field means removing that flag too.
