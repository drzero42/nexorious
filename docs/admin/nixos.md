---
sidebar:
  order: 6
---

# NixOS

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

When the module's default moves to a new major version and the machine has a cluster of an older one but none for the new default, PostgreSQL does not start: the module refuses it rather than create a new, empty database, and the data is untouched. The PostgreSQL log (`journalctl -u postgresql`) names the cluster it found. Set `services.postgresql.package` to that cluster's version (e.g. `pkgs.postgresql_18`) to keep running on it, or upgrade it (see [On NixOS](upgrading-postgresql.md#on-nixos) under upgrading PostgreSQL). The module checks only while it chooses the server: once you set the option, or point `services.postgresql.dataDir` somewhere else, it leaves PostgreSQL alone.

With an external database, set `database.clientPackage` to its version, e.g. `pkgs.postgresql_17`; without it, backup and restore use the 19 client and fail on another server. The package on its own ships the 19 client; `nexorious.override { postgresqlClient = pkgs.postgresql_18; }` builds it with another.
