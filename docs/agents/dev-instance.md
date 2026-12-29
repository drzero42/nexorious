# Running a dev instance

Every checkout and worktree runs its own instance of Nexorious from devenv: its own PostgreSQL cluster (in the root's `.devenv/state`), its own server and its own Vite dev server. Instances in different worktrees run side by side and never share data. Run everything below from inside the worktree's devenv shell.

## Ports

| Variable | What | Main checkout | A worktree in `.worktrees/<name>` |
|---|---|---|---|
| `PORT` | the server (API, embedded SPA, `/metrics`) | 8000 | 8001–8899 |
| `VITE_PORT` | the Vite dev server (hot reload, proxies the API to `PORT`) | 3000 | 3001–3899 |

Only a worktree under `.worktrees/` counts as one: a checkout anywhere else gets the main checkout's ports and name, and collides with it. A worktree's ports come from its name and are the same on every start. Read them from the shell (`echo $PORT $VITE_PORT`), never guess. `NEXORIOUS_WORKTREE` holds the name (`main` for the main checkout). If a port is already taken, `devenv up` fails and names it; it never moves to another port. Stop whatever holds the port, or work in another worktree.

## Start and stop

```bash
devenv up -d                         # PostgreSQL, the server and Vite, in the background
devenv processes list                # status and ports
devenv processes logs nexorious      # server log (also: vite, postgres)
devenv processes restart nexorious   # rebuild (make build) and restart after a Go change
devenv processes down                # stop everything
```

The server process (`dev/run-server.sh`) runs `make build`, then `nexorious serve --migrate`, so a pending migration is applied on start. Before it starts, the `dev:db-role` task makes the app role `nexorious_app` an unprivileged owner of the database, as production does; `DATABASE_URL` in the shell names that role. Frontend changes need no restart: Vite reloads them.

## Waiting for the server

After a start or restart, the server is up once `devenv processes status nexorious` shows `Phase: ready`; devenv's readiness probe checks `/health` for it. To check by hand, `curl -sf "http://localhost:$PORT/health"`. The health endpoint is at the root, not under `/api`: `/api/health` does not exist and never answers 200, so a wait loop on it runs until its timeout.

## Reset and log in

The dev database is disposable and may be reset at any time; never keep anything in it you need.

```bash
devenv tasks run dev:reset
```

This needs the instance running (`devenv up -d`). It waits up to five minutes for the server process to be `ready`, and fails without touching the database if the instance is not running, the server is stopped or never gets ready, or it cannot be stopped. Then it stops the server, drops and recreates the database, ensures the role, migrates, starts the server, restores the committed fixture `dev/fixture.tar.gz` through the setup restore, waits for the restart that ends every restore, and migrates again.

After a reset, log in as **`admin`** / **`nexorious-dev`** (a dev-only password). The fixture holds a small sample library (games with their IGDB metadata and cover art, tags, a pool, a wishlist entry) and no storefront sign-in. If you are locked out of an admin account, stop the server and run `./nexorious reset-password`.

nexctl stores its login in one config file shared by all worktrees, so log in under a profile of your own:

```bash
nexctl --profile "dev-$NEXORIOUS_WORKTREE" account login --url "http://localhost:$PORT" --username admin
nexctl --profile "dev-$NEXORIOUS_WORKTREE" game list
```

## Driving the UI with Playwright

Open `http://localhost:$VITE_PORT` (Vite serves the current source; the embedded SPA on `PORT` is only as fresh as the last `make frontend`). Log in through the form with the fixture admin, then navigate as a user would. Reset first if an earlier session left the data in a state you did not intend.

## IGDB credentials

IGDB credentials are optional secrets in `secretspec.toml`. With a secretspec provider configured (`secretspec config global init`, then `secretspec set IGDB_CLIENT_ID` and `secretspec set IGDB_CLIENT_SECRET`), the server process starts with them through `secretspec run`; the shell and other commands never see them. Without a provider the server starts without them, and game search and metadata enrichment are unavailable. The server also loads a `.env` in the checkout root, which never overrides a variable devenv sets; if one holds IGDB credentials, the server uses them even without a provider.

To ask IGDB something yourself (a count, a lookup the task needs), put the requests in a script that reads `IGDB_CLIENT_ID` and `IGDB_CLIENT_SECRET` from its environment, and run it from the checkout root with a reason, which secretspec requires:

```bash
SECRETSPEC_REASON="count IGDB store records for #2126" secretspec run -- ./my-lookup.sh
```

So an unset variable in the shell does not mean there are no credentials: check with `secretspec check` before saying so.

Never read, print or log a secret value: do not run `secretspec get`, and do not inspect the server process's environment.

## Observability (opt-in, needs Docker)

```bash
devenv tasks run otel:up     # one shared otel-lgtm for every worktree
devenv tasks run otel:down
```

Grafana is at http://localhost:4000 (anonymous admin) and provisions the committed dashboard `deploy/observability/nexorious-dashboard.json`. An instance sends traces to otel-lgtm only if it was running when the server started, so restart the server (`devenv processes restart nexorious`) after `otel:up`. Its Prometheus scrapes the `/metrics` of every running instance.

Each instance is labelled with its worktree name: its traces have service name `nexorious-<worktree>`, its metrics the label `worktree`. The dashboard has no instance filter, so its panels sum over all running instances; filter by worktree in Explore.

## The fixture

`internal/migrate`'s `TestDevFixtureIsRestorable` fails when the fixture's migration version is outside the window the binary can restore (`MinRestorableMigration` up to the newest migration). Before a change moves the restore baseline past the fixture, while the old one can still be restored, regenerate it and commit the result:

```bash
devenv tasks run dev:fixture   # reset, migrate, back up, replace dev/fixture.tar.gz
```
