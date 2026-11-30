# Logging conventions

Nexorious emits structured JSON logs via `log/slog` (configured in
`cmd/nexorious/serve.go`). This document is the contract for how log lines are
produced so they stay correlatable, consistently keyed, correctly leveled, and
free of secrets. The seam lives in `internal/logging`.

## The call-site contract

**When a unit of work is in scope, use the `*Context` slog variants and pass the
context:**

```go
slog.InfoContext(ctx, "sync complete", logging.KeySource, src)
slog.ErrorContext(ctx, "load job_item", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
```

`internal/logging.ContextHandler` wraps the JSON handler and, **per log record**,
pulls correlation ids out of `ctx` and stamps them on the line. This only works
when `ctx` reaches the handler — and slog passes `ctx` to the handler **only** for
the `*Context` methods. A bare `slog.Info(...)` hands the handler
`context.Background()` and loses correlation.

Bare `slog.*` is correct **only** where there is genuinely no unit of work — the
startup/boot sequence in `serve.go`, config parsing, and the adapter factory. Those
lines carry no correlation id by design, and that is fine. (~56 such sites remain;
~340 in-request/in-job sites use the `*Context` form.)

To bind extra static attributes for a scope, use `.With` and still log with a
`*Context` method:

```go
l := slog.Default().With(logging.KeyJobType, jobType)
l.InfoContext(ctx, "starting")
```

## Correlation ids — injected automatically, never by hand

The `ContextHandler` injects these from `ctx`; **do not** add them as explicit
attributes (doing so duplicates the JSON key):

| Key             | Meaning                                            | Seeded by |
|-----------------|----------------------------------------------------|-----------|
| `request_id`    | One HTTP request                                   | `RequestIDMiddleware` (honors inbound `X-Request-Id`, else generates) |
| `user_id`       | The user the code acts for                         | `auth.AuthMiddleware` (on authenticated routes); Job work per its kind's `UserScope` (see [Which Jobs carry `user_id`](#which-jobs-carry-user_id)); other code acting for one user (the scheduler's per-store loop, the notify worker per recipient, setup — its two failure lines before the new user's row commits name an id that never got created; its access log line names the user only once the row has committed) via `logging.WithUserID(ctx, id)` |
| `job_id`        | The application job (`jobs.id`, a UUID) — the user-facing job | Job work, by the ctx `joblifecycle` returns (see below); code logging about a Job it does not run (an API handler, a dispatch worker that just created one) seeds it with `logging.WithJobID(ctx, id)`, per Job |
| `river_job_id`  | River's internal job id (a Postgres sequence int)  | `logging.WorkerMiddleware` (every River job) |

### `job_id` vs `river_job_id` — they are different values

River assigns every job an internal **int64** id (`river_job.id`). The application
has its **own** `jobs` table keyed by a **UUID** (`jobs.id`), which is what the API,
the `job_items` table, and users see. These are not the same number.

- `river_job_id` is seeded automatically by `WorkerMiddleware` onto **every** in-job
  line — use it to correlate one execution.
- `job_id` (the UUID) is the business id. A worker does not seed it by hand: the
  ctx `joblifecycle` hands back carries it, so every line below does too. A
  dispatch uses the ctx `StartDispatch` returns; an item worker the ctx
  `loadOwnedItem` returns (from `joblifecycle.Owns`). The module's own ending
  effects and recovery seed it the same way. `context.WithValue` is idempotent per
  key, so re-seeding the same value never duplicates the attribute.

Code that logs about one of several Jobs (a list handler, a loop over a user's
active syncs) seeds each one on a per-Job `ctx` (`logging.WithJobID(ctx, j.ID)`),
so the line is still found under `job_id`. That is safe only where the scope
carries no other `job_id`: API handlers, and a dispatch worker logging the Job it
just created.

### Which Jobs carry `user_id`

The same ctx carries `user_id` only when the Job's work is one user's. Each Job
kind says so with its `UserScope` (set where it registers, in
`tasks.RegisterLifecycleKinds`); a kind that does not say names nobody.

| Job type             | Job lines (dispatch, ending effects, recovery) | Item lines |
|----------------------|------------------------------------------------|------------|
| `sync`, `import`, `export` | the Job's user                           | the item's user (the same) |
| `store_link_refresh` | none — an all-users refresh is owned by an admin | the item's user (whose store it is) |
| `metadata_refresh`   | none — shared game metadata, owned by an admin  | none |

A Job owned by an admin on behalf of everyone never names that admin as
`user_id`: the line would label system work as one user's. The rule is per Job
type, so a store-link refresh for a single user still leaves its Job lines
without one.

If you log an id for a **different** entity than the user/job the code acts for
— one the scope already holds a value for — use a distinct key: `target_user_id`
(an admin creating another user), `target_river_job_id` (job-lifecycle recovery
naming a stuck item's River job from inside its own River job). Never reuse
`user_id`/`job_id`/`river_job_id`, or the line will carry two conflicting values
for one key.

`user_id`, `job_id` and `river_job_id` are enforced: `internal/logging/guard_test.go`
fails on any non-test use of `logging.KeyUserID`, `logging.KeyJobID` or
`logging.KeyRiverJobID` outside `internal/logging`. Code that needs one on a line
seeds it on `ctx` instead (`WithUserID`, `WithJobID`; `river_job_id` comes from
`WorkerMiddleware`). The one exception, `HandlePanic`, lives in `internal/logging`.

## Leveling policy

Re-level by what the code does with the condition, not by how bad the message reads.

| Level   | Reserved for                                                                   |
|---------|--------------------------------------------------------------------------------|
| `error` | Actionable failure — an operator must act: a DB failure that aborts the request (HTTP 500) or the job, data loss, a stuck/dead job, fatal startup failure. |
| `warn`  | Recoverable / handled — the code logs and continues: retries, best-effort side-effects (a non-critical `changes`/notification insert), per-item skips, transient external-API failures, expired/invalid credentials. |
| `info`  | Lifecycle — start/stop, connected, job started/finished, a completed action.   |
| `debug` | Per-item detail and verbose tracing.                                           |

The governing rule: **if the surrounding code handles the condition and continues
(loop `continue`, fall-through, `return nil`, a best-effort write), it is not
`error`.** When unsure between `warn` and `error`, keep `error`; between `warn` and
`debug`, pick `warn`.

## Attribute keys

`internal/logging/keys.go` is the single source of truth. Use the `Key*` constants
instead of string literals so keys never drift:

`KeyRequestID`, `KeyJobItemID`, `KeyTraceID`, `KeySpanID`,
`KeyJobType`, `KeySource`, `KeyOperation`, `KeyExternalGameID`, `KeyExternalID`,
`KeyDurationMS`, `KeyHost`, `KeyEndpoint`, `KeyStatus`, `KeyRoute`, `KeyOutcome`, `KeyCategory`,
`KeyErr`, `KeyStack`, `KeyTool`.

`KeyUserID`, `KeyJobID` and `KeyRiverJobID` are not on the list: only
`internal/logging` uses them, and the guard test enforces it (see
[Correlation ids](#correlation-ids--injected-automatically-never-by-hand)).

Attributes that have no constant (e.g. `"appid"`, `"backup_id"`, `"path"`) stay
as string literals. Add a constant only when a key is used widely enough to be
worth pinning.

`KeySource` carries the **canonical storefront slug** — the same value used as the
job `source` and the adapter-factory `case` label: `steam`, `playstation-store`,
`gog`, `epic-games-store`, `humble-bundle`, `amazon-games`. Use `KeySource` (never a custom
`"storefront"` key) on every per-source boundary, and never the legacy `"psn"`
value — `"psn"` may appear only as a human label inside a `msg`, never as a
`source` value. (A bare `"storefront"` string-literal key remains only where the
storefront is item metadata unrelated to the sync source, e.g. the import-item
platform-lookup warn — there it is not the alertable `source`.)

## Error taxonomy — the `category` field

Set a fixed, low-cardinality `category` on `error`/`warn` lines at failure
boundaries, so failures are aggregatable and greppable:

```go
slog.ErrorContext(ctx, "upsert external_game failed", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
```

| Category               | Use for |
|------------------------|---------|
| `logging.CategoryDB`           | database operations (queries, inserts, transactions, restore) |
| `logging.CategoryExternalAPI`  | outbound HTTP / third-party services (Steam, IGDB, PSN, GOG, Epic, shoutrrr) |
| `logging.CategoryValidation`   | bad input / unparseable data |
| `logging.CategoryAuth`         | credential / token / permission failures |
| `logging.CategoryConfig`       | misconfiguration (missing/invalid env, bad durations) |
| `logging.CategoryPanic`        | recovered panics — the Echo recover boundary and the River worker `ErrorHandler` |

Don't force a category where none fits (e.g. plain file/process failures in the
backup service, or `json.Marshal` of a fixed struct). Never put a category on
`info`/`debug` lines.

## Recovered panics

A recovered panic is surfaced as a distinct `level=error`, `category=panic` line
(separate from the resulting HTTP 500 access-log line / River failed-outcome line):

- **HTTP:** `api.PanicLogger()` (registered just outside `middleware.Recover()`)
  detects the `*middleware.PanicStackError` that Echo v5's recover returns and logs
  `"http: recovered panic"`, correlated by `request_id`. (Echo v5's `Recover` has no
  logging hook of its own; it converts the panic into an error and returns it, so we
  observe it one layer out.)
- **Workers:** `logging.WorkerErrorHandler` (wired as River's `ErrorHandler`) logs
  `"worker: recovered panic"` from `HandlePanic` with `job_type` and `river_job_id`.
  River calls `HandlePanic` above all middleware, so `river_job_id` is set
  explicitly there — the one place a correlation id is added by hand, because the
  `ContextHandler` cannot reach that boundary's ctx. (`HandleError` is a no-op:
  normal job failures are already logged once at `warn` by `WorkerMiddleware`.)

## External API calls and job outcomes — log once at the boundary

- **External HTTP calls** are logged automatically by the shared logging
  `http.RoundTripper` installed on every service client: one line per call with
  `host`, `endpoint` (URL path, **query stripped**), `status`, `duration_ms`. Do
  **not** add your own "calling X" / "got response" logs — that double-logs the
  boundary. (Limitation: the third-party `psnsdk` HTTP stack and the Epic/Legendary
  subprocess are not wrapped, so their calls aren't auto-logged.)
- **River job outcomes** are logged once by `WorkerMiddleware`: `job_type`,
  `outcome` (`completed`/`failed`), `duration_ms`. Don't re-log "job done" yourself.
  Routine high-frequency kinds (periodic maintenance — see
  `scheduler.MaintenanceJobKinds()` — plus `prune_events`) are passed to
  `NewWorkerMiddleware` as *quiet* kinds: their **successful** completion logs at
  `debug` so it doesn't bury user-initiated job outcomes. Failures always log at
  `warn`.

## The HTTP access log

One line per request, emitted by the Echo `RequestLogger` (`internal/api/router.go`),
keyed `method`, `uri`, `route` (the matched pattern, low cardinality), `status`,
`duration_ms`, plus `request_id`/`user_id` injected from ctx. Its **level is chosen by
status and route** (`requestLogLevel`, `internal/api/request_log_level.go`):

| Condition                                   | Level   |
|---------------------------------------------|---------|
| `status >= 500` (or handler error)          | `error` |
| `status >= 400`                             | `warn`  |
| successful asset/SPA/poll route (`isQuietRequestRoute`) | `debug` |
| everything else (meaningful API traffic)    | `info`  |

Quiet routes are static assets (`/static/*`, `/logos/*`, the SPA shell `/*`,
`/static/app.css`), the probe and scrape endpoints (`/health`, `/metrics`), and the
timer-driven UI poll endpoints (`/api/jobs/pending-review-count`,
`/api/jobs/status/:job_type`). Add a route here when it generates high-volume,
no-signal access lines.

## Secrets and PII

Never log a credential or PII value. Specifically:

- No passwords, API keys, session tokens/cookies, `npsso`, OAuth/refresh tokens, the
  DB encryption key, or `DATABASE_URL` (it contains a password). Log the **error** and
  a non-sensitive identifier (`username`, `storefront`; `user_id` comes from `ctx`) —
  never the secret.
- Never log full request or response bodies, or `Authorization`/`Cookie` headers. The
  Echo `RequestLogger` emits only `request_id`, `route`, `status`, `duration_ms`,
  `method`, `uri`, and `user_id` (test-asserted to exclude headers/bodies). When a
  bounded snippet of an upstream error body is genuinely useful, cap it (e.g.
  `io.LimitReader(body, 256)`) — never log the whole body.
- The logging `RoundTripper` strips the URL query string before logging — this both
  bounds cardinality and prevents leaking secrets that ride in the query (notably the
  Steam API key, `...?key=...`). This is test-asserted.
- For the rare case where a value derived from sensitive material must be logged, an
  available helper `logging.Redact(v)` returns a non-reversible masked string. It has
  no call sites today — the rule above (log the error, never the secret) plus the
  URL-query scrubber cover the current code — so reach for it only if such a case arises.

A grep audit (issue #907) confirmed no slog call passes the encryption key,
`DATABASE_URL`, decrypted credentials, tokens, or session values. Re-run it when
touching auth/sync/backup code.
