---
sidebar:
  order: 8
---

# Using nexctl (the command-line client)

Everything in this guide is reachable from a browser, but Nexorious also ships a command-line client, **`nexctl`**, that talks to the same server over its API. It's a separate program from the server itself: cataloguing games, managing pools and tags, running syncs, and importing or exporting all work from the terminal — handy for scripting, bulk edits, or driving Nexorious from a tool or an AI agent. The full surface is larger than what's shown here; run `nexctl --help`, or `nexctl <command> --help` for any group, to see all of it.

## Getting nexctl

`nexctl` is published with each release as its own download — a raw binary and `.deb` / `.rpm` packages for Linux. It is not in the server container image, so install it on the machine you work from: see the [Admin Guide](../admin/index.md) for packaging details, or grab it from the project's releases.

## Signing in

Authenticate once and `nexctl` remembers it:

```bash
nexctl account login
```

It prompts for your server URL, username, and password, and for a code when you have [Two-factor sign-in](getting-started.md#two-factor-sign-in) on (a Recovery code works too), then stores an API key locally (under `~/.config/nexorious/`, or `$XDG_CONFIG_HOME`). After that, commands just work. The key can change your data; add `--scope read` for a profile that can only look. `nexctl account whoami` shows who you're signed in as, and `nexctl account logout` clears the stored key.

If you'd rather not log in interactively — for a script, a cron job, or a third-party tool — create an **API key** instead, either from your [Profile](getting-started.md#your-account) in the web UI or with `nexctl account api-key generate`. A **read** key is safe to hand to something that only needs to look at your data; a **write** key can change it too. List and revoke keys with `nexctl account api-key list` / `revoke`.

You can point `nexctl` at more than one server using **profiles**: `nexctl profile add`, `nexctl profile list`, and `nexctl profile use <name>` switch between them, and `--profile <name>` targets one for a single command.

Most commands accept a few shared flags: `--json` for machine-readable output (good for piping into other tools), `-q`/`--quiet` for just the bare ids or values, and `-y` to skip confirmation prompts on destructive actions.

## The everyday commands

The groups you'll reach for mirror the web UI:

- **`nexctl game`** — your library: `list` (with filters, such as `--achievements-missing-max 0` for games at 100%, and `--sort achievement_pct`), `show`, `add`, `edit`, `acquire` (move a wishlist game into your library), `rm`, `cover set <game> <file>` and `cover rm <game>` for a [custom cover](library.md#custom-covers), plus `stats` and `filters` to see what you can filter on. `list` and `show` say whether a game's cover is `custom`, `igdb` or `none`, so you can find the games that need one.
- **`nexctl pool`** — [play-planning pools](planning.md): `list`, `show`, `create`, `edit`, `add`/`remove` games, `queue` and `reorder` to manage the order.
- **`nexctl tag`** — your [tags](library.md#tags): `list`, `create`, `rename`, `rm`.
- **`nexctl sync`** — [storefront sync](sync.md): `status`, `connect`/`disconnect` a storefront, `run` it, set its `config`, and `review`/`resolve`/`skip` the matches that need your attention.
- **`nexctl doctor`** — [Library health](library.md#library-health): a summary of every check, the games a check flags, and `apply`, `ignore` and `restore`.
- **`nexctl import`** and **`nexctl export`** — the same [import and export](import-export.md) flows: export your whole library to JSON or CSV, and import from a Nexorious export, another tracker's CSV, or a migration source.

You can also tune your own settings — deal region and notifications — with `nexctl config`. If you run the server, there are operator-only groups too (`admin`, `backup`), covered in the [Admin Guide](../admin/command-line.md#nexctl-the-api-client). `nexctl mcp` connects an AI chat or agent to your collection; see [Connecting AI chats and agents](ai-chats.md).

## Bootstrapping a fresh instance

These commands target the pre-authentication setup and migration zones, so they
do not need an API key. They resolve the server URL from `--url`, then the
current profile's stored URL, then the default (`http://localhost:8000`).

- `nexctl setup admin [--username U] [--password-stdin] [--login]` — create the
  first admin user on a fresh instance. Pending migrations are applied first.
  `--login` also logs in and stores an API key.
- `nexctl setup backups` — list on-disk backups available for restore.
- `nexctl setup restore --file PATH` — upload a backup archive and restore from it.
- `nexctl setup restore <name>` — restore from a named on-disk backup.
- `nexctl migrate` — apply pending migrations on a running server (the web
  migration UI's "Run migrations" button); `nexctl migrate status` shows state.

The container image has only the server in it, so run these from another machine
with `--url`. If the instance isn't reachable from there yet, see
[First run](../admin/first-run.md#an-instance-that-is-not-reachable-yet).
