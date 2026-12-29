---
sidebar:
  order: 9
---

# First run

1. **Apply migrations.** The database schema is created and updated by migrations. By default the running server (`serve`) never applies them itself — it's a separate step — but how that step happens depends on how you deploy:
   - **Helm** runs it for you: the chart's `migrate` initContainer applies anything pending before the server starts, so there's nothing manual to do (see [Kubernetes / Helm](helm.md)).
   - **Single-binary or single-container setups** can opt in with `nexorious serve --migrate`: one command that applies anything pending and then serves, with no extra orchestration. It waits up to 30 seconds for the database to become reachable, and if migrations fail the server refuses to start rather than run against a broken schema. With no pending migrations it's a no-op, so the flag is safe to leave on permanently.
   - **Otherwise**, you run it yourself — either from the command line with `nexorious migrate` (and `nexorious migrate status` to preview what's pending), or through the web UI: when the server comes up against a schema that's behind, it holds back the normal interface and serves a migration page at `/migrate`, where you click to run them and watch live progress.

   Until the schema is up to date, the server gates every route other than the migration page.

   For a package install you'll have set `DATABASE_URL` and run `systemctl enable --now nexorious` (see [Native packages](native-packages.md)); from there migrations work the same as any other deployment — `nexorious migrate` on the host, or the `/migrate` page the running service serves.

2. **Create the first admin.** With no users yet, opening the site prompts you to create the first account, which is automatically an admin. You can also create it with `nexctl setup admin` — handy for scripted or headless installs. `nexctl` ships inside the container image, so you can run it via `kubectl exec`/`docker exec` on a fresh instance.

3. **Configure IGDB.** Set `IGDB_CLIENT_ID` and `IGDB_CLIENT_SECRET` as part of your configuration, ideally before the first start — see [Setting up IGDB credentials](igdb.md) for how to obtain them. The app shows a banner while IGDB is unconfigured or its credentials are rejected, so an instance still runs without them; you just can't search or add games until they're set. IGDB is configured through these environment variables, not in the web interface, and they're read at startup — so if you add or change them on an already-running server, restart it to pick up the change.

After that, users sign in and use the app as described in the [User Guide](../user/index.md). Each user connects their own storefront sync accounts — there's nothing server-wide to set up for sync.
