#!/usr/bin/env bash
# The dev:reset task: resets this worktree's dev database to the committed
# fixture. The app has no offline restore, so this goes through the running
# server as an admin would: stop the server, recreate the database, ensure the
# app role, migrate, start the server, restore the fixture through the setup
# restore, wait for the restart every restore ends with, and migrate again,
# because the fixture may be older than the newest migration.
set -euo pipefail
cd "$DEVENV_ROOT"
. dev/lib.sh
require_managed_server

make build
devenv processes stop nexorious || true
if curl -sf "$base_url/health" >/dev/null; then
  echo "something still answers on port $PORT after stopping the server" >&2
  exit 1
fi

dropdb --if-exists --force nexorious
createdb nexorious
DB_ADMIN_USER="$USER" ./nexorious ensure-db-role
./nexorious migrate

devenv processes start nexorious
wait_healthy 300
./nexctl setup restore --file dev/fixture.tar.gz --yes --url "$base_url"
./nexorious migrate
echo "Reset done: log in at $base_url as $dev_admin_user / $dev_admin_password"
