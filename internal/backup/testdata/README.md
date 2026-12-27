# Backup test data

`seed.sql` holds the rows the backup tests carry through a backup and a restore.

`v1-pg_dump-17.tar.gz`, `-18` and `-19` are version 1 backups: Nexorious 0.119.0 took them of a
database holding `seed.sql`, with the `pg_dump` of each version the container image has shipped,
on a server of the same version. Nothing can write such a backup any more, so they are never
regenerated. They go when version 1 backups fall out of the restore window.
