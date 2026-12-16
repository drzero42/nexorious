# Nexorious Admin Guide

This guide is for whoever runs a Nexorious server — installing it, configuring it, looking after its data, and keeping it healthy. For using the app day to day (adding games, syncing, tracking progress), see the [User Guide](user-guide.md).

Administration in Nexorious comes in two parts: an **admin section** in the web app, available to any account with the admin role, and a set of **command-line tools** for the host itself. Both are covered below.

> Nexorious is under active development and not yet ready for production use. Treat any data you put in as replaceable for now, and read [Upgrades and versioning](#upgrades-and-versioning) before relying on it.

## Deploying Nexorious

Nexorious is a single binary with the web interface built in, run alongside a PostgreSQL database. Whichever way you deploy it, the server needs a database it can reach and the [configuration](#configuration) below, and it serves HTTP on port 8000 by default. The schema is brought up to date by a migration step that's separate from the running server — some deployments run it for you (the Helm chart does, by default), and otherwise you run it once yourself; see [First run](#first-run).

Check [PostgreSQL versions](#postgresql-versions) first, then pick the option that fits your environment.

### PostgreSQL versions

Two separate things decide whether a PostgreSQL server works with Nexorious: whether Nexorious runs on it, and whether your deployment can back it up and restore it.

**Which servers Nexorious runs on.** PostgreSQL 15 or newer, on every deployment. Nexorious does not start on PostgreSQL 14 or older.

On an older server Nexorious creates nothing in the database, with or without `serve --migrate`. The server shows a **PostgreSQL Version Not Supported** page naming the server's version, and `/health` reports the status `db_version_unsupported`. `nexorious migrate` exits with an error naming the version, which on Helm keeps the pod in its init phase (see [When a restore did not finish](#when-a-restore-did-not-finish) for where to look). `nexorious migrate status` prints `state=db_version_unsupported` and the version, and changes nothing. Upgrade the database server to PostgreSQL 15 or newer; a running server notices within seconds, without a restart, and then offers the migration page. A server started with `serve --migrate` does not migrate at that point: run the migrations from the page, or restart it.

A database that an earlier Nexorious release tried to migrate on PostgreSQL 14 or older may be left with its first migration recorded as applied although none of its tables exist. Upgrade the server first, then drop and recreate the database; see [A database left with false migration entries](#a-database-left-with-false-migration-entries).

**Which servers each deployment can back up and restore.** [Backup and restore](#backups-and-restore) run `pg_dump` and `psql`, and Nexorious only ever uses the ones of the database server's own major version: a newer `pg_dump` may write a backup the server can't load, and an older one refuses to dump a newer server. Nexorious reads the server's version before every backup and restore, so a server upgraded while Nexorious runs is matched again. Which client versions are available depends on the deployment:

| Deployment | Runs on | Backup and restore work on |
|---|---|---|
| Container image (Docker Compose, Helm with the bundled database or CloudNativePG, or any container runtime against an external database) | 15 and newer | 17, 18 and 19: the clients the image's Alpine release packages. The list changes when the image moves to a new Alpine release. On 15 or 16 Nexorious runs, but backup and restore fail. |
| NixOS module / Nix package | 15 and newer | The version the package is built with: 19 by default, or the one you choose (see [NixOS](#nixos)). The module matches it to its own server. |
| Native packages (`.deb`/`.rpm`) | 15 and newer | Any server whose matching client you install. |
| Single binary | 15 and newer | Any server whose matching client you install. |

The databases the Docker Compose file, the Helm chart (bundled or CloudNativePG) and the NixOS module bring along start on PostgreSQL 19 on a new install. An existing database stays on its version; see **Who upgrades the database** below.

**Either list can change with any release.** A release can raise the minimum version Nexorious runs on, and the container image stops shipping the client of an older version when it moves to a new Alpine release. The release notes say when either list changes; the app gives no warning in advance. What you see when it happens, and what to do: [Upgrades and versioning](#upgrades-and-versioning).

**Who upgrades the database.** The major version of your database is yours to change: a Nexorious release never upgrades it. An existing database stays on its version until you upgrade it, also when a release moves the version a bundled database starts with on a new install.

| Deployment | Who upgrades PostgreSQL to a new major version |
|---|---|
| Docker Compose (the bundled `db` service) | You |
| Helm, bundled StatefulSet | You |
| Helm, CloudNativePG | You, by setting `cnpg.imageName` to an image of a newer major version on the same Debian release; the CloudNativePG operator then upgrades the database. A chart upgrade keeps the image your cluster runs on; with Argo CD or `helm template`, set `cnpg.imageName` yourself (see [the chart README](../deploy/helm/README.md#the-postgresql-image)). |
| NixOS module | You, by setting `services.postgresql.package` |
| External database, native packages, single binary | You |

How: [Upgrading PostgreSQL to a new major version](#upgrading-postgresql-to-a-new-major-version).

Without a client of the server's major version, backup and restore fail, and with them the safety backup a restore takes first. A manual backup or restore answers with an error naming the server's version, the client it needs and the clients found; a scheduled backup fails with a notification, once for each missed scheduled time; and admins see a warning banner in the app until it's fixed. To get back to a working state, install the matching client, or move the server to a version your deployment ships a client for. A database upgraded to a newer major version can't be moved back to an older one.

**Client tools on native-package and single-binary installs.** Install the PostgreSQL client package of your server's major version: `postgresql-client-NN` on Debian/Ubuntu (from the distribution or the [PostgreSQL apt repository](https://wiki.postgresql.org/wiki/Apt)), `postgresqlNN` on RHEL/Fedora/Rocky. Nexorious looks for `pg_dump` and `psql` in these places, in order, and uses the first pair of each major version it finds:

1. the directories in `PG_CLIENT_PATH`, separated by `:` like `PATH`; optional, for clients installed somewhere else,
2. the usual install locations: `/usr/libexec/postgresqlNN` (Alpine), `/usr/lib/postgresql/NN/bin` (Debian/Ubuntu), `/usr/pgsql-NN/bin` (the PostgreSQL project's rpms),
3. `PATH`.

A directory counts only when it holds both `pg_dump` and `psql` of the same major version. The startup log lists the clients found and whether one matches the server. When none matches, Nexorious looks again (at most once a minute), so a client installed while it runs is picked up without a restart.

A restore also needs a `psql` with the `\restrict` command, which keeps commands hidden in a backup file from running (see [Backups and restore](#backups-and-restore)): PostgreSQL 18 or newer, or 17.6, 16.10 or 15.14 or later in their major versions. A matching client older than that counts as missing.

**Backups made by a newer `pg_dump`.** A backup records the `pg_dump` that wrote it. PostgreSQL does not promise that a backup made by a newer major version than the server loads into it, but it often does, so Nexorious tries. If the load fails, nothing is lost: a restore runs as one transaction, and Nexorious then rolls back to the pre-restore backup, or leaves the database empty for a restore during setup. The error names both versions: restore that backup into a server of the backup's major version or newer. Backups an earlier Nexorious container image took from a PostgreSQL 16 or 17 server were written by `pg_dump` 18: restoring one into the server it came from may fail, while restoring it into a PostgreSQL 18 or newer server works. On a 17 server, take a fresh backup after upgrading Nexorious. The container image can no longer back up a 16 server, so upgrade it to PostgreSQL 17 or newer.

**What CI tests.** The test suite runs against one PostgreSQL version: the newest client the container image ships, PostgreSQL 19 today.

### Docker Compose

The quickest route to a production-like setup uses the published container image and a database, wired together:

```bash
cd deploy/docker
cp .env.example .env   # fill in DB_ENCRYPTION_KEY, IGDB_CLIENT_ID, IGDB_CLIENT_SECRET, POSTGRES_PASSWORD
docker compose up -d
```

On the first launch the app serves the migration page until you apply the schema (see [First run](#first-run)); you can also run the migration as a one-shot with `docker compose run --rm app migrate`. Before the app starts, a one-shot `db-role` service makes the app's own non-superuser database role (see [Database role](#database-role)). The compose file provisions a `nexorious_storage` volume at `/app/storage` (with backups under `/app/storage/backups`), so uploads and backups survive a `docker compose down` and recreate; only `docker compose down -v` removes it.

### Native packages (Debian/Ubuntu, RHEL/Fedora/Rocky)

For Debian/Ubuntu and RHEL/Fedora/Rocky hosts there are native `.deb` and `.rpm` packages on each [GitHub Release](https://github.com/drzero42/nexorious/releases), for `amd64` and `arm64`. They install the binary, a systemd service, a dedicated `nexorious` user, and a managed config file — no hand-wiring.

```bash
# Pick the file matching your distro and architecture from the Release, then:
# Verify it against the release checksums (optional but recommended):
sha256sum -c sha256sums.txt --ignore-missing

# Debian / Ubuntu:
sudo apt install ./nexorious_X.Y.Z_amd64.deb

# RHEL / Fedora / Rocky:
sudo dnf install ./nexorious-X.Y.Z.x86_64.rpm
```

Each release's packages are built and install-checked on Debian 13 and Rocky Linux 10. That is what is tested, not a list of supported distributions.

The package depends on some PostgreSQL client tools (`postgresql-client` on Debian/Ubuntu, any `postgresqlNN` on RHEL-family), which your package manager pulls in automatically. Backup and restore need the client of your database server's major version, so install that one if it isn't the one pulled in; see [PostgreSQL versions](#postgresql-versions). It installs config to `/etc/nexorious/nexorious.env`, presets `STORAGE_PATH`/`BACKUP_PATH` to `/var/lib/nexorious`, and **auto-generates `DB_ENCRYPTION_KEY` on first install**.

After installing, set your database connection and start the service:

```bash
sudo nano /etc/nexorious/nexorious.env   # set DATABASE_URL
sudo systemctl enable --now nexorious
```

The service is not started automatically on install — it idles on the "database unavailable" page until `DATABASE_URL` is set, so you enable it once you've configured it (see [First run](#first-run)). Logs go to the journal: `journalctl -u nexorious -f`.

### Kubernetes / Helm

A Helm chart is published to `oci://ghcr.io/drzero42/charts` and built on the [bjw-s common library](https://bjw-s-labs.github.io/helm-charts/):

```bash
helm install nexorious oci://ghcr.io/drzero42/charts/nexorious \
  --set nexorious.igdbClientId=YOUR_CLIENT_ID \
  --set nexorious.igdbClientSecret=YOUR_CLIENT_SECRET \
  --set nexorious.postgresql.password="$(openssl rand -hex 16)"
```

**Choosing the database.** By default the chart runs PostgreSQL itself as a single StatefulSet. That's fine for trying Nexorious out, but for anything you care about, use the chart's [CloudNativePG](https://cloudnative-pg.io/) option instead: set `cnpg.enabled` and turn off the bundled PostgreSQL, and the chart creates a CloudNativePG `Cluster` and connects Nexorious to it. CloudNativePG handles major-version upgrades, failover and its own backups with point-in-time recovery, which the bundled StatefulSet leaves to you. It needs the CloudNativePG operator and its CRDs installed in the cluster first. The chart README's [CloudNativePG section](../deploy/helm/README.md#cloudnativepg-recommended) has the values; to move an existing install over, see [Switching to CloudNativePG](#switching-to-cloudnativepg) below. You can also point the chart at a database you run yourself, including a CloudNativePG cluster you created ([Bring your own PostgreSQL](../deploy/helm/README.md#bring-your-own-postgresql-eg-cloudnativepg)).

With the bundled PostgreSQL, a `db-role` initContainer first makes the app's own non-superuser database role (see [Database role](#database-role)). By default the chart also adds a `migrate` initContainer that runs `nexorious migrate` before the main container serves traffic, so pending migrations are applied automatically on every deploy, after a [pre-migration backup](#the-pre-migration-backup) onto the storage volume — there's no manual migration step. See `deploy/helm/values.yaml` in the repository for the full set of chart values (including how to adjust or disable that initContainer).

#### Switching to CloudNativePG

Switching an existing install from the bundled PostgreSQL to CloudNativePG starts a new, empty database, so you move your data with a backup and a restore.

Before you start:

- Install the [CloudNativePG operator](https://cloudnative-pg.io/documentation/current/installation_upgrade/) in the cluster.
- Pick a quiet moment. Changes made after the backup in step 1 are lost.
- Log `nexctl` in as an admin (`nexctl account login`).
- Keep `nexorious.dbEncryptionKey` (or `dbEncryptionKeyFrom`) exactly as it is. The stored sync credentials in the backup are encrypted with it.

1. **Take a backup.**

   ```bash
   nexctl backup create
   ```

   It's saved on the Nexorious storage volume, which the switch leaves alone. To keep a copy off the cluster as well, run `nexctl backup download <id>` with the id it printed.

2. **Switch the chart to CloudNativePG.** Add these values and run `helm upgrade`:

   ```yaml
   cnpg:
     enabled: true
   controllers:
     postgresql:
       enabled: false
   service:
     postgresql:
       enabled: false
   persistence:
     postgresql-data:
       enabled: false
   ```

   **This deletes the bundled database and its volume.** Nexorious starts on the new, empty CloudNativePG database and shows the setup screen. The pod waits until CloudNativePG has created the database, which can take a minute or two.

3. **Restore the backup.** List the backups on the storage volume, then restore the one from step 1:

   ```bash
   nexctl setup backups --url https://nexorious.example.com
   nexctl setup restore <filename> --url https://nexorious.example.com
   ```

   The filename is the backup id plus `.tar.gz`. You can also restore from the setup screen in the browser. When the restore is done, log in with your usual account.

If something goes wrong, you still have the backup on the storage volume (and the copy you downloaded): `nexctl setup restore --file <path>` uploads one.

> **Tip: keep the old database until the switch has worked.** Before step 2, run `helm upgrade` once with `persistence.postgresql-data.retain: true` added to your values. Helm then leaves the old database volume in place when step 2 turns it off. Once you're happy with the new database, delete it: `kubectl get pvc` shows it as the volume whose name ends in `-postgresql-data` (`nexorious-postgresql-data` for a release named `nexorious`), and `kubectl delete pvc <name>` removes it.

### NixOS

The Nix flake exposes a package, an overlay, and a NixOS module. Two input URLs are available:

```nix
# Latest stable release — updates with `nix flake update`
inputs.nexorious.url = "github:drzero42/nexorious/release";

# Bleeding edge (tracks main)
inputs.nexorious.url = "github:drzero42/nexorious";
```

A minimal configuration:

```nix
{
  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";
  inputs.nexorious.url = "github:drzero42/nexorious/release";

  outputs = { nixpkgs, nexorious, ... }: {
    nixosConfigurations.myhost = nixpkgs.lib.nixosSystem {
      system = "x86_64-linux";
      modules = [
        nexorious.nixosModules.default
        ({ pkgs, ... }: {
          nixpkgs.overlays = [ nexorious.overlays.default ];

          services.nexorious = {
            enable = true;
            environmentFile = "/run/secrets/nexorious.env";
          };
        })
      ];
    };
  };
}
```

The environment file holds the secrets:

```bash
DB_ENCRYPTION_KEY=...   # generate: openssl rand -base64 32
IGDB_CLIENT_ID=...
IGDB_CLIENT_SECRET=...
```

The main module options:

| Option | Default | Description |
|---|---|---|
| `services.nexorious.enable` | `false` | Enable the service. |
| `services.nexorious.port` | `8000` | TCP port to listen on. |
| `services.nexorious.database.createLocally` | `true` | Manage a local PostgreSQL instance automatically. |
| `services.nexorious.database.name` | `"nexorious"` | Database name (when `createLocally = true`). |
| `services.nexorious.storagePath` | `/var/lib/nexorious` | Path for uploads and backups. |
| `services.nexorious.environmentFile` | — | Path to the environment file with secrets. |
| `services.nexorious.database.clientPackage` | the local server's package, or `pkgs.postgresql_19` | PostgreSQL package whose `pg_dump`/`psql` back up and restore; it must match the server's major version. |

With `database.createLocally = true` (the default) PostgreSQL is set up for you and you don't need `DATABASE_URL`. To use an external database, set `database.createLocally = false` and put `DATABASE_URL=postgresql://…` in the environment file.

The local server runs PostgreSQL 19 unless you set `services.postgresql.package`, and backup and restore use the client of that same package. The default needs a nixpkgs with `postgresql_19` (NixOS 26.11 or newer); on an older one, `nixos-rebuild` fails at evaluation until you set `services.postgresql.package`, and with an external database `database.clientPackage`.

When the module's default moves to a new major version and the machine has a cluster of an older one but none for the new default, PostgreSQL does not start: the module refuses it rather than create a new, empty database, and the data is untouched. The PostgreSQL log (`journalctl -u postgresql`) names the cluster it found. Set `services.postgresql.package` to that cluster's version (e.g. `pkgs.postgresql_18`) to keep running on it, or upgrade it (see [On NixOS](#on-nixos) under upgrading PostgreSQL). The module checks only while it chooses the server: once you set the option, or point `services.postgresql.dataDir` somewhere else, it leaves PostgreSQL alone.

With an external database, set `database.clientPackage` to its version, e.g. `pkgs.postgresql_17`; without it, backup and restore use the 19 client and fail on another server. The package on its own ships the 19 client; `nexorious.override { postgresqlClient = pkgs.postgresql_18; }` builds it with another.

### Single binary

On Debian/Ubuntu or RHEL/Fedora/Rocky, prefer the [native packages](#native-packages-debianubuntu-rhelfedorarocky) above — they wire up the service, user, and config for you. For other distributions, or just to try it out, you can build and run the binary directly next to a PostgreSQL instance. Build it (`make`), set at least the [database connection and `DB_ENCRYPTION_KEY`](#configuration), and start it:

```bash
export DATABASE_URL="postgres://user:password@host:5432/nexorious"
export DB_ENCRYPTION_KEY="$(openssl rand -base64 32)"
./nexorious serve
```

On the first start it detects the pending schema and serves the migration page instead of the app; apply the migrations from there, run `./nexorious migrate` first, or start with `./nexorious serve --migrate` to do both in one go (see [First run](#first-run)). After that it serves on `PORT` (default 8000). Building from source is covered in the [Development Guide](../DEV.md).

Note that the in-app backup and restore feature shells out to `pg_dump` and `psql`, so install the PostgreSQL client tools of your database server's major version on the host if you want it; see [PostgreSQL versions](#postgresql-versions).

### Behind a reverse proxy

Nexorious limits failed sign-ins: 20 per client address and 50 per username within 15 minutes. Once either is reached, every sign-in for that address or username is refused until the 15 minutes have passed, a correct password included. Nothing needs an admin to clear it, and a restart does not clear it either. Each new session records the same address.

Behind a reverse proxy, every connection comes from the proxy. Nexorious takes the real client address from the proxy's `X-Forwarded-For` header, but only when the proxy is listed in `TRUSTED_PROXIES`. Anyone can send that header, so it is ignored from everyone else. **If you run Nexorious behind a proxy, list it.** Otherwise all your users share the proxy's address, and 20 mistyped passwords between them lock everyone out for 15 minutes. The server logs a warning naming `TRUSTED_PROXIES` the first time a request forwards a client address from a proxy that is not listed.

What to list:

- **A proxy on the same machine** (nginx, Caddy, Traefik): `TRUSTED_PROXIES=127.0.0.1,::1`. On NixOS: `services.nexorious.trustedProxies = [ "127.0.0.1" "::1" ];`.
- **A proxy container on the same Docker network**: that network's subnet, e.g. `TRUSTED_PROXIES=172.18.0.0/16` (`docker network inspect` shows it).
- **Kubernetes**: your ingress controller's pod network, e.g. `TRUSTED_PROXIES=10.42.0.0/16`, under `controllers.nexorious.containers.main.env` in your Helm values.

The proxy must add the client to `X-Forwarded-For`. Caddy and Traefik do by default. In nginx, set `proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;`.

### Installing it as an app on phones

Users can install Nexorious on their phones from the browser, as an app that opens full screen. Browsers offer this only over HTTPS (or on `localhost`): a server reached over plain HTTP won't offer to install it. Nothing else needs setting up.

## Configuration

Nexorious is configured entirely through environment variables. Two things are genuinely required — a database connection and an encryption key — and IGDB credentials are required in practice. Everything else has a sensible default, so a minimal configuration is short.

### The essentials

- **Database connection.** Either set `DATABASE_URL` to a full `postgres://…` URL, or set the individual `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, and `DB_NAME` parts. If `DATABASE_URL` is present it wins; otherwise the parts are assembled into one. Connect directly to PostgreSQL, or through a connection pooler in session mode: a migration run holds a lock that lives as long as its database session, which a pooler in transaction or statement mode does not keep.
- **`DB_ENCRYPTION_KEY`** (required) — a random secret used to encrypt sensitive data at rest, above all users' stored sync credentials. Generate one with `openssl rand -base64 32`. **Keep it safe and unchanged:** if you lose it or change it, the data encrypted under it (sync tokens) can no longer be decrypted, and affected users have to reconnect their sync accounts.
- **`IGDB_CLIENT_ID` / `IGDB_CLIENT_SECRET`** — credentials for IGDB, which powers search, cover art, and all metadata enrichment. The server runs without them, but search, adding games by search, and importing a library from any source won't work until they're set. See [Setting up IGDB credentials](#setting-up-igdb-credentials).
- **`SESSION_COOKIE_SECURE`** — `true` by default, which tells browsers to send the login cookie only over HTTPS. With it on, logging in over plain HTTP on anything other than `localhost` silently fails; set it to `false` only when you deliberately serve over plain HTTP (a trusted LAN, say), and keep it `true` behind HTTPS.
- **Where config lives.** With the `.deb`/`.rpm` packages, configuration is the env file at `/etc/nexorious/nexorious.env` (read by the systemd service); the package presets `STORAGE_PATH` and `BACKUP_PATH` to `/var/lib/nexorious` and generates `DB_ENCRYPTION_KEY` for you on first install — never change that generated key afterwards. With Docker, Helm, or the raw binary, you supply the same variables your usual way.

### Full reference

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
| `SKIP_PRE_MIGRATION_BACKUP` | — | Unset. Only the exact value `true` makes migration runs skip the [pre-migration backup](#the-pre-migration-backup); any other value takes it. Leave it unset: see [When the pre-migration backup fails](#when-the-pre-migration-backup-fails). |
| `PG_CLIENT_PATH` | — | Optional. Directories, separated by `:`, searched first for `pg_dump`/`psql` before the usual install locations and `PATH`. The container image sets it; set it yourself only for clients installed somewhere else. See [PostgreSQL versions](#postgresql-versions). |
| `TMPDIR` | `/tmp` | Where temporary files go: backups and restores in progress, and uploads. This is the system temp directory, read by the standard library; it can be ephemeral. |

**Application**

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8000` | HTTP port to listen on. |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error`. |
| `DEBUG` | `false` | Extra debug behaviour; leave off in production. |
| `CORS_ORIGINS` | — | Comma-separated allowed origins. Only needed for split-origin development; production is same-origin and needs nothing here. The MCP endpoint also trusts these origins (see [MCP endpoint](#mcp-endpoint-for-ai-agents)). |
| `TRUSTED_PROXIES` | — | Comma-separated addresses or CIDR ranges of the reverse proxies whose `X-Forwarded-For` header is believed. Without it, the client address is the address the connection comes from. Set it whenever Nexorious runs behind a reverse proxy; see [Behind a reverse proxy](#behind-a-reverse-proxy). |
| `MCP_ENABLED` | `true` | Serve the MCP endpoint for AI chats and agents at `/api/mcp`. Set `false` to turn it off; see [MCP endpoint](#mcp-endpoint-for-ai-agents). |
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
| `NOTIFY_BLOCKED_DESTINATIONS` | `local` | Which addresses a user's notification channel may not send to. `local` blocks the server's own machine (loopback) and link-local addresses, which include cloud metadata endpoints. `private` also blocks private network ranges (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `100.64.0.0/10`, `198.18.0.0/15`, `fc00::/7`, `fec0::/10`). `none` blocks nothing. Any other value stops the server at startup. See [Monitoring and operations](#monitoring-and-operations) for how to choose. |
| `RATE_LIMITER_BACKEND` | `local` | `local` for a single instance, or `postgres` to share rate-limit state across multiple instances. |

**Epic Games Store**

| Variable | Default | Description |
|---|---|---|
| `LEGENDARY_WORK_DIR` | — | Writable directory where Epic sign-ins and syncs keep Legendary's files while they run (each operation removes its own when it finishes). **Epic sync is disabled while this is unset** (see [Epic Games Store sync](#epic-games-store-sync)). |

**Observability**

| Variable | Default | Description |
|---|---|---|
| `OTEL_SERVICE_NAME` | `nexorious` | The `service.name` attached to exported metrics. Set a distinct name per environment (e.g. `nexorious-staging`) if you scrape several instances into one Prometheus. |
| `OTEL_METRICS_ENABLED` | `true` | Expose Prometheus metrics at `/metrics`. Set `false` to remove the endpoint entirely. |
| `PPROF_ENABLED` | `false` | Start a loopback-only profiling listener for on-demand heap/goroutine/CPU profiles. Off by default; see [Monitoring and operations](#monitoring-and-operations). |
| `PPROF_ADDR` | `127.0.0.1:6060` | Bind address for the pprof listener when enabled. Keep it on loopback — it is unauthenticated and must never be reachable from outside the host/pod. |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | — | Set to an OTLP/HTTP collector endpoint (e.g. `http://collector:4318`) to enable trace export. Unset = tracing off entirely, with no overhead. Only this generic variable enables tracing (the signal-specific `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` alone does not). Sampling and batching follow the standard OTel env vars (`OTEL_TRACES_SAMPLER`, `OTEL_TRACES_SAMPLER_ARG`, `OTEL_BSP_*`). |

The defaults are fine for most deployments — a typical setup only sets the database connection, `DB_ENCRYPTION_KEY`, the two IGDB variables, and possibly `STORAGE_PATH`/`BACKUP_PATH` and `SESSION_COOKIE_SECURE`.

## First run

1. **Apply migrations.** The database schema is created and updated by migrations. By default the running server (`serve`) never applies them itself — it's a separate step — but how that step happens depends on how you deploy:
   - **Helm** runs it for you: the chart's `migrate` initContainer applies anything pending before the server starts, so there's nothing manual to do (see [Kubernetes / Helm](#kubernetes--helm)).
   - **Single-binary or single-container setups** can opt in with `nexorious serve --migrate`: one command that applies anything pending and then serves, with no extra orchestration. It waits up to 30 seconds for the database to become reachable, and if migrations fail the server refuses to start rather than run against a broken schema. With no pending migrations it's a no-op, so the flag is safe to leave on permanently.
   - **Otherwise**, you run it yourself — either from the command line with `nexorious migrate` (and `nexorious migrate status` to preview what's pending), or through the web UI: when the server comes up against a schema that's behind, it holds back the normal interface and serves a migration page at `/migrate`, where you click to run them and watch live progress.

   Until the schema is up to date, the server gates every route other than the migration page.

   For a package install you'll have set `DATABASE_URL` and run `systemctl enable --now nexorious` (see [Native packages](#native-packages-debianubuntu-rhelfedorarocky)); from there migrations work the same as any other deployment — `nexorious migrate` on the host, or the `/migrate` page the running service serves.

2. **Create the first admin.** With no users yet, opening the site prompts you to create the first account, which is automatically an admin. You can also create it with `nexctl setup admin` — handy for scripted or headless installs. `nexctl` ships inside the container image, so you can run it via `kubectl exec`/`docker exec` on a fresh instance.

3. **Configure IGDB.** Set `IGDB_CLIENT_ID` and `IGDB_CLIENT_SECRET` as part of your configuration, ideally before the first start — see [Setting up IGDB credentials](#setting-up-igdb-credentials) for how to obtain them. The app shows a banner while IGDB is unconfigured or its credentials are rejected, so an instance still runs without them; you just can't search or add games until they're set. IGDB is configured through these environment variables, not in the web interface, and they're read at startup — so if you add or change them on an already-running server, restart it to pick up the change.

After that, users sign in and use the app as described in the [User Guide](user-guide.md). Each user connects their own storefront sync accounts — there's nothing server-wide to set up for sync.

## Setting up IGDB credentials

IGDB is the database behind Nexorious's game search, cover art, descriptions, release dates, time-to-beat estimates, and the rest of the metadata. The app talks to it through Twitch's developer platform, so you need a free Twitch account and a registered application. The whole thing takes a few minutes and you only do it once per instance.

1. **Have a Twitch account with two-factor enabled.** Sign up at [twitch.tv](https://twitch.tv) if you don't have one, then turn on two-factor authentication in [Twitch security settings](https://www.twitch.tv/settings/security) — Twitch won't let you into the developer console without it.

2. **Register an application.** Go to the [Twitch Developer Console](https://dev.twitch.tv/console), sign in, and register a new application. Give it any name (for example "Nexorious"), set the OAuth redirect URL to `http://localhost` (it isn't actually used), and pick the "Application Integration" category.

3. **Collect the credentials.** Open the application you just made. Copy its **Client ID**, then generate a **Client Secret** — copy that immediately, because Twitch only shows it once.

4. **Give them to Nexorious.** Set `IGDB_CLIENT_ID` and `IGDB_CLIENT_SECRET` the same way you set the rest of your configuration — in a `.env` file, in your Docker Compose or Helm values, or as plain environment variables — alongside your other settings before you start the server. Treat the secret like any other credential: keep it out of version control, and rotate it in the developer console if it ever leaks.

5. **Check it took.** Once the server is running with the credentials in place, the startup logs won't warn about missing IGDB credentials, the "IGDB not configured" banner is gone, and a search on the Add Game page returns results. If you added the credentials to a server that was already running, restart it first — they're only read at startup. If search still fails or the banner sticks around, re-check the Client ID and regenerate the secret; a rotated or mistyped secret is the usual cause.

## Epic Games Store sync

Most storefront syncs need nothing from you as the operator — each user supplies their own credentials from their profile, and Nexorious talks to the store's API directly. **Epic is the exception:** it works through the `legendary` command-line tool (from the legendary-gl project), so `legendary` has to be available to the server, and you point Nexorious at a writable directory for its temporary files with `LEGENDARY_WORK_DIR`. While `LEGENDARY_WORK_DIR` is unset, Epic sync is disabled and users can't connect an Epic account: the sync pages show Epic as unavailable on this server, and users' scheduled Epic syncs pause until it is set again.

Getting `legendary` in place depends on how you deploy:

- **Official container image** — `legendary` is already bundled in the image, so there's nothing to install. Just set `LEGENDARY_WORK_DIR` to a writable path. The provided `deploy/docker/docker-compose.yml` already does this (it sets `LEGENDARY_WORK_DIR` and mounts a volume for it), so Epic sync works out of the box there.
- **Single binary / from source** — install `legendary` (the legendary-gl package) on the host yourself, so the `legendary` command is on the server's `PATH`, then set `LEGENDARY_WORK_DIR`.
- **Native package (`.deb`/`.rpm`)** — `legendary` is **not** bundled in the packages (it is a pip tool with no distro package). Install it yourself (`pipx install legendary-gl` or `pip install --user legendary-gl`) so `legendary` is on the service's `PATH`, then set `LEGENDARY_WORK_DIR`. Epic sync degrades gracefully — everything else works — while it is absent.

Either way, point `LEGENDARY_WORK_DIR` at a writable directory and restart the server. It doesn't need to persist: the Epic sign-in is stored (encrypted) in the database, and the directory only holds files while a sign-in or sync runs. Steam, PlayStation, GOG, and Humble Bundle sync have no such requirement.

## Amazon Games sync

Amazon Games sync works through the `nile` command-line tool ([imLinguin/nile](https://github.com/imLinguin/nile), the Amazon Games client Heroic uses), version 1.2.0 or newer. It needs no directory or setting: each run uses a temporary directory that is deleted afterwards, and the sign-in is kept encrypted in the database. While `nile` is not on the server's `PATH`, Amazon sync is disabled and users can't connect an Amazon account: the sync pages show Amazon Games as unavailable on this server, and users' scheduled Amazon syncs pause until nile is back. A sign-in in progress is carried by the browser, encrypted with `DB_ENCRYPTION_KEY`, so it finishes on any replica and survives a restart; changing that key during a sign-in means starting it again. Disconnecting Amazon also deregisters that device from the Amazon account when it can.

- **Official container image**: `nile` is bundled, so Amazon sync works out of the box. It carries one fix to nile (`deploy/docker/nile/`): unpatched, nile accepts a failed last page of the library as if it were complete, and a sync would then mark the games on that page as removed.
- **Single binary / from source, or native package (`.deb`/`.rpm`)**: install nile yourself, from its tagged source with the same patch (the command below installs the version the image ships), so `nile` is on the service's `PATH`. nile has no PyPI release, and its prebuilt binaries cannot take the patch. It goes in its own virtual environment (Debian and Ubuntu need the `python3-venv`, `patch` and `curl` packages), linked onto `PATH`. From a checkout of this repository, as root; the chain stops at the first step that fails:

  ```sh
  curl -fsSL -o nile.tar.gz https://github.com/imLinguin/nile/archive/refs/tags/v1.2.0.tar.gz \
    && echo "a06dd595248f0b4bf8fccf2b14a534391c94b810f725b6bbeaca92bc3ac2673d  nile.tar.gz" | sha256sum -c - \
    && tar -xzf nile.tar.gz && rm -rf nile-1.2.0/assets \
    && patch -d nile-1.2.0 -p1 < deploy/docker/nile/library-status.patch \
    && python3 -m venv /opt/nile \
    && /opt/nile/bin/pip install ./nile-1.2.0 \
    && ln -sf /opt/nile/bin/nile /usr/local/bin/nile
  ```
- **Nix**: the package puts nixpkgs' nile on the server's `PATH`, with the same patch, so Amazon sync works out of the box.

## MCP endpoint for AI agents

The server serves the [Model Context Protocol](https://modelcontextprotocol.io) at `/api/mcp`, so users can connect AI chats and agents to their collection. The [User Guide](user-guide.md#connecting-ai-chats-and-agents) covers the client side: connection settings, key scopes, and what agents can and can't do.

- **Authentication.** Requests must carry a user's API key as `Authorization: Bearer <key>`. The login cookie is never accepted here. A read-scoped key is only offered the read tools; any change needs a write-scoped key.
- **Turning it off.** Set `MCP_ENABLED=false` (Helm: under `controllers.nexorious.containers.main.env` in your values; NixOS: `services.nexorious.mcp.enable = false`). The route is then not registered at all, and the server sends no MCP-specific reply: a `POST /api/mcp` gets a generic `405` and a `GET` gets `404`. `nexctl mcp serve` reports either one as "this server has no MCP endpoint (disabled via MCP_ENABLED=false, or the server is too old)".
- **Browser origins.** Browser-based clients send an `Origin` header. The server accepts the request only if that origin's host matches the request's `Host`, or the origin is listed in `CORS_ORIGINS`; anything else gets `403`. Desktop and command-line clients send no `Origin` and aren't affected.
- **Reverse proxies.** The endpoint is plain, stateless request/response JSON (no long-lived streams), so a proxy needs no special timeouts or buffering settings. It must pass the original `Host` header through (in nginx, `proxy_set_header Host $host;`). A proxy that rewrites `Host` makes the origin check fail for browser-based clients, unless their origin is in `CORS_ORIGINS`.

## Why sync and import take a while

Syncs and imports are paced deliberately, so a first run over a large library isn't instant. Every game brought in is looked up in IGDB for its metadata, and both IGDB and the storefront APIs cap how many requests they accept per second. Nexorious throttles its outbound calls to stay within those published limits — exceeding them risks HTTP 429s and temporary blocks that would only slow things down further. This is expected behaviour, not a misconfiguration, and it's the answer when a user asks why a large sync is taking a while.

The defaults already match the providers' limits, so there's normally nothing to change. The rates and burst allowances are tunable if you have a reason — see `IGDB_REQUESTS_PER_SECOND`, `IGDB_BURST_CAPACITY`, `STEAM_REQUESTS_PER_SECOND`, and `STEAM_BURST_CAPACITY` in the [configuration reference](#full-reference). Lower them only if asked to; raising them past what a provider allows is counterproductive.

## The admin section

Accounts with the admin role get an extra section in the sidebar. It's where you manage users and look after the instance.

### Admin dashboard

A summary view: how many users and admins exist, the total number of games across the instance, and shortcuts to create or manage users.

### User management

Under **User Management** you can:

- **Create users** with a username and password, optionally granting them the admin role.
- **Edit a user** — change their username, toggle the admin role, or activate/deactivate the account. Deactivating blocks sign-in without deleting anything. You can't deactivate or remove your own account this way, so an instance can't lock itself out.
- **Reset a password** for a user who's locked out. It signs the user out everywhere. Their API keys keep working unless you tick **Also revoke all of this user's API keys**: tick it when someone else may have had access to the account, since anyone who got into it could have created a key.
- **Delete a user**, which also removes their games and data. Because that's destructive, it tells you how much will be removed and asks you to type the username to confirm.

The admin role is what unlocks this section, backups, the activity feed, maintenance, and the database reset — so grant it sparingly.

### Backups and restore

Under **Backup / Restore** you manage the instance's data backups.

- **Schedule** — back up manually only, or daily, or weekly, at a time (and, for weekly, a day) you choose.
- **Retention** — keep either the most recent *N* backups or everything newer than a set age; older ones are pruned automatically. Pre-migration and pre-restore backups are left out: retention neither deletes them nor counts them against your own. Nexorious keeps the 3 most recent of each of those two kinds, whatever their age, and deletes older ones of the same kind each time it takes a new one, with or without a schedule. A restore never deletes the backup it is restoring, even when that is an older pre-restore backup.
- **Manual backup** — create one immediately with a single button.
- **The backups list** — each backup shows its type (scheduled, manual, or one of the automatic ones: pre-restore, and [pre-migration](#the-pre-migration-backup)), when it was made, and its size. You can **download** any backup to keep off-server, **delete** ones you don't need, and **upload** a backup file from elsewhere.
- **Restore** — restoring replaces the instance's current data with the backup's, so it's guarded by a confirmation and automatically takes a fresh "pre-restore" backup first, giving you a way back if a restore wasn't what you wanted. See [What a restore does](#what-a-restore-does).

Backups and restores are produced by the standard PostgreSQL client tools — `pg_dump` writes each backup and `psql` applies a restore — and Nexorious uses the ones of your database server's major version. The container image ships several versions, the Nix package one, and on native-package and single-binary installs you install the one matching your server. Which server versions each deployment can back up, where Nexorious looks for the tools, and what happens without them: [PostgreSQL versions](#postgresql-versions).

A backup holds your data, not the background work that was queued when it was taken: queued and running background jobs are left out. Notifications that were still waiting to be sent at that moment are therefore not sent after the backup is restored.

Neither tool may run forever, but the limit grows with your data: `pg_dump` gets 5 minutes plus 2 seconds for every MiB the database takes up, and a restore's `psql` gets 5 minutes plus 2 seconds for every MiB of the backup's `database.sql`. A run that goes over is stopped, and the backup or restore fails with "timed out". A restore on a running instance starts with a pre-restore backup, so a dump that times out there stops the restore before anything has changed.

A restore loads the backup's `database.sql` with `psql` in restricted mode, so psql commands in a backup file (such as `\!`, which runs a shell command) are refused and abort the restore; a backup can only change the database. This needs a `psql` with the `\restrict` command (the minimum versions are in [PostgreSQL versions](#postgresql-versions)); without one the restore is refused before anything changes. Backup files made by earlier Nexorious versions still restore. A restore runs as one transaction: if any statement in the backup fails, nothing from it is kept, and Nexorious then rolls back to the pre-restore backup when one was taken.

The SQL in a backup still runs as Nexorious's database role, so **the role in `DATABASE_URL` must not be a PostgreSQL superuser**. See [Database role](#database-role).

Keeping backups somewhere off the server, especially before upgrades, is the safest habit while the project is still moving quickly. `nexctl backup create --download` takes a backup and downloads it in one step; `--out PATH` picks the file, and `--out -` writes the archive to stdout.

#### What a restore does

A restore first checks what it can without changing anything: that the backup file is intact (its checksums match), that it was made by a version this server can restore, that the PostgreSQL client tools of the server's major version are there (see [PostgreSQL versions](#postgresql-versions)), and that the database role may create the schema `nexorious_restore`, where the restore records its progress. If any of that fails, the restore is refused and nothing changes.

Otherwise it goes on, in this order:

1. The server goes into maintenance mode. Requests other than `/health` and the backup pages answer "restore in progress", and backups, backup deletions, retention clean-ups and changes to the backup schedule are refused until the restore is over.
2. All background work stops at once, without waiting for it to finish. If it has not stopped within 30 seconds, the restore gives up with nothing restored.
3. The pre-restore backup is taken (not for a restore from the setup screen of a fresh install, where there is nothing to keep). If it fails, nothing is restored.
4. The database is replaced with the backup's. If loading the backup fails, the pre-restore backup is loaded back. A failed restore from the setup screen leaves an empty database, back at the setup screen.
5. The restored database is migrated if it is older than the server.
6. The server answers the request and then **restarts itself**, however the restore ended, success or failure. It keeps its process id, so Docker, Kubernetes and systemd see no exit; it is unreachable for a few seconds while it starts again. If the restart itself fails, the process exits and relies on your supervisor to start it again: the Compose file sets `restart: unless-stopped` for this.

**Work that was running or waiting is cancelled, not resumed**, whether the restore succeeded, failed or was rolled back. After the restart no Job is active: every Job that was pending or running is shown as failed with "interrupted by a restore". In practice:

- an import has to be uploaded again, including one that was waiting for you to review matches;
- an export has to be started again;
- an interrupted sync is picked up by the next sync, which also raises again any games that were waiting for review.

The restored database has its own sessions, so you usually have to log in again.

The admin page, the setup screen and `nexctl backup restore` / `nexctl setup restore` wait for the server to come back before they report the result. The browser then moves on to the login page (or the setup screen, after a failed restore from it) and shows the result there. They keep waiting as long as the server reports a restore still in progress, even when a proxy has given up on the request, and give up two minutes after it stops doing so. Then check the server logs.

Do not stop the server while a restore runs. A load cut off that way leaves the database in the state described below.

The restore needs room in the server's temporary directory (`/tmp`): it extracts the backup there and, while that is still there, stages the pre-restore backup (a database dump and a copy of the cover art). If it has to roll back, it extracts the pre-restore backup there as well. An uploaded backup file also passes through it. Allow roughly twice the uncompressed size of a backup, plus the upload. The Helm chart limits `/tmp` to 2 GiB; raise `nexorious.tmpDir.sizeLimit` if your backups are larger.

#### When a restore did not finish

A restore records its progress in the database, in a table of its own, `nexorious_restore.marker`, which the restore itself never drops. If a restore failed and could not be rolled back, or the server stopped in the middle of one, the row says `restoring`: the database may be only partly loaded. Nexorious then refuses to use it until you have dealt with it, across restarts:

- The server shows a **Restore Did Not Finish** page naming the backup that was being restored and the pre-restore backup, if one was taken. `/health` reports the status `restore_failed`. Every other page and API route is refused, the migration page included.
- The server does not migrate the database and does not start background work, with or without `serve --migrate`.
- `nexorious migrate` exits with an error naming the marker. `nexorious migrate status` prints `state=restore_failed` and changes nothing.

> **On Helm, the reason is in the init container's log.** The chart runs `nexorious migrate` in its `migrate` init container. When it refuses, after a restore that did not finish or on a [PostgreSQL version Nexorious does not run on](#deploying-nexorious), the pod stays in its init phase and the server's error page is never served: look at the init container's log (`kubectl logs <pod> -c migrate`).

To recover, connect to the database with `psql` as the role in `DATABASE_URL` and look at the row:

```sql
SELECT * FROM nexorious_restore.marker;
```

If the data needs reloading, load a backup by hand. `pre_restore_backup_id` names the backup taken just before the restore, at `$BACKUP_PATH/<id>.tar.gz`; any other backup works too. The archive holds a directory named after the backup, with `database.sql` and `cover_art/` in it:

```sh
mkdir /tmp/recover && tar -xzf "$BACKUP_PATH/<id>.tar.gz" -C /tmp/recover
psql "$DATABASE_URL" -c 'DROP SCHEMA public CASCADE; CREATE SCHEMA public;'
psql "$DATABASE_URL" --single-transaction -v ON_ERROR_STOP=1 -f /tmp/recover/<id>/database.sql
```

Then copy `/tmp/recover/<id>/cover_art/` over `$STORAGE_PATH/cover_art/`.

When the database is in the state you want, **set the phase to `cleanup`** and restart the server:

```sql
UPDATE nexorious_restore.marker SET phase = 'cleanup';
```

Always set `cleanup`; never delete the row. On the next start, before the server reports ready, Nexorious clears whatever was in flight when the restore began: it empties the background queue and marks every Job that was still pending or running as failed with "interrupted by a restore", cancelling its unfinished items. Then it deletes the row and starts as usual, offering the migration page if the loaded backup is older than the server.

### Database role

A restored backup is SQL that runs as the role in `DATABASE_URL`. A PostgreSQL superuser can run programs on the database host from plain SQL (`COPY … TO PROGRAM`), so if Nexorious connects as one, a crafted backup file could run commands there. The same goes for a role in `pg_execute_server_program` or `pg_write_server_files`. Nexorious needs none of that: a plain role that owns its database is enough, migrations included.

When Nexorious is connected as such a role, it logs a warning at startup, and admins see a banner in the web interface until it's fixed.

How each deployment handles it:

- **Docker Compose and the Helm chart's bundled PostgreSQL** — the official `postgres` image creates `POSTGRES_USER` (`nexorious`) as a superuser. Nexorious keeps that role for administration only. Before every start, `nexorious ensure-db-role` (the Compose `db-role` service, or the chart's `db-role` initContainer) connects as it and makes `nexorious_app` a non-superuser role that owns the database and everything in it. The app connects as `nexorious_app`, with the same `POSTGRES_PASSWORD`. Existing installs are taken over the same way on their first start after upgrading, with no manual steps. In the Helm chart the role name is `nexorious.postgresql.appUsername`.
- **NixOS module** — its local database already uses a plain owner role.
- **The Helm chart's CloudNativePG option** (`cnpg.enabled`) — CloudNativePG creates `nexorious_app` as a plain role that owns the database, and the chart connects with the cluster's `-app` Secret. Nothing to do.
- **Your own PostgreSQL** (including a CloudNativePG cluster you created yourself) — give Nexorious a role that owns its database and is not a superuser. With CloudNativePG, use the cluster's `-app` Secret, not `-superuser`.

`nexorious_app` shares its password with the `nexorious` superuser. SQL in a backup can't use that, but anyone holding the app's credentials could also log in as the superuser. To keep them apart, give the superuser its own password, or clear it so it can only log in from inside the database container:

```bash
docker compose exec db psql -U nexorious -c "ALTER ROLE nexorious PASSWORD NULL"
# Helm, for a release named nexorious (`kubectl get pods` shows the database pod in yours):
# kubectl exec -it nexorious-postgresql-0 -- psql -U nexorious -c "ALTER ROLE nexorious PASSWORD NULL"
```

If you change `POSTGRES_PASSWORD` later, `ensure-db-role` updates `nexorious_app`'s password on the next start; the superuser's password is yours to manage.

### Fixing the database role warning

If Nexorious warns that its database role is a superuser, follow the steps for how you run it. When you're done, restart Nexorious: the startup warning stops and the banner goes away on the next page load.

**Docker Compose with the bundled PostgreSQL**

1. Replace your `docker-compose.yml` with the one from the release you run (`deploy/docker/docker-compose.yml`). It adds a `db-role` service and connects the app as `nexorious_app`. If you've customised your compose file, make those two changes by hand: copy in the `db-role` service, and in the `app` service's `DATABASE_URL` change the user from `nexorious` to `nexorious_app`.
2. Run `docker compose pull && docker compose up -d`.

Your `.env` file doesn't change.

**Helm with the bundled PostgreSQL**

1. Upgrade to the current chart with `helm upgrade`.
2. If you set `nexorious.databaseUrl`, `nexorious.databaseUrlFrom` or the `nexorious.db*From` values, the chart doesn't manage the role for you. Remove them so the chart builds the connection itself, or follow the steps for your own PostgreSQL below.

**CloudNativePG**

With the chart's `cnpg.enabled` option the chart already uses the `-app` Secret. For a cluster you created yourself, point `nexorious.databaseUrlFrom` at the cluster's `<cluster>-app` Secret, not `<cluster>-superuser`.

**Your own PostgreSQL (native packages, single binary, an external server)**

1. Connect to the database as an admin and remove the extra rights from the role Nexorious uses (here `nexorious`):

   ```sql
   ALTER ROLE nexorious NOSUPERUSER;
   REVOKE pg_execute_server_program, pg_write_server_files FROM nexorious;
   ```

   A warning that the role "has not been granted membership" is fine: it just didn't have that right.

2. If PostgreSQL refuses with "The bootstrap superuser must have the SUPERUSER attribute", that role created the database cluster and can't be changed. Make Nexorious a new role instead. `nexorious ensure-db-role` creates it and hands it the database:

   ```bash
   DATABASE_URL='postgres://nexorious_app:NEW_PASSWORD@DB_HOST:5432/nexorious' \
   DB_ADMIN_USER=nexorious DB_ADMIN_PASSWORD='CURRENT_PASSWORD' \
     nexorious ensure-db-role
   ```

   Then set `DATABASE_URL` in your configuration to the same `nexorious_app` URL. If the password has characters like `@`, `:` or `/`, URL-encode them.

### Maintenance

The **Maintenance** page runs occasional, instance-wide jobs by hand:

- **Refresh metadata** — re-pull game details from IGDB (titles, cover art, ratings, and so on) so your catalogue reflects IGDB's latest data.
- **Refresh store links** — re-resolve the direct storefront links shown on games.

Each shows progress while running, lets you cancel it, and reports failures with a retry option. Alongside these, Nexorious runs its own periodic housekeeping in the background — pruning old sync history and finished jobs, polling for scheduled backups, and clearing out expired exports — so those tables don't grow without bound. That housekeeping needs no attention from you; some of its retention windows are adjustable through environment variables (for example sync-history and notification-event retention), while others are fixed.

### Activity feed

**Activity** is the instance's event log, newest first. Filter it by category, event type, scope (user-level vs admin-level), the user involved, or a date range, and expand any entry for its full detail. It's the first place to look when you want to know what happened and when.

### Database reset

The Maintenance page also has a **database reset** in its danger zone. It permanently clears the library data — every user's games, pools, tags, sync configurations, and jobs — and removes all non-admin users, returning the instance to a near-empty state. It deliberately keeps admin accounts and your existing backups, so it's a data wipe rather than a full factory reset. It's guarded by a typed confirmation (you type `RESET`). You'll rarely want this outside of testing, and it is not the upgrade mechanism (see below).

## Command-line tools

Nexorious has two command-line programs. The **`nexorious`** binary is the server, and it doubles as a host-side tool for deployment tasks (running the server, applying migrations, bootstrapping the first admin). The separate **`nexctl`** client talks to a running server over its API and is what you use day-to-day — including for the operator tasks below. Run `<program> <command> --help` for the full details of any command.

### The `nexorious` server binary

These run on the server host. A `--config` flag on every command points at a `.env` file if you keep your settings in one.

| Command | What it does |
|---|---|
| `nexorious serve` | Start the HTTP server, background workers, and scheduler. This is the main run command. Add `--migrate` to apply any pending migrations on the way up — startup aborts if they fail, rather than serving against a broken schema. |
| `nexorious migrate` | Apply any pending database migrations and exit. Useful as an init step in orchestrated deployments. |
| `nexorious migrate status` | Show how many migrations are pending and the current schema version, without changing anything. |
| `nexorious ensure-db-role` | Connect as a PostgreSQL superuser (`DB_ADMIN_USER` / `DB_ADMIN_PASSWORD`) and make the role in `DATABASE_URL` a non-superuser that owns the database. Safe to run on every start; the Compose file and Helm chart run it for you (see [Database role](#database-role)). |
| `nexctl setup admin` | Create the first admin user against a running server — good for headless installs. Supports `--username` and reading the password from stdin (`--password-stdin`), runs pending migrations first, and can store an API key for you with `--login`. `nexctl` is available in the container image. |
| `nexorious reset-password <username>` | Reset a user's password by talking to the database directly. Your recovery path if an admin is locked out and no other admin can help. |
| `nexorious version` | Print version information. |

### `nexctl`, the API client

`nexctl` is a separate program that drives a running server over its API; authentication, profiles, and the everyday command groups (`game`, `pool`, `tag`, `sync`, `import`/`export`) are covered in the [User Guide](user-guide.md#using-nexctl-the-command-line-client). It ships with each release as its own raw binary plus `.deb` / `.rpm` packages, and it is **bundled in the server container image** (at `/usr/local/bin/nexctl`, so `docker exec`/`kubectl exec … nexctl …` works out of the box) — but it is **not** in the Helm chart or the NixOS module, so on those install it wherever you run commands from (with the native packages it's a separate download from the server package).

Two command groups are operator-only and require an **admin** user's key — note that an API key carries no admin scope, so these need a key minted for an admin account (a non-admin key gets a `403` from the server):

| Command | What it does |
|---|---|
| `nexctl admin user list \| show \| create \| enable \| disable \| set-admin \| passwd \| rm` | Manage users from the terminal — the same operations as the [User Management](#user-management) page. `user passwd --revoke-api-keys` also revokes the user's API keys. `user rm` shows the deletion impact before confirming. |
| `nexctl admin reset` | The instance [database reset](#database-reset). The loudest confirmation in the client; mirrors the danger-zone action in the UI. |
| `nexctl backup list \| create \| rm \| download \| restore \| schedule set` | Manage [backups](#backups-and-restore): create one synchronously (`create --download [--out PATH\|-]` also downloads it), download or remove backups, restore from a backup id or an uploaded file (a loud destructive confirm), and set the backup schedule. |

Per-user settings live under **`nexctl config`** (deal region, notification channels and subscriptions) — these aren't admin-only; any user manages their own.

`nexctl mcp serve` connects AI clients that only speak stdio to the server's [MCP endpoint](#mcp-endpoint-for-ai-agents): it relays each message to `/api/mcp` with the active profile's API key and hosts no tools of its own. `nexctl mcp config` prints ready-made client entries for both the stdio route and a direct HTTP connection. The operator groups (`admin`, `backup`) are deliberately not exposed over MCP.

## Monitoring and operations

- **Logs** — Nexorious logs to standard output; set `LOG_LEVEL=debug` when you need more detail. With the native packages it runs under systemd, so its output lands in the journal — `journalctl -u nexorious` (add `-f` to follow). In Docker or Kubernetes, collect stdout however you collect logs from anything else.
- **Metrics** — Nexorious exposes Prometheus metrics at `/metrics` (on by default; disable with `OTEL_METRICS_ENABLED=false`). The endpoint is unauthenticated and carries no secrets — its labels are bounded (storefront, status, outcome; never per-user). It stays scrapable even while the app is starting up, migrating, or in restore-maintenance mode, so a scrape never flaps the target. Alongside Go SQL/database query metrics you get River job metrics (the `river_work_*` family — job counts and durations) and the sync-outcome business metrics `nexorious_sync_total{source,status}` and `nexorious_sync_items_total{source,outcome}`. The River and `nexorious_sync_*` series are registered lazily, so they appear once the first background job (respectively, the first sync) has run. Point any Prometheus-compatible scraper at `http://<host>:<PORT>/metrics`.
- **Tracing** — set `OTEL_EXPORTER_OTLP_ENDPOINT` to an OTLP/HTTP collector (e.g. `http://collector:4318`) and Nexorious exports traces: each background job becomes one waterfall — the River job at the root, outbound storefront/IGDB API calls beneath it, and the individual database queries under those. Outbound requests also carry a `traceparent` header, and every log line written inside a traced job includes matching `trace_id`/`span_id` fields, so you can jump from a log line to the exact trace. Everything is sampled by default; dial it down with the standard `OTEL_TRACES_SAMPLER` / `OTEL_TRACES_SAMPLER_ARG` env vars. Two things to know: queries and API calls made while serving ordinary HTTP requests appear as small standalone traces (there is deliberately no HTTP-server span), and span attributes carry no secrets — SQL statements are recorded as templates with placeholders, never argument values, and query strings are stripped from recorded request URLs. Leave the variable unset and tracing is off entirely.
- **Memory limit** — when `nexorious serve` runs under a container memory limit (cgroup v1 or v2), it tells Go's garbage collector to keep the server's memory under that limit minus 160 MiB, so it collects garbage before the container runs out of memory instead of being killed. The 160 MiB is room for one Legendary or Nile run during an Epic or Amazon sync, which runs as a separate program under the same container limit. If the limit minus 160 MiB would be less than half the limit (any limit below 320 MiB), Nexorious sets nothing. The Helm chart and the Docker Compose file give the server 384 MiB, which makes the Go limit 224 MiB; keep the server's limit at 320 MiB or more if you lower it. The server logs at startup which limit it runs with and where it came from (`limit_source`: `cgroup`, `GOMEMLIMIT` or `none`). To choose the limit yourself, set Go's own `GOMEMLIMIT` variable (e.g. `GOMEMLIMIT=400MiB`, or `GOMEMLIMIT=off` for no limit); Nexorious never overrides it. The 160 MiB covers one storefront sync at a time: if several Epic or Amazon syncs can run at once (up to `WORKER_COUNT`), give the container a larger memory limit. Other commands (`migrate`, `ensure-db-role`, …) keep Go's default.
- **Profiling (pprof)** — for diagnosing memory or goroutine problems (for example an unexplained OOM under a tight memory limit), set `PPROF_ENABLED=true` to start a loopback-only `net/http/pprof` listener on `PPROF_ADDR` (default `127.0.0.1:6060`). It is intentionally **not** exposed publicly and is unauthenticated, so reach it from your workstation by tunnelling in first — e.g. `kubectl port-forward <pod> 6060:6060`, then `go tool pprof http://localhost:6060/debug/pprof/heap` (or `.../goroutine`). Leave it off in normal operation.
- **Version** — `nexorious version` on the host, and the running version is shown in the app's sidebar, so you can confirm what's actually deployed.
- **Notifications** — Nexorious's notifications are configured per user (in each user's profile), not centrally. As an operator you mainly care that the server can reach whatever channels users configure (for example outbound network access for email or webhooks). The other side of that: a channel is an address a user types, and the server connects to it, so every user can make the server connect to anything it is allowed to reach. `NOTIFY_BLOCKED_DESTINATIONS` sets the limit. The default, `local`, keeps users away from the server's own machine and from link-local addresses, and still lets them use a notification service on your network. Set `private` on an instance whose users you would not let onto that network; channels then only reach public addresses. Set `none` if a notification service runs on the same machine as Nexorious and is addressed as `localhost`. The check is made on the address actually connected to, so a host name or a redirect pointing at a blocked address is refused too. If the server uses an outbound HTTP proxy (`HTTPS_PROXY`), webhook sends connect to the proxy, and the proxy decides what they can reach; a proxy on the server's own machine is itself a blocked address under `local` and `private`, so it needs `none`. An XMPP channel looks up its server through DNS, and that lookup is held to the same limit: when your DNS resolver sits on a blocked address the lookup is refused, and the channel connects to the host named in its URL. Every send is also limited to 30 seconds and in how much of a response it reads, whatever the channel's URL says.

## Upgrades and versioning

Schema changes ship as migrations, applied as a step separate from the running server. On Helm, the chart's `migrate` initContainer handles this automatically on each deploy. On other deployments you apply them yourself — run `nexorious migrate`, start the server with `serve --migrate`, or let the server come up against the new schema and use the `/migrate` page it serves. So a normal upgrade is: deploy the new version, make sure migrations are applied (automatic on Helm; `nexorious migrate`, `serve --migrate`, or the `/migrate` page otherwise), done. Each run takes a [pre-migration backup](#the-pre-migration-backup) before it changes anything, the way back to the release you upgraded from. Keeping a copy off the server too is still a good habit.

A release can also stop working with your PostgreSQL server; the release notes say when (see [PostgreSQL versions](#postgresql-versions)). It happens in one of two ways:

- **The release no longer runs on your server.** When a release raises the minimum PostgreSQL version above your server's, Nexorious shows the **PostgreSQL Version Not Supported** page instead of the regular interface. It creates nothing in the database and runs no migration, so rolling Nexorious back to the previous release restores service. Upgrade the database from there: [Upgrading PostgreSQL to a new major version](#upgrading-postgresql-to-a-new-major-version).
- **The release no longer ships the client for your server.** Nexorious runs as before, but backup and restore fail, and admins see a warning banner. Rolling back helps only until the release's migrations have run: an older release is not made to run on a schema a newer one has migrated. On Helm they run with the upgrade; elsewhere they run when you apply them. After that, move the data by hand: [If you already upgraded Nexorious](#if-you-already-upgraded-nexorious).

With the `.deb`/`.rpm` packages, a normal `apt upgrade` / `dnf upgrade` replaces the binary and preserves your `/etc/nexorious/nexorious.env` — the env file is a conffile (`%config(noreplace)` on rpm), so your settings and the generated `DB_ENCRYPTION_KEY` survive the upgrade, and the service is restarted only if it was already running. Removal differs by family: `apt purge` deletes `/var/lib/nexorious` **including backups** and removes the `nexorious` user (a true clean uninstall), while a plain `apt remove` and any `dnf` uninstall leave config, key, and data in place for a later reinstall (rpm keeps a modified env file as `nexorious.env.rpmsave`).

### The pre-migration backup

Before a migration run applies anything, Nexorious takes a **pre-migration backup** of the database and cover art into `BACKUP_PATH`. Every way of running migrations does: the `/migrate` page (and `nexctl setup` through it), `serve --migrate`, `nexorious migrate`, and so the Helm chart's `migrate` init container. It shows up in the backups list as **Pre-migration**.

- A run takes one only when it has something to migrate and the database is not a fresh install. Upgrading a v0.17.1 database (the adopt step) takes one.
- Every run takes its own, a retry after a failed run included.
- When several servers start at once, the one that gets to migrate takes it; the others take none.
- The migrations a restore runs on an older backup take none: the restore took its pre-restore backup.

The run reports the backup's ID and archive path in its output (the `/migrate` page's log, the output of `serve --migrate` and `nexorious migrate`, on Helm `kubectl logs <pod> -c migrate`) and in the server log:

```
Took the pre-migration backup nexorious-backup-20261214-101500-a1b2c3 at /app/storage/backups/nexorious-backup-20261214-101500-a1b2c3.tar.gz
```

If the run then fails, its error names the same backup, so you know which archive to go back to.

Nexorious keeps the 3 most recent pre-migration backups and deletes older ones each time it takes a new one; see [Backups and restore](#backups-and-restore). Download one you want to keep longer.

The backup is taken like any other (see [Backups and restore](#backups-and-restore)): it needs the `pg_dump` of your database server's major version, a writable `BACKUP_PATH`, and room in `/tmp`. On Helm the chart gives the `migrate` init container the storage volume, a writable `/tmp` and a 256 MiB memory limit for this; raise the limit if the backup is stopped for lack of memory.

#### When the pre-migration backup fails

If the backup fails, nothing is migrated and the database is left as it was. The run fails with the reason, for example no `pg_dump` for your server's PostgreSQL version, a `BACKUP_PATH` that cannot be written, or a full disk, and reports it the way a failed migration is reported: the `/migrate` page shows it, and `serve --migrate` and `nexorious migrate` exit with an error (on Helm the pod stays in its init phase). Fix the cause and run the migrations again.

If you cannot get the backup to work and have taken one of your own, you can skip it: set `SKIP_PRE_MIGRATION_BACKUP=true` (every way of running migrations; only the exact value `true` counts), or run `nexorious migrate --skip-backup` for that one run. A run that skips the backup logs a warning every time.

> **Warning:** a migration run without its backup has no way back except a backup you made yourself. Unset `SKIP_PRE_MIGRATION_BACKUP` again once the migration is done.

#### Going back to the previous release

A pre-migration backup holds the database as the release you upgraded from left it. It cannot be restored from the app:

- the release that took it would run the same migrations again right after the restore, as it does for any older backup;
- the previous release only serves the migration page on the newer schema.

So go back by hand, with the previous release:

1. Find the backup: the ID the run reported (see above), or the newest **Pre-migration** backup in `$BACKUP_PATH`.
2. Deploy the previous release. On Helm, turn its `migrate` init container off while you do this, as described below.
3. Load the backup by hand from the previous release's container or host, as in [Loading a backup after a failed migration](#loading-a-backup-after-a-failed-migration).
4. Restart the server. It finds its own schema and runs as before. On Helm, turn the init container back on.

The previous release does not know the pre-migration type: its backups list shows these backups with the raw type `pre_migration`, and its own retention counts them like your own backups.

### When a migration fails

A migration that fails leaves nothing behind: its changes and its entry in the `bun_migrations` table are committed together or not at all. Fix the cause the error names, then run the migrations again (**Retry** on the `/migrate` page, `nexorious migrate`, or a restart with `serve --migrate`); the run starts again at the migration that failed. The same goes for a run that was stopped: `nexorious migrate` and `serve --migrate` stop the migration in flight on Ctrl-C or SIGTERM, report that the run was interrupted, and exit with an error. If the database does not answer within 5 seconds, they exit anyway. A migration may take longer than ordinary queries are allowed to, so a slow one is not cut off.

#### Another migration run is in progress

Only one migration run works on a database at a time. A run holds a PostgreSQL advisory lock for as long as it lasts, and a second run that starts meanwhile fails with `another migration run is in progress` (on the `/migrate` page it stays failed until you click **Retry**). The lock belongs to the run's database session, so it goes away with the process: a run that was killed, or whose machine died, leaves nothing to clean up. A session whose client vanished without closing the connection (a lost node, a cut network) is ended by PostgreSQL within about a minute.

A run that loses its session while it works (a firewall dropping an idle connection, PostgreSQL's `idle_session_timeout`, an administrator ending it) stops, like an interrupted run, and reports that it lost the migration lock. Run the migrations again.

If a run reports that another is in progress and you don't know of one, find the session that holds the lock:

```sql
SELECT a.pid, a.application_name, a.client_addr, a.backend_start, a.state
FROM pg_locks l JOIN pg_stat_activity a USING (pid)
WHERE l.locktype = 'advisory' AND l.classid = 1357 AND l.objid = 1641 AND l.objsubid = 2;
```

(`classid` and `objid` are the lock's two keys; `objsubid = 2` marks an advisory lock taken with two keys.) Its `application_name` starts with `nexorious-migrate-`. If the run it belongs to is really gone, end it with `SELECT pg_terminate_backend(<pid>);`, which frees the lock.

Earlier releases kept the lock as a row in the `bun_migration_locks` table, which a killed run left behind. A run removes such a row and logs a warning that an earlier run did not finish cleanly; with an earlier release, a migration recorded as applied may then be missing (see below).

#### A database left with false migration entries

Earlier releases recorded a migration that failed in `bun_migrations` as applied anyway; the next run skipped it and carried on with the next one. A database that went through such a run can carry entries for migrations whose changes are missing. Nexorious cannot tell those entries from real ones. Signs are a migration that failed and was then skipped, or a later error about a table or column that does not exist.

- **Load the backup taken before the upgrade** (the run's [pre-migration backup](#the-pre-migration-backup)). This is the repair to start with, and the only safe one after more than one run: every further run recorded one more migration, and on Helm the `migrate` init container runs again on its own, so several entries can be false while a later migration that does not depend on them was really applied. See [Loading a backup after a failed migration](#loading-a-backup-after-a-failed-migration).
- **Exactly one run failed and nothing ran since, with an SQL error naming the migration** (`20261201000001: up: ERROR: ...`): the migration was rolled back as a whole, so its entry is false. Delete it and run again:

  ```sql
  DELETE FROM bun_migrations WHERE name = '20261201000001';
  ```

- **That one run failed with `i/o timeout`, `context canceled` or a connection error:** the entry is probably true. PostgreSQL finishes a migration and commits it after the client gives up. Deleting the entry would run a committed migration again. Check whether the migration's changes are in the database before touching the entry (the migration files are in `internal/db/migrations/` in the source), or load the backup.
- **The first migration (the baseline) failed on an empty database:** drop and recreate the database, then run again.
- **More than one run and no backup:** there is no general repair. Which entries are false can only be found by checking each recorded migration's changes against the schema.

#### Loading a backup after a failed migration

The server only serves the migration page in this state, so a backup cannot be restored from the app. Load it by hand. Take the backup from `$BACKUP_PATH/<id>.tar.gz` (the automatic and pre-migration backups live there; a run that failed names its pre-migration backup in its error) or any copy you kept. The archive holds a directory named after the backup, with `database.sql` and `cover_art/` in it:

```sh
mkdir /tmp/recover && tar -xzf "$BACKUP_PATH/<id>.tar.gz" -C /tmp/recover
psql "$DATABASE_URL" -c 'DROP SCHEMA public CASCADE; CREATE SCHEMA public;'
psql "$DATABASE_URL" --single-transaction -v ON_ERROR_STOP=1 -f /tmp/recover/<id>/database.sql
```

Then copy `/tmp/recover/<id>/cover_art/` over `$STORAGE_PATH/cover_art/` and start the server, which offers the migration page. Unlike [a restore that did not finish](#when-a-restore-did-not-finish), there is no restore marker to set.

Background work that was queued or running when the backup was taken is picked up again: on start, every Job that was pending or running is put back to work and starts over from the beginning. An import whose uploaded file is gone fails with that reason. (A restore from the app cancels such work instead.)

**On Helm** the failing `migrate` init container keeps the pod from starting, so there is no container to run the commands in. Turn the init container off for the repair. The commands are for a release named `nexorious`; `kubectl get deployments,pods` shows the names in yours:

```sh
helm upgrade nexorious <chart> --reuse-values --set controllers.nexorious.initContainers.migrate.enabled=false
kubectl exec -it deploy/nexorious -- sh
```

The main container then starts and serves the migration page; it has `psql`, `tar`, the storage volume and `BACKUP_PATH`. While the load runs:

- don't start a run from the migration page until the load is done;
- if the chart is configured with the `nexorious.db*From` values, `DATABASE_URL` is not set in the container; connect with the separate settings instead: `PGPASSWORD="$DB_PASSWORD" psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME"`;
- `/tmp` is limited to `nexorious.tmpDir.sizeLimit` (2Gi by default); raise it if the unpacked backup does not fit.

Afterwards turn the init container back on (`--set controllers.nexorious.initContainers.migrate.enabled=true`), which runs the migrations on the next rollout.

### Upgrading PostgreSQL to a new major version

A PostgreSQL server can't open the data of an older major version. So the upgrade is: take a backup in Nexorious, start a fresh database on the new version, and restore the backup into it. The old database stays where it is until you remove it, so the way back is the old database with the Nexorious release that ran on it. On the CloudNativePG option the operator upgrades the database instead; see [On CloudNativePG](#on-cloudnativepg) below.

Changing only the version of a bundled database does not upgrade it. The new PostgreSQL finds the old version's data and refuses to start; the data is untouched. On Compose the database container exits, and on Helm its pod crash-loops. Set the version back to start the old database again.

Before you start:

- Pick a version Nexorious runs on and your deployment can back up and restore (see [PostgreSQL versions](#postgresql-versions)).
- Take the backup while Nexorious still runs on the old server and has its client: before upgrading Nexorious to a release that no longer runs on that server or no longer ships its client. If you have already upgraded, see [If you already upgraded Nexorious](#if-you-already-upgraded-nexorious).
- Pick a quiet moment. Changes made after the backup are lost.
- Log `nexctl` in as an admin (`nexctl account login`), or use **Backups** in the admin section.
- Keep `DB_ENCRYPTION_KEY` exactly as it is. The stored sync credentials in the backup are encrypted with it.

Every path below starts by taking the backup:

```bash
nexctl backup create
```

It's saved on the Nexorious storage volume, which the upgrade leaves alone. To keep a copy elsewhere as well, run `nexctl backup download <id>` with the id it printed.

#### On Docker Compose

1. Take the backup, then stop the stack: `docker compose down`.
2. In `docker-compose.yml`, give the `db` service the new version's image and a new volume, and add that volume to the list at the end. Keep the `postgres_data` entry: it's your old database.

   ```yaml
   services:
     db:
       image: docker.io/postgres:19-alpine
       volumes:
         - postgres_data_19:/var/lib/postgresql
   # ...
   volumes:
     postgres_data:
     postgres_data_19:
     nexorious_storage:
   ```

3. `docker compose up -d`. The `db-role` service sets up the app's role in the new database, and Nexorious shows the migration page. Apply the migrations there, or with `docker compose run --rm app migrate`; Nexorious then shows the setup screen.
4. Restore the backup from the setup screen, or with `nexctl` (which applies pending migrations itself):

   ```bash
   nexctl setup backups --url https://nexorious.example.com
   nexctl setup restore <filename> --url https://nexorious.example.com
   ```

   The filename is the backup id plus `.tar.gz`. When the restore is done, log in with your usual account.

5. Once you're happy with the new database, remove the old one: delete the `postgres_data` entry and its volume (`docker volume ls` shows its full name, which starts with the Compose project name).

**Going back:** `docker compose down`, set the image and the volume back to the old ones, and `docker compose up -d`.

#### On the Helm StatefulSet

The new version keeps its data in a directory of its own on the same volume, next to the old one. The volume needs room for both (`persistence.postgresql-data.size`, 8Gi by default). The commands below are for a release named `nexorious`; `kubectl get deployments,pods` shows the names in yours.

1. Take the backup.
2. Add these values and run `helm upgrade`:

   ```yaml
   controllers:
     postgresql:
       containers:
         main:
           image:
             tag: 19-alpine
           env:
             PGDATA: /var/lib/postgresql/data/pgdata-19
   ```

   Only the database pod restarts. Nexorious keeps running and reports the database as unavailable: the app's role doesn't exist in the new database yet.

3. Restart Nexorious, so its init containers set up the role and apply the migrations:

   ```bash
   kubectl rollout restart deployment/nexorious
   ```

   Nexorious then shows the setup screen.

4. Restore the backup from the setup screen, or with `nexctl setup backups` and `nexctl setup restore <filename>` as for Compose.
5. Once you're happy with the new database, delete the old data directory:

   ```bash
   kubectl exec nexorious-postgresql-0 -- rm -rf /var/lib/postgresql/data/pgdata
   ```

   For the next major version, use a new directory again (`pgdata-20`), and delete `pgdata-19` once it has worked.

**Going back:** set the tag and `PGDATA` back to the old ones, or `helm rollback` to the revision before step 2. The database restarts on the old data, and Nexorious reconnects by itself within a few seconds.

#### On NixOS

NixOS keeps each major version's data in a directory of its own, `/var/lib/postgresql/<version>`.

If PostgreSQL refuses to start after a Nexorious release moved the module's default (see [NixOS](#nixos)), set `services.postgresql.package` to the version the log names and rebuild first, so Nexorious runs on the old database again and can take the backup.

1. Take the backup.
2. Set the new version and rebuild:

   ```nix
   services.postgresql.package = pkgs.postgresql_19;
   ```

   PostgreSQL starts a new, empty cluster, and the module creates the database and its role in it. Backup and restore follow the new server's version by themselves, unless you set `database.clientPackage`: then set it to the new version too. Nexorious shows the migration page.

3. Apply the migrations, then restore the backup from the setup screen or with `nexctl setup restore <filename>`, as for Compose.
4. Once you're happy with the new database, delete the old directory, e.g. `/var/lib/postgresql/18`.

**Going back:** set `services.postgresql.package` back to the old version and rebuild.

#### On CloudNativePG

Take the backup, then set `cnpg.imageName` to an image of the new major version and run `helm upgrade`; for example from `ghcr.io/cloudnative-pg/postgresql:18-standard-trixie` to `ghcr.io/cloudnative-pg/postgresql:19-standard-trixie`. The operator stops the database, upgrades it in place, and starts it on the new version, so the database is down while it works. There is no way back to the old version afterwards.

- It works only between images on the same Debian release (`trixie` above).
- An install still on the old `ghcr.io/cloudnative-pg/postgresql:18` image, the chart's default before `18-standard-trixie`, is on Debian bullseye and takes two steps: set `cnpg.imageName` to `ghcr.io/cloudnative-pg/postgresql:18-standard-trixie` first, which restarts the cluster on the new image without a major upgrade, and change to the new major version once it runs there. A direct step from `:18` fails, and the database stays stopped, with its data untouched, until you set the image to `ghcr.io/cloudnative-pg/postgresql:18-standard-trixie`, which also completes the first step.
- A failed upgrade doesn't show on the `Cluster`, whose phase stays at "Upgrading Postgres major version" as if it were still working: the major-upgrade Job shows `Failed`. Set the image back to recover. The chart README's [Upgrading PostgreSQL to 19](../deploy/helm/README.md#upgrading-postgresql-to-19) has the commands.
- The version must be one your CloudNativePG operator release supports (its release notes list them; PostgreSQL 19 needs 1.30.3, 1.31.0 or newer), and one the Nexorious image has a client for (see [PostgreSQL versions](#postgresql-versions)).
- If you use CloudNativePG's own backups, change their `serverName` with the image and take a new base backup after the upgrade: backups and WAL from before it can't be used for point-in-time recovery on the new version.
- See CloudNativePG's own documentation: [PostgreSQL upgrades](https://cloudnative-pg.io/docs/current/postgres_upgrades/).

#### On an external database

Upgrade it with your own tools, such as `pg_upgrade` or your provider's upgrade. You can also take the path above: back up in Nexorious, create a fresh database on the new version with a role that owns it (see [Database role](#database-role)), and restore from the setup screen. That needs the client of the old version for the backup and of the new one for the restore.

#### What the upgrade doesn't carry over

A backup holds Nexorious's data, not the database server's. On the new server, redo:

- **The superuser's password**, if you changed or cleared it as described in [Database role](#database-role). The new database's `nexorious` superuser starts with `POSTGRES_PASSWORD` again.
- **Server settings** you made on the old server, with `ALTER SYSTEM` or in its `postgresql.conf`. Settings in your NixOS configuration carry over.

#### If you already upgraded Nexorious

The way out depends on how the release stopped working with your server (see [Upgrades and versioning](#upgrades-and-versioning)):

- **The PostgreSQL Version Not Supported page:** roll Nexorious back to the previous release, take the backup there, and upgrade the database as above before upgrading Nexorious again.
- **Backups fail because the release has no client for your server:** while the release's migrations haven't run, do the same. Once they have, move the data by hand instead: `pg_dump` in the old database container, which always has the tools of its own version, loaded with `psql` into the fresh database. Cover art stays on the storage volume. The steps below are for the bundled Compose and Helm databases; the NixOS module's client follows its server, and with an external database you use your own tools.

**By hand on Docker Compose:**

1. Stop Nexorious and dump the database from the old container:

   ```bash
   docker compose stop app
   docker compose exec -T db pg_dump -U nexorious_app -d nexorious --no-owner --no-acl \
     --exclude-table-data=public.river_job --exclude-table-data=public.river_leader \
     --exclude-schema=nexorious_restore > nexorious.sql
   ```

2. `docker compose down`, and change the image and the volume as in step 2 of [On Docker Compose](#on-docker-compose) above.
3. Start only the database and the role setup, and load the dump:

   ```bash
   docker compose up -d db db-role
   docker compose exec -T db psql -U nexorious_app -d nexorious \
     --single-transaction -v ON_ERROR_STOP=1 -q < nexorious.sql
   ```

4. `docker compose up -d`. Nexorious starts on the loaded database.

**By hand on the Helm StatefulSet** (release `nexorious`):

1. Dump the database from the old pod:

   ```bash
   kubectl exec nexorious-postgresql-0 -- pg_dump -U nexorious_app -d nexorious --no-owner --no-acl \
     --exclude-table-data=public.river_job --exclude-table-data=public.river_leader \
     --exclude-schema=nexorious_restore > nexorious.sql
   ```

2. Add the values from step 2 of [On the Helm StatefulSet](#on-the-helm-statefulset) above, turn off the `migrate` init container so it doesn't migrate the empty database, and run `helm upgrade`:

   ```yaml
   controllers:
     nexorious:
       initContainers:
         migrate:
           enabled: false
   ```

   Nexorious restarts, sets up its role in the new database and shows the migration page. Don't run the migrations from it.

3. Once the migration page shows, load the dump. Nexorious has already created its migration bookkeeping tables in the empty database, so drop the schema first:

   ```bash
   kubectl exec nexorious-postgresql-0 -- psql -U nexorious_app -d nexorious \
     -c 'DROP SCHEMA public CASCADE; CREATE SCHEMA public;'
   kubectl exec -i nexorious-postgresql-0 -- psql -U nexorious_app -d nexorious \
     --single-transaction -v ON_ERROR_STOP=1 -q < nexorious.sql
   ```

4. Turn the `migrate` init container back on (`enabled: true`) and run `helm upgrade`. Nexorious restarts on the loaded database.

### Upgrading to v0.90.0+ (the migration squash)

v0.90.0 collapses the early migration history into a single baseline. To upgrade
safely you must first be on **v0.17.1** with its schema fully migrated, then move
to v0.90.0 or any later version. On a fully-migrated v0.17.1 database the migrator
**adopts** the existing schema in place — it rewrites the migration history to the
baseline and applies anything newer, with **zero data loss** (collections, pools,
users, API keys, sync connections and credentials, notification channels and
subscriptions, and settings are all preserved).

If the database is older than v0.17.1, partially migrated, or otherwise in an
unrecognized state, the upgrade is **refused** rather than risking corruption:
- The web `/migrate` page shows a refusal with these instructions instead of a run button.
- `nexorious migrate` and `serve --migrate` exit non-zero (so a Helm `migrate`
  initContainer fails loudly rather than starting against a broken schema).

To recover a refused database, first upgrade it to v0.17.1 and let it migrate
fully, then upgrade to v0.90.0+. If it's in an inconsistent state and can't reach
v0.17.1, use the export/import fallback: export each user's collection (JSON
export from Import / Export), start fresh with an empty database on v0.90.0+, and
import. Export preserves **games** (status, rating, loved/wishlisted, notes,
platforms, tags) and **pools** (filters + members). After a fresh install + import
you must redo: users & passwords (re-run setup), API keys (re-mint), sync
connections / storefront credentials (`sync connect`), notification channels &
subscriptions, user settings (deal-region, etc.), the backup schedule, and sync
state / external-game match history (rebuilt by re-running syncs).

**The one big caveat is the 1.0.0 release.** The first stable release will be a deliberate clean break with **no automatic upgrade path** from the pre-1.0 versions. To move onto 1.0.0 you'll export each user's collection (JSON export from Import / Export), start fresh with an empty database, and import again. Until 1.0.0 lands, keep this in mind and don't treat a pre-1.0 instance as permanent storage — keep exports of anything you'd be sad to re-enter.
