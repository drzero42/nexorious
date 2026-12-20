{ pkgs, lib, config, inputs, ... }:

let
  # The dev instance (docs/agents/dev-instance.md). A worktree under
  # .worktrees/ is named after its directory and gets its own app and Vite
  # ports, the same on every start; the main checkout keeps 8000 and 3000.
  # Each devenv root already has its own PostgreSQL cluster.
  root = config.devenv.root;
  inWorktree = baseNameOf (dirOf root) == ".worktrees";
  worktree = if inWorktree then baseNameOf root else "main";
  portOffset =
    if inWorktree
    then 1 + lib.mod (lib.fromHexString (builtins.substring 0 6 (builtins.hashString "sha256" worktree))) 899
    else 0;

  # The shared, opt-in observability stack (dev/otel.sh). Its Grafana is on
  # 4000, outside both instance port ranges (8000-8899, 3000-3899).
  # renovate: datasource=docker depName=docker.io/grafana/otel-lgtm
  otelLgtmImage = "docker.io/grafana/otel-lgtm:0.44.0";
in
{
  # https://devenv.sh/basics/
  env = {
    ENABLE_LSP_TOOL = 0; # Disable LSP for Claude Code
    CGO_ENABLED = 0;
    DB_ENCRYPTION_KEY = "dev-only-insecure-db-key-do-not-use-in-production";
    # The dev instance serves plain http, and a browser keeps a Secure cookie
    # over http only on localhost; without this a login from another device on
    # the LAN (a phone) silently fails.
    SESSION_COOKIE_SECURE = "false";
    # Bun's pgdriver doesn't read PGHOST/PGUSER like libpq, so the DSN names the
    # socket. The instance connects as the unprivileged app role, as production
    # does; the dev:db-role task makes it the owner of the database.
    DATABASE_URL = "postgresql://nexorious_app@/nexorious?host=${config.env.PGHOST}/.s.PGSQL.5432&sslmode=disable";
    NEXORIOUS_WORKTREE = worktree;
    PORT = toString config.processes.nexorious.ports.http.value;
    VITE_PORT = toString config.processes.vite.ports.http.value;
    # Read by ui/frontend/vite.config.ts: Vite proxies the API to this worktree's server.
    API_TARGET = "http://localhost:${toString config.processes.nexorious.ports.http.value}";
    OTEL_LGTM_IMAGE = otelLgtmImage;
    LEGENDARY_WORK_DIR = "${root}/.legendary-work";
  };

  # https://devenv.sh/packages/
  packages = with pkgs; [
    curl
    git
    gnumake
    golangci-lint
    imagemagick
    jq
    legendary-gl
    librsvg
    (callPackage ./nix/nile-patched.nix { })
    nodejs_26
    procps
  ];

  # https://devenv.sh/languages/
  languages = {
    go = {
      enable = true;
      package = pkgs.go_1_27;
    };
    nix = {
      enable = true;
    };
    typescript = {
      enable = true;
    };
  };

  # https://devenv.sh/services/
  services.postgres = {
    enable = true;
    package = pkgs.postgresql_19;
    initialDatabases = [{ name = "nexorious"; }];
  };

  # https://devenv.sh/processes/
  # strict_ports (devenv.yaml) makes a taken port fail the start and name it.
  processes = {
    nexorious = {
      exec = ''exec "$DEVENV_ROOT/dev/run-server.sh"'';
      ports.http.allocate = 8000 + portOffset;
      after = [ "dev:db-role" ];
      ready.exec = ''curl -sf "http://127.0.0.1:$PORT/health" >/dev/null'';
    };
    vite = {
      exec = ''
        cd "$DEVENV_ROOT/ui/frontend"
        # npm ci writes node_modules/.package-lock.json; reinstall when the lockfile is newer.
        [ node_modules/.package-lock.json -nt package-lock.json ] || npm ci
        exec npm run dev -- --port "$VITE_PORT" --strictPort
      '';
      ports.http.allocate = 3000 + portOffset;
    };
  };

  # https://devenv.sh/git-hooks/
  # The full test suites run at `git push` (pre-push) so quick commits stay
  # fast; the lighter format/lint/build checks are handled by Claude Code hooks
  # (.claude/hooks/). These install/refresh whenever the devenv shell is
  # re-entered, and each is scoped to run only when its files are in the push.
  git-hooks.hooks = {
    go-lint = {
      enable = true;
      name = "golangci-lint run";
      entry = "golangci-lint run";
      types = [ "go" ];
      pass_filenames = false;
      stages = [ "pre-push" ];
    };
    go-test = {
      enable = true;
      name = "go test ./...";
      entry = "go test -timeout 600s ./...";
      types = [ "go" ];
      pass_filenames = false;
      stages = [ "pre-push" ];
    };
    frontend-check = {
      enable = true;
      name = "frontend check + knip + test";
      entry = "bash -c 'cd ui/frontend && npm run check && npm run knip && npm run test'";
      files = "^ui/frontend/";
      pass_filenames = false;
      stages = [ "pre-push" ];
    };
  };

  # https://devenv.sh/tasks/
  tasks = {
    # Every worktree shares .git/hooks, and the installed hooks name the
    # installing root's .pre-commit-config.yaml. A worktree installing them
    # would leave every push failing once it is removed, so only the main
    # checkout installs them; a push from a worktree runs those.
    "devenv:git-hooks:install".exec = lib.mkIf inWorktree (lib.mkForce ''
      echo "git hooks: not installed from a worktree; the main checkout's devenv shell installs them for all worktrees"
    '');

    "db:stop" = {
      description = "Stop PostgreSQL without wiping data (workaround for devenv not killing postgres on Ctrl+C)";
      exec = ''
        PG_DATA="$DEVENV_STATE/postgres"
        if pg_ctl stop -D "$PG_DATA" -m fast 2>/dev/null; then
          echo "PostgreSQL stopped."
        else
          # Ctrl+C can leave postgres fully orphaned (no PID file, no socket).
          # The postmaster is always the oldest (lowest PID) postgres process,
          # since it starts before forking its workers.
          PG_PID=$(pgrep -o postgres 2>/dev/null)
          if [ -n "$PG_PID" ]; then
            kill -INT "$PG_PID"
            while kill -0 "$PG_PID" 2>/dev/null; do sleep 0.1; done
            echo "PostgreSQL stopped (via signal)."
          else
            echo "Could not find postgres process." >&2
            exit 1
          fi
        fi
      '';
    };

    "dev:db-role" = {
      description = "Make the app role (DATABASE_URL) an unprivileged owner of the dev database";
      exec = ''
        cd "$DEVENV_ROOT"
        make build
        DB_ADMIN_USER="$USER" ./nexorious ensure-db-role
      '';
      after = [ "devenv:processes:postgres" ];
    };

    "dev:reset" = {
      description = "Reset the dev database to the committed fixture (dev/fixture.tar.gz) through the running server";
      exec = ''exec "$DEVENV_ROOT/dev/reset.sh"'';
    };

    "dev:fixture" = {
      description = "Regenerate dev/fixture.tar.gz: reset, migrate, back up, replace the committed file";
      exec = ''exec "$DEVENV_ROOT/dev/fixture.sh"'';
    };

    "otel:up" = {
      description = "Start the shared otel-lgtm container (Grafana on http://localhost:4000); needs Docker";
      exec = ''exec "$DEVENV_ROOT/dev/otel.sh" up'';
    };

    "otel:down" = {
      description = "Stop and remove the shared otel-lgtm container";
      exec = ''exec "$DEVENV_ROOT/dev/otel.sh" down'';
    };

    "db:wipe" = {
      description = "Stop PostgreSQL, delete the entire cluster, and prompt to restart (re-triggers initialDatabases on next devenv up)";
      exec = ''
        pg_ctl stop -D "$DEVENV_STATE/postgres" -m fast 2>/dev/null || true
        rm -rf "$DEVENV_STATE/postgres"
        echo "Cluster wiped. Run 'devenv up' to recreate it."
      '';
    };
  };

  # See full reference at https://devenv.sh/reference/options/
  dotenv.disableHint = true;
}
