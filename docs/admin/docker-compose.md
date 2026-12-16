---
sidebar:
  order: 3
---

# Docker Compose

The quickest route to a production-like setup uses the published container image and a database, wired together:

```bash
cd deploy/docker
cp .env.example .env   # fill in DB_ENCRYPTION_KEY, IGDB_CLIENT_ID, IGDB_CLIENT_SECRET, POSTGRES_PASSWORD
docker compose up -d
```

On the first launch the app serves the migration page until you apply the schema (see [First run](first-run.md)); you can also run the migration as a one-shot with `docker compose run --rm app migrate`. Before the app starts, a one-shot `db-role` service makes the app's own non-superuser database role (see [Database role](database-role.md)). The compose file provisions a `nexorious_storage` volume at `/app/storage` (with backups under `/app/storage/backups`), so uploads and backups survive a `docker compose down` and recreate; only `docker compose down -v` removes it.
