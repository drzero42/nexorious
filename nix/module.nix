# nix/module.nix — NixOS module for Nexorious.
# See the NixOS installation section in README.md for usage examples and options.
{ config, lib, pkgs, options, ... }:

let
  inherit (lib)
    literalExpression
    mkEnableOption
    mkIf
    mkOption
    mkPackageOption
    optional
    optionalAttrs
    types;

  cfg = config.services.nexorious;
  pgCfg = config.services.postgresql;

  # The server the module gives a local database when the admin has not set
  # services.postgresql.package (see services.postgresql below).
  defaultServer = pkgs.postgresql_19;
  defaultServerPrio = 900;
  usesDefaultServer =
    options.services.postgresql.package.highestPrio == defaultServerPrio;
in
{
  options.services.nexorious = {
    enable = mkEnableOption "Nexorious self-hosted game collection manager";

    package = mkPackageOption pkgs "nexorious" { };

    port = mkOption {
      type = types.port;
      default = 8000;
      description = ''
        TCP port Nexorious listens on.
      '';
      example = 3000;
    };

    database = {
      createLocally = mkOption {
        type = types.bool;
        default = true;
        description = ''
          Create and manage a local PostgreSQL database automatically.

          When enabled, `services.postgresql` is configured with the
          `nexorious` user and database, and the service connects via
          the PostgreSQL Unix socket (`/run/postgresql`) using peer
          authentication — no database password is needed in
          `environmentFile`.

          Set to `false` to supply `DATABASE_URL` via `environmentFile`.
        '';
      };

      name = mkOption {
        type = types.str;
        default = "nexorious";
        description = "PostgreSQL database name. Used when `database.createLocally` is `true`.";
      };

      clientPackage = mkOption {
        type = types.package;
        default =
          if cfg.database.createLocally
          then config.services.postgresql.package
          else pkgs.postgresql_19;
        defaultText = literalExpression ''
          if config.services.nexorious.database.createLocally
          then config.services.postgresql.package
          else pkgs.postgresql_19
        '';
        description = ''
          PostgreSQL package whose `pg_dump` and `psql` back up and restore
          the database. They must be of the database server's major version.
          With `database.createLocally` it follows the local server
          (`services.postgresql.package`, PostgreSQL 19 unless you set it);
          with an external database, set it to the server's version, e.g.
          `pkgs.postgresql_17`.
        '';
        example = literalExpression "pkgs.postgresql_17";
      };
    };

    storagePath = mkOption {
      type = types.str;
      default = "/var/lib/nexorious/storage";
      description = ''
        Directory where Nexorious stores uploaded files and internal data.
        Created automatically with ownership `nexorious:nexorious`.
      '';
    };

    backupPath = mkOption {
      type = types.str;
      default = "/var/lib/nexorious/storage/backups";
      description = ''
        Directory where Nexorious writes database backup files.
        Created automatically with ownership `nexorious:nexorious`.
      '';
    };

    workerCount = mkOption {
      type = types.ints.positive;
      default = 4;
      description = ''
        Number of River background job workers.
        Increase for hosts with many concurrent sync jobs.
      '';
      example = 8;
    };

    logLevel = mkOption {
      type = types.enum [ "debug" "info" "warn" "error" ];
      default = "info";
      description = "Log verbosity. Use `debug` to troubleshoot sync or migration issues.";
    };

    trustedProxies = mkOption {
      type = types.listOf types.str;
      default = [ ];
      example = [ "127.0.0.1" "::1" ];
      description = ''
        Reverse proxies whose `X-Forwarded-For` Nexorious believes, as
        addresses or CIDR ranges (`TRUSTED_PROXIES`). Behind a proxy that is
        not listed, every user shares the proxy's address for the login
        attempt limit.
      '';
    };

    mcp.enable = mkOption {
      type = types.bool;
      default = true;
      description = ''
        Serve MCP for AI chats and agents at `POST /api/mcp`
        (Bearer API key only). When `false`, the endpoint is not registered.
      '';
    };

    environmentFile = mkOption {
      type = types.nullOr types.path;
      default = null;
      description = ''
        Path to a file of `KEY=value` lines loaded into the systemd
        service environment. The file must be readable by the
        `nexorious` system user (mode 0400, owner root is fine — systemd
        reads it before dropping privileges).

        **Required variables:**

        - `DB_ENCRYPTION_KEY` — random secret for at-rest credential
          encryption. Generate with `openssl rand -base64 32`.
        - `IGDB_CLIENT_ID`, `IGDB_CLIENT_SECRET` — Twitch/IGDB API
          credentials for game metadata enrichment. Obtain at
          <https://dev.twitch.tv/console>.

        When `database.createLocally` is `false`, also add:
        - `DATABASE_URL` — full PostgreSQL connection URL.

        Compatible with sops-nix, agenix, and plain files.
      '';
      example = "/run/secrets/nexorious.env";
    };

    settings = mkOption {
      type = types.attrsOf types.str;
      default = { };
      description = ''
        Additional environment variables merged into the service
        environment. Use as an escape hatch for settings not covered
        by the module options.

        Do not put secrets here — values are world-readable in the Nix
        store. Use `environmentFile` for anything sensitive.
      '';
      example = literalExpression ''
        {
          CORS_ORIGINS = "https://nexorious.example.com";
          METADATA_REFRESH_INTERVAL = "12h";
        }
      '';
    };
  };

  config = mkIf cfg.enable {
    users.users.nexorious = {
      isSystemUser = true;
      group = "nexorious";
      home = "/var/lib/nexorious";
      description = "Nexorious service user";
    };

    users.groups.nexorious = { };

    services.postgresql = mkIf cfg.database.createLocally {
      enable = true;
      # 19 unless the admin sets services.postgresql.package. Not mkDefault:
      # nixpkgs sets that from stateVersion itself, and the two would clash.
      package = lib.mkOverride defaultServerPrio defaultServer;
      ensureUsers = [
        {
          name = "nexorious";
          ensureDBOwnership = true;
        }
      ];
      ensureDatabases = [ cfg.database.name ];
    };

    # When the module's default server moves to a new major version, a machine
    # whose cluster is of an older one would otherwise start on a new, empty
    # database. Refuse to start PostgreSQL instead, before nixpkgs' preStart
    # runs initdb, until the admin sets services.postgresql.package. The data
    # is untouched. systemd creates the default's data directory before
    # preStart runs, so the test is for PG_VERSION, not for the directory.
    systemd.services.postgresql.preStart =
      mkIf (cfg.database.createLocally && usesDefaultServer
            && pgCfg.dataDir == "/var/lib/postgresql/${pgCfg.package.psqlSchema}")
        (let major = lib.versions.major pgCfg.package.version; in lib.mkBefore ''
          if ! test -e ${pgCfg.dataDir}/PG_VERSION; then
            # The newest older cluster is the one the install ran on.
            old=
            for f in /var/lib/postgresql/*/PG_VERSION; do
              test -e "$f" || continue
              v=$(cat "$f")
              if [ "''${v%%.*}" -lt ${major} ] && { [ -z "$old" ] || [ "''${v%%.*}" -gt "''${old%%.*}" ]; }; then
                old=$v
              fi
            done
            if [ -n "$old" ]; then
              echo "nexorious: found a PostgreSQL $old cluster in /var/lib/postgresql/$old, but none for PostgreSQL ${major}, the Nexorious module's default." >&2
              echo "nexorious: refusing to start PostgreSQL, which would create a new, empty database. The data is untouched." >&2
              echo "nexorious: set services.postgresql.package to the cluster's version (e.g. pkgs.postgresql_$old) to keep it, or upgrade the cluster first; see \"Upgrading PostgreSQL to a new major version\" in the Nexorious admin guide." >&2
              exit 1
            fi
          fi
        '');

    systemd.tmpfiles.rules = [
      "d ${cfg.storagePath}              0750 nexorious nexorious -"
      "d ${cfg.backupPath}               0750 nexorious nexorious -"
      "d /var/lib/nexorious/legendary    0750 nexorious nexorious -"
    ];

    systemd.services.nexorious = {
      description = "Nexorious game collection manager";
      wantedBy = [ "multi-user.target" ];
      after = [ "network.target" ]
        ++ optional cfg.database.createLocally "postgresql.service";
      requires = optional cfg.database.createLocally "postgresql.service";

      environment = {
        PORT               = toString cfg.port;
        LOG_LEVEL          = cfg.logLevel;
        STORAGE_PATH       = cfg.storagePath;
        BACKUP_PATH        = cfg.backupPath;
        WORKER_COUNT       = toString cfg.workerCount;
        MCP_ENABLED        = lib.boolToString cfg.mcp.enable;
        LEGENDARY_WORK_DIR = "/var/lib/nexorious/legendary";
        # Searched before the package's own client on PATH (#1402).
        PG_CLIENT_PATH     = "${cfg.database.clientPackage}/bin";
      }
      // optionalAttrs (cfg.trustedProxies != [ ]) {
        TRUSTED_PROXIES = lib.concatStringsSep "," cfg.trustedProxies;
      }
      // optionalAttrs cfg.database.createLocally {
        # bun's pgdriver uses the `host` value verbatim as the socket address (it
        # does not append `/.s.PGSQL.<port>` like pgx does), so emit the full socket
        # file path. bun connects to the socket directly; pgx strips the trailing
        # `/.s.PGSQL.<port>` and re-appends it, so both drivers agree. See issue #720.
        DATABASE_URL =
          "postgresql://nexorious@/${cfg.database.name}?host=/run/postgresql/.s.PGSQL.${toString config.services.postgresql.settings.port}&sslmode=disable";
      }
      // cfg.settings;

      serviceConfig = {
        User               = "nexorious";
        Group              = "nexorious";
        StateDirectory     = "nexorious";
        StateDirectoryMode = "0750";
        ExecStart          = "${cfg.package}/bin/nexorious serve";
        Restart            = "on-failure";
        RestartSec         = "5s";
      } // optionalAttrs (cfg.environmentFile != null) {
        EnvironmentFile = cfg.environmentFile;
      };
    };
  };
}
