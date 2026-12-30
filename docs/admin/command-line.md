---
sidebar:
  order: 16
---

# Command-line tools

Nexorious has two command-line programs. The **`nexorious`** binary is the server, and it doubles as a host-side tool for deployment tasks (running the server, applying migrations, bootstrapping the first admin). The separate **`nexctl`** client talks to a running server over its API and is what you use day-to-day — including for the operator tasks below. Run `<program> <command> --help` for the full details of any command.

## The `nexorious` server binary

These run on the server host. A `--config` flag on every command points at a `.env` file if you keep your settings in one.

| Command | What it does |
|---|---|
| `nexorious serve` | Start the HTTP server, background workers, and scheduler. This is the main run command. Add `--migrate` to apply any pending migrations on the way up — startup aborts if they fail, rather than serving against a broken schema. |
| `nexorious migrate` | Apply any pending database migrations and exit. Useful as an init step in orchestrated deployments. |
| `nexorious migrate status` | Show how many migrations are pending and the current schema version, without changing anything. |
| `nexorious restore <archive>` | Replace the database, the cover art and the custom covers with a backup's, without a running server, and leave the database at the backup's schema version. The way back to the previous release after an upgrade (see [Restoring from the command line](backups.md#restoring-from-the-command-line)). |
| `nexorious ensure-db-role` | Connect as a PostgreSQL superuser (`DB_ADMIN_USER` / `DB_ADMIN_PASSWORD`) and make the role in `DATABASE_URL` a non-superuser that owns the database. Safe to run on every start; the Compose file and Helm chart run it for you (see [Database role](database-role.md)). |
| `nexctl setup admin` | Create the first admin user against a running server — good for headless installs. Supports `--username` and reading the password from stdin (`--password-stdin`), runs pending migrations first, and can store an API key for you with `--login`. It runs from any machine that reaches the server, and is not in the container image (see [First run](first-run.md#an-instance-that-is-not-reachable-yet)). |
| `nexorious reset-password <username>` | Reset a user's password by talking to the database directly. Your recovery path if an admin is locked out and no other admin can help. Two-factor sign-in stays on. |
| `nexorious reset-2fa <username>` | Turn off a user's [Two-factor sign-in](admin-section.md#two-factor-sign-in) by talking to the database directly, and sign them out everywhere. The way back in for a sole admin who lost both the authenticator app and the Recovery codes. |
| `nexorious version` | Print version information. |

## `nexctl`, the API client

`nexctl` is a separate program that drives a running server over its API; authentication, profiles, and the everyday command groups (`game`, `pool`, `tag`, `sync`, `import`/`export`) are covered in the [User Guide](../user/nexctl.md). It ships with each release as its own raw binary plus `.deb` / `.rpm` packages, and it is **not** in the container image, the Helm chart or the NixOS module: install it wherever you run commands from (with the native packages it's a separate download from the server package). The container image has no shell either; the only program in it is the server, so `docker exec`/`kubectl exec` can run `/app/nexorious` with the commands above and nothing else.

Two command groups are operator-only and require an **admin** user's key — note that an API key carries no admin scope, so these need a key minted for an admin account (a non-admin key gets a `403` from the server):

| Command | What it does |
|---|---|
| `nexctl admin user list \| show \| create \| enable \| disable \| set-admin \| passwd \| reset-2fa \| rm` | Manage users from the terminal — the same operations as the [User Management](admin-section.md#user-management) page. `user passwd --revoke-api-keys` also revokes the user's API keys. `user show` tells whether Two-factor sign-in is on, and `user reset-2fa` turns it off for another user. `user rm` shows the deletion impact before confirming. |
| `nexctl admin reset` | The instance [database reset](admin-section.md#database-reset). The loudest confirmation in the client; mirrors the danger-zone action in the UI. |
| `nexctl backup list \| create \| rm \| download \| restore \| schedule set` | Manage [backups](backups.md): create one synchronously (`create --download [--out PATH\|-]` also downloads it), download or remove backups, restore from a backup id or an uploaded file (a loud destructive confirm), and set the backup schedule. |

Per-user settings live under **`nexctl config`** (deal region, notification channels and subscriptions) — these aren't admin-only; any user manages their own.

`nexctl mcp serve` connects AI clients that only speak stdio to the server's [MCP endpoint](mcp.md): it relays each message to `/api/mcp` with the active profile's API key and hosts no tools of its own. `nexctl mcp config` prints ready-made client entries for both the stdio route and a direct HTTP connection. The operator groups (`admin`, `backup`) are deliberately not exposed over MCP.
