# shellcheck shell=bash disable=SC2034 # the variables are used by the scripts that source this file
# Shared by the dev instance scripts in dev/ (docs/agents/dev-instance.md).
# Sourced, not run; expects the devenv shell's environment.

# The directory otel-lgtm's Prometheus reads scrape targets from: one file
# per running dev instance, shared by every worktree.
otel_targets_dir="${XDG_STATE_HOME:-$HOME/.local/state}/nexorious-dev/otel-targets"

base_url="http://localhost:$PORT"

# wait_healthy waits up to $1 seconds for this worktree's server to answer.
wait_healthy() {
  local deadline=$((SECONDS + $1))
  until curl -sf "$base_url/health" >/dev/null; do
    if ((SECONDS >= deadline)); then
      echo "the server on port $PORT did not answer within $1s" >&2
      return 1
    fi
    sleep 1
  done
}

# The fixture's admin account (dev/fixture.tar.gz), documented in
# docs/agents/dev-instance.md. Dev only: never a real password.
dev_admin_user="admin"
dev_admin_password="nexorious-dev"

# require_managed_server fails unless devenv's process manager runs this
# worktree's server (`devenv up -d`).
require_managed_server() {
  if ! devenv processes status nexorious >/dev/null 2>&1; then
    echo "the dev instance is not running: start it with 'devenv up -d' first" >&2
    return 1
  fi
}
