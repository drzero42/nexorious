---
sidebar:
  order: 15
---

# Database role

Nexorious connects to PostgreSQL as the role in `DATABASE_URL`. A PostgreSQL superuser can run programs on the database host from plain SQL (`COPY … TO PROGRAM`), so if Nexorious connects as one, a flaw in Nexorious could let someone run commands there. The same goes for a role in `pg_execute_server_program` or `pg_write_server_files`. Nexorious needs none of that: a plain role that owns its database is enough, migrations included.

When Nexorious is connected as such a role, it logs a warning at startup, and admins see a banner in the web interface until it's fixed.

How each deployment handles it:

- **Docker Compose and the Helm chart's bundled PostgreSQL** — the official `postgres` image creates `POSTGRES_USER` (`nexorious`) as a superuser. Nexorious keeps that role for administration only. Before every start, `nexorious ensure-db-role` (the Compose `db-role` service, or the chart's `db-role` initContainer) connects as it and makes `nexorious_app` a non-superuser role that owns the database and everything in it. The app connects as `nexorious_app`, with the same `POSTGRES_PASSWORD`. Existing installs are taken over the same way on their first start after upgrading, with no manual steps. In the Helm chart the role name is `nexorious.postgresql.appUsername`.
- **NixOS module** — its local database already uses a plain owner role.
- **The Helm chart's CloudNativePG option** (`cnpg.enabled`) — CloudNativePG creates `nexorious_app` as a plain role that owns the database, and the chart connects with the cluster's `-app` Secret. Nothing to do.
- **Your own PostgreSQL** (including a CloudNativePG cluster you created yourself) — give Nexorious a role that owns its database and is not a superuser. With CloudNativePG, use the cluster's `-app` Secret, not `-superuser`.

`nexorious_app` shares its password with the `nexorious` superuser. SQL that Nexorious runs can't use that, but anyone holding the app's credentials could also log in as the superuser. To keep them apart, give the superuser its own password, or clear it so it can only log in from inside the database container:

```bash
docker compose exec db psql -U nexorious -c "ALTER ROLE nexorious PASSWORD NULL"
# Helm, for a release named nexorious (`kubectl get pods` shows the database pod in yours):
# kubectl exec -it nexorious-postgresql-0 -- psql -U nexorious -c "ALTER ROLE nexorious PASSWORD NULL"
```

If you change `POSTGRES_PASSWORD` later, `ensure-db-role` updates `nexorious_app`'s password on the next start; the superuser's password is yours to manage.

## Fixing the database role warning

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
