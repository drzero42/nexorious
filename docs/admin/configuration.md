---
sidebar:
  order: 8
---

# Configuration

Nexorious is configured entirely through environment variables. Two things are genuinely required — a database connection and an encryption key — and IGDB credentials are required in practice. Everything else has a sensible default, so a minimal configuration is short.

## The essentials

- **Database connection.** Either set `DATABASE_URL` to a full `postgres://…` URL, or set the individual `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, and `DB_NAME` parts. If `DATABASE_URL` is present it wins; otherwise the parts are assembled into one. Connect directly to PostgreSQL, or through a connection pooler in session mode: a migration run holds a lock that lives as long as its database session, which a pooler in transaction or statement mode does not keep.
- **`DB_ENCRYPTION_KEY`** (required) — a random secret used to encrypt sensitive data at rest, above all users' stored sync credentials and the secrets behind their [Two-factor sign-in](../user/getting-started.md#two-factor-sign-in). Generate one with `openssl rand -base64 32`. **Keep it safe and unchanged:** if you lose it or change it, the data encrypted under it can no longer be decrypted. Affected users have to reconnect their sync accounts. Users with Two-factor sign-in are still asked for a second factor, but the codes from their authenticator app no longer work: they sign in with a Recovery code and turn Two-factor sign-in off and on again, or you [turn it off for them](admin-section.md#two-factor-sign-in), which works without the old key.
- **`IGDB_CLIENT_ID` / `IGDB_CLIENT_SECRET`** — credentials for IGDB, which powers search, cover art, and all metadata enrichment. The server runs without them, but search, adding games by search, and importing a library from any source won't work until they're set. See [Setting up IGDB credentials](igdb.md).
- **`SESSION_COOKIE_SECURE`** — `true` by default, which tells browsers to send the login cookie only over HTTPS. With it on, logging in over plain HTTP on anything other than `localhost` silently fails; set it to `false` only when you deliberately serve over plain HTTP (a trusted LAN, say), and keep it `true` behind HTTPS.
- **Where config lives.** With the `.deb`/`.rpm` packages, configuration is the env file at `/etc/nexorious/nexorious.env` (read by the systemd service); the package presets `STORAGE_PATH` and `BACKUP_PATH` to `/var/lib/nexorious` and generates `DB_ENCRYPTION_KEY` for you on first install — never change that generated key afterwards. With Docker, Helm, or the raw binary, you supply the same variables your usual way.

## Full reference

All variables, grouped by area. Anything without a default is unset unless you provide it.

**Database**

| Variable | Default | Description |
|---|---|---|
| `DATABASE_URL` | — | Full PostgreSQL connection URL. Takes priority over the `DB_*` parts below. |
| `DB_HOST` | `localhost` | Database host (used only when `DATABASE_URL` is unset). |
| `DB_PORT` | `5432` | Database port. |
| `DB_USER` | `nexorious` | Database user. |
| `DB_PASSWORD` | `nexorious` | Database password. Change this for any real deployment. |
| `DB_NAME` | `nexorious` | Database name. |

**Security & sessions**

| Variable | Default | Description |
|---|---|---|
| `DB_ENCRYPTION_KEY` | — (required) | Secret for at-rest encryption of stored credentials. Generate with `openssl rand -base64 32`; keep it stable. |
| `SESSION_EXPIRE_DAYS` | `30` | How long a login session stays valid. |
| `SESSION_COOKIE_SECURE` | `true` | Restrict the session cookie to HTTPS. Set `false` only for plain-HTTP access (see above). |

**IGDB**

| Variable | Default | Description |
|---|---|---|
| `IGDB_CLIENT_ID` | — | IGDB/Twitch client ID. |
| `IGDB_CLIENT_SECRET` | — | IGDB/Twitch client secret. |
| `IGDB_ACCESS_TOKEN` | — | Advanced: supply a pre-obtained access token instead of letting Nexorious fetch one from the client ID and secret. Normally leave unset. |
| `IGDB_REQUESTS_PER_SECOND` | `4.0` | Outbound IGDB request rate. The defaults respect IGDB's published limits — only lower them if asked to. |
| `IGDB_BURST_CAPACITY` | `4` | Burst allowance for the IGDB rate limiter. |
| `IGDB_MAX_RETRIES` | `3` | Retries for a failed IGDB request. |
| `IGDB_BACKOFF_FACTOR` | `1.0` | Backoff multiplier between IGDB retries. |

**Steam**

| Variable | Default | Description |
|---|---|---|
| `STEAM_REQUESTS_PER_SECOND` | `5.0` | Outbound Steam request rate, shared by every Steam sync running at once. Achievement lookups have their own allowance at the same rate. |
| `STEAM_BURST_CAPACITY` | `1` | Burst allowance for the Steam rate limiter. |

**Storage & paths**

| Variable | Default | Description |
|---|---|---|
| `STORAGE_PATH` | `./storage` | Where uploads and other persistent files live. Put this on a persistent volume in containers. |
| `BACKUP_PATH` | `./storage/backups` | Where backups are written. Also needs to persist. |
| `SKIP_PRE_MIGRATION_BACKUP` | — | Unset. Only the exact value `true` makes migration runs skip the [pre-migration backup](upgrading.md#the-pre-migration-backup); any other value takes it. Leave it unset: see [When the pre-migration backup fails](upgrading.md#when-the-pre-migration-backup-fails). |
| `PG_CLIENT_PATH` | — | Optional. Directories, separated by `:`, searched first for `pg_dump`/`psql` before the usual install locations and `PATH`. The container image sets it; set it yourself only for clients installed somewhere else. See [PostgreSQL versions](postgresql-versions.md). |
| `TMPDIR` | `/tmp` | Where temporary files go: backups and restores in progress, and uploads. This is the system temp directory, read by the standard library; it can be ephemeral. |

**Application**

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8000` | HTTP port to listen on. |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error`. |
| `DEBUG` | `false` | Extra debug behaviour; leave off in production. |
| `CORS_ORIGINS` | — | Comma-separated allowed origins. Only needed for split-origin development; production is same-origin and needs nothing here. The MCP endpoint also trusts these origins (see [MCP endpoint](mcp.md)). |
| `TRUSTED_PROXIES` | — | Comma-separated addresses or CIDR ranges of the reverse proxies whose `X-Forwarded-For` header is believed. Without it, the client address is the address the connection comes from. Set it whenever Nexorious runs behind a reverse proxy; see [Behind a reverse proxy](deploying.md#behind-a-reverse-proxy). |
| `MCP_ENABLED` | `true` | Serve the MCP endpoint for AI chats and agents at `/api/mcp`. Set `false` to turn it off; see [MCP endpoint](mcp.md). |
| `WORKER_COUNT` | `4` | How many background jobs (syncs, imports, metadata refreshes) run at once. |
| `UPDATE_CHECK_ENABLED` | `true` | Periodically check GitHub for a newer release. When one exists, the sidebar shows an update notice and admins receive a one-time notification per release. The check runs server-side (one request to the GitHub API every 6 hours); set `false` to disable it entirely, which also disables the check performed by the `version` subcommand (one-off skips: `nexorious version --no-check`). |

**Scheduling & retention**

| Variable | Default | Description |
|---|---|---|
| `METADATA_REFRESH_INTERVAL` | `24h` | How often the automatic metadata refresh runs (a Go duration string, e.g. `24h`). |
| `METADATA_REFRESH_WORKERS` | `1` | Concurrency of the dedicated metadata-refresh queue. 1 keeps the nightly refresh to ~half the IGDB rate budget so user-facing IGDB traffic stays responsive; raise to finish faster at the cost of crowding user IGDB requests. |
| `METADATA_REFRESH_MIN_AGE` | `23h` | Go duration; a game is only re-refreshed once its `last_updated` is older than this. Set slightly below `METADATA_REFRESH_INTERVAL` (default 23h vs 24h) so a game refreshed yesterday is reliably eligible today. |
| `STALE_JOB_THRESHOLD` | — | Removed. It is ignored if still set: interrupted Jobs of every kind, syncs included, are now recovered without a time limit. |
| `SYNC_HISTORY_RETENTION_DAYS` | `90` | How long sync-history entries are kept before nightly pruning. |
| `NOTIFY_EVENTS_RETENTION_DAYS` | `90` | How long notification events are kept. |
| `NOTIFY_BLOCKED_DESTINATIONS` | `local` | Which addresses a user's notification channel may not send to. `local` blocks the server's own machine (loopback) and link-local addresses, which include cloud metadata endpoints. `private` also blocks private network ranges (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `100.64.0.0/10`, `198.18.0.0/15`, `fc00::/7`, `fec0::/10`). `none` blocks nothing. Any other value stops the server at startup. See [Monitoring and operations](monitoring.md) for how to choose. |
| `RATE_LIMITER_BACKEND` | `local` | `local` for a single instance, or `postgres` to share rate-limit state across multiple instances. |

**Epic Games Store**

| Variable | Default | Description |
|---|---|---|
| `LEGENDARY_WORK_DIR` | — | Writable directory where Epic sign-ins and syncs keep Legendary's files while they run (each operation removes its own when it finishes). **Epic sync is disabled while this is unset** (see [Epic Games Store sync](storefront-sync.md#epic-games-store-sync)). |

**Observability**

| Variable | Default | Description |
|---|---|---|
| `OTEL_SERVICE_NAME` | `nexorious` | The `service.name` attached to exported metrics. Set a distinct name per environment (e.g. `nexorious-staging`) if you scrape several instances into one Prometheus. |
| `OTEL_METRICS_ENABLED` | `true` | Expose Prometheus metrics at `/metrics`. Set `false` to remove the endpoint entirely. |
| `PPROF_ENABLED` | `false` | Start a loopback-only profiling listener for on-demand heap/goroutine/CPU profiles. Off by default; see [Monitoring and operations](monitoring.md). |
| `PPROF_ADDR` | `127.0.0.1:6060` | Bind address for the pprof listener when enabled. Keep it on loopback — it is unauthenticated and must never be reachable from outside the host/pod. |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | — | Set to an OTLP/HTTP collector endpoint (e.g. `http://collector:4318`) to enable trace export. Unset = tracing off entirely, with no overhead. Only this generic variable enables tracing (the signal-specific `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` alone does not). Sampling and batching follow the standard OTel env vars (`OTEL_TRACES_SAMPLER`, `OTEL_TRACES_SAMPLER_ARG`, `OTEL_BSP_*`). |

The defaults are fine for most deployments — a typical setup only sets the database connection, `DB_ENCRYPTION_KEY`, the two IGDB variables, and possibly `STORAGE_PATH`/`BACKUP_PATH` and `SESSION_COOKIE_SECURE`.
