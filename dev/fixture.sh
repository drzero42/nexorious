#!/usr/bin/env bash
# The dev:fixture task: regenerates dev/fixture.tar.gz. It resets to the
# current fixture, which migrates it to the newest migration, takes a backup and
# replaces the committed file. Run it before a change moves the restore
# baseline (MinRestorableMigration) past the fixture, while the old fixture can
# still be restored; internal/migrate's fixture test fails once it cannot.
set -euo pipefail
cd "$DEVENV_ROOT"
. dev/lib.sh

dev/reset.sh

# Only the session taken below goes into the fixture, not those of earlier
# regenerations (dev-only: psql connects as the cluster's superuser).
psql -q -d nexorious -c 'DELETE FROM user_sessions; DELETE FROM login_failures;'

# A session rather than an API key: nexctl's login would name its key after
# this machine, and the key would end up in the fixture.
jar=$(mktemp)
trap 'rm -f "$jar"' EXIT
jq -n --arg u "$dev_admin_user" --arg p "$dev_admin_password" '{username: $u, password: $p}' |
  curl -sf -c "$jar" -H 'Content-Type: application/json' --data-binary @- "$base_url/api/auth/login" >/dev/null
id=$(curl -sf -b "$jar" -X POST "$base_url/api/admin/backups" | jq -er .backup_id)
curl -sf -b "$jar" -o dev/fixture.tar.gz "$base_url/api/admin/backups/$id/download"
curl -sf -b "$jar" -X DELETE "$base_url/api/admin/backups/$id" >/dev/null
curl -sf -b "$jar" -X POST "$base_url/api/auth/logout" >/dev/null
echo "Wrote dev/fixture.tar.gz; commit it."
