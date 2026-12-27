---
sidebar:
  order: 2
---

# PostgreSQL versions

**Which servers Nexorious runs on.** PostgreSQL 15 or newer, on every deployment. Everything works on each of them, [backup and restore](backups.md) included, with no PostgreSQL client tools installed. Nexorious does not start on PostgreSQL 14 or older.

On an older server Nexorious creates nothing in the database, with or without `serve --migrate`. The server shows a **PostgreSQL Version Not Supported** page naming the server's version, and `/health` reports the status `db_version_unsupported`. `nexorious migrate` exits with an error naming the version, which on Helm keeps the pod in its init phase (see [When a restore did not finish](backups.md#when-a-restore-did-not-finish) for where to look). `nexorious migrate status` prints `state=db_version_unsupported` and the version, and changes nothing. Upgrade the database server to PostgreSQL 15 or newer; a running server notices within seconds, without a restart, and then offers the migration page. A server started with `serve --migrate` does not migrate at that point: run the migrations from the page, or restart it.

A database that an earlier Nexorious release tried to migrate on PostgreSQL 14 or older may be left with its first migration recorded as applied although none of its tables exist. Upgrade the server first, then drop and recreate the database; see [A database left with false migration entries](upgrading.md#a-database-left-with-false-migration-entries).

**Moving between versions.** A backup restores into any PostgreSQL version Nexorious runs on, whichever version it was taken on. That is the way to a new major version, and back to an older one.

The databases the Docker Compose file, the Helm chart (bundled or CloudNativePG) and the NixOS module bring along start on PostgreSQL 19 on a new install. An existing database stays on its version; see **Who upgrades the database** below.

**The minimum can change with any release.** The release notes say when it does; the app gives no warning in advance. What you see when it happens, and what to do: [Upgrades and versioning](upgrading.md).

**Who upgrades the database.** The major version of your database is yours to change: a Nexorious release never upgrades it. An existing database stays on its version until you upgrade it, also when a release moves the version a bundled database starts with on a new install.

| Deployment | Who upgrades PostgreSQL to a new major version |
|---|---|
| Docker Compose (the bundled `db` service) | You |
| Helm, bundled StatefulSet | You |
| Helm, CloudNativePG | You, by setting `cnpg.imageName` to an image of a newer major version on the same Debian release; the CloudNativePG operator then upgrades the database. A chart upgrade keeps the image your cluster runs on; with Argo CD or `helm template`, set `cnpg.imageName` yourself (see [the chart README](../../deploy/helm/README.md#the-postgresql-image)). |
| NixOS module | You, by setting `services.postgresql.package` |
| External database, native packages, single binary | You |

How: [Upgrading PostgreSQL to a new major version](upgrading-postgresql.md).

**What CI tests.** The test suite runs against one PostgreSQL version, 19 today. A separate test takes a backup on the oldest version Nexorious runs on and restores it into the newest, and the other way round.
