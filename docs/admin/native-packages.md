---
sidebar:
  order: 4
---

# Native packages (Debian/Ubuntu, RHEL/Fedora/Rocky)

For Debian/Ubuntu and RHEL/Fedora/Rocky hosts there are native `.deb` and `.rpm` packages on each [GitHub Release](https://github.com/drzero42/nexorious/releases), for `amd64` and `arm64`. They install the binary, a systemd service, a dedicated `nexorious` user, and a managed config file — no hand-wiring.

```bash
# Pick the file matching your distro and architecture from the Release, then:
# Verify it against the release checksums (optional but recommended):
sha256sum -c sha256sums.txt --ignore-missing

# Debian / Ubuntu:
sudo apt install ./nexorious_X.Y.Z_amd64.deb

# RHEL / Fedora / Rocky:
sudo dnf install ./nexorious-X.Y.Z.x86_64.rpm
```

Each release's packages are built and install-checked on Debian 13 and Rocky Linux 10. That is what is tested, not a list of supported distributions.

The package depends on some PostgreSQL client tools (`postgresql-client` on Debian/Ubuntu, any `postgresqlNN` on RHEL-family), which your package manager pulls in automatically. Backup and restore need the client of your database server's major version, so install that one if it isn't the one pulled in; see [PostgreSQL versions](postgresql-versions.md). It installs config to `/etc/nexorious/nexorious.env`, presets `STORAGE_PATH`/`BACKUP_PATH` to `/var/lib/nexorious`, and **auto-generates `DB_ENCRYPTION_KEY` on first install**.

After installing, set your database connection and start the service:

```bash
sudo nano /etc/nexorious/nexorious.env   # set DATABASE_URL
sudo systemctl enable --now nexorious
```

The service is not started automatically on install — it idles on the "database unavailable" page until `DATABASE_URL` is set, so you enable it once you've configured it (see [First run](first-run.md)). Logs go to the journal: `journalctl -u nexorious -f`.
