---
sidebar:
  order: 7
---

# Single binary

On Debian/Ubuntu or RHEL/Fedora/Rocky, prefer the [native packages](native-packages.md) — they wire up the service, user, and config for you. For other distributions, or just to try it out, you can build and run the binary directly next to a PostgreSQL instance. Build it (`make`), set at least the [database connection and `DB_ENCRYPTION_KEY`](configuration.md), and start it:

```bash
export DATABASE_URL="postgres://user:password@host:5432/nexorious"
export DB_ENCRYPTION_KEY="$(openssl rand -base64 32)"
./nexorious serve
```

On the first start it detects the pending schema and serves the migration page instead of the app; apply the migrations from there, run `./nexorious migrate` first, or start with `./nexorious serve --migrate` to do both in one go (see [First run](first-run.md)). After that it serves on `PORT` (default 8000). Building from source is covered in the [Development Guide](../../DEV.md).

Note that the in-app backup and restore feature shells out to `pg_dump` and `psql`, so install the PostgreSQL client tools of your database server's major version on the host if you want it; see [PostgreSQL versions](postgresql-versions.md).
