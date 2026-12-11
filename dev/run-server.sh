#!/usr/bin/env bash
# The devenv `nexorious` process: builds the binaries and runs this worktree's
# server, migrating a pending schema first.
#
# IGDB credentials come from secretspec (secretspec.toml) and reach only the
# server process. Without a secretspec provider the server starts without them,
# unless a .env in the checkout root sets them (the server loads it).
# Traces go to otel-lgtm when it is running at start; its Prometheus scrapes
# this instance through a target file named after the worktree.
set -euo pipefail
cd "$DEVENV_ROOT"
. dev/lib.sh

make build

export OTEL_SERVICE_NAME="nexorious-$NEXORIOUS_WORKTREE"
if (exec 3<>/dev/tcp/127.0.0.1/4318) 2>/dev/null; then
  export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
fi

mkdir -p "$otel_targets_dir"
target="$otel_targets_dir/$NEXORIOUS_WORKTREE.json"
printf '[{"targets":["host.docker.internal:%s"],"labels":{"worktree":"%s"}}]\n' \
  "$PORT" "$NEXORIOUS_WORKTREE" >"$target"
trap 'rm -f "$target"' EXIT

export SECRETSPEC_REASON="start the Nexorious dev server"
run=(secretspec run --)
if ! out=$(secretspec check </dev/null 2>&1); then
  printf 'secretspec check failed, so the server starts without secrets from secretspec:\n%s\n' "$out" >&2
  run=()
fi

# Not exec'd, so the trap above removes the target file when the server stops.
"${run[@]}" ./nexorious serve --migrate &
pid=$!
trap 'kill -TERM "$pid" 2>/dev/null' TERM INT
set +e
wait "$pid"
rc=$?
# A trapped signal interrupts wait; wait again for the server's own exit.
if kill -0 "$pid" 2>/dev/null; then
  wait "$pid"
  rc=$?
fi
exit "$rc"
