#!/usr/bin/env bash
# The otel:up and otel:down tasks: one shared otel-lgtm container (Grafana,
# Tempo, Prometheus, Loki) for every running dev instance. Instances push traces
# to its OTLP port; its Prometheus scrapes their /metrics through the target
# files in $otel_targets_dir. Grafana is on port 4000.
set -euo pipefail
cd "$DEVENV_ROOT"
. dev/lib.sh

name=nexorious-dev-otel-lgtm

case "${1:-}" in
up)
  if docker container inspect "$name" >/dev/null 2>&1; then
    echo "$name is already running; 'devenv tasks run otel:down' first to recreate it"
    exit 0
  fi
  mkdir -p "$otel_targets_dir"
  docker run -d --rm --name "$name" \
    --add-host=host.docker.internal:host-gateway \
    -p 4000:3000 -p 4317:4317 -p 4318:4318 \
    -v "$DEVENV_ROOT/dev/otel-lgtm/prometheus.yaml:/otel-lgtm/prometheus.yaml:ro" \
    -v "$DEVENV_ROOT/dev/otel-lgtm/grafana-dashboards.yaml:/otel-lgtm/grafana/conf/provisioning/dashboards/nexorious.yaml:ro" \
    -v "$DEVENV_ROOT/deploy/observability/nexorious-dashboard.json:/otel-lgtm/grafana/conf/provisioning/dashboards/nexorious/nexorious-dashboard.json:ro" \
    -v "$otel_targets_dir:/otel-targets:ro" \
    "$OTEL_LGTM_IMAGE" >/dev/null
  echo "otel-lgtm is starting: Grafana on http://localhost:4000. Restart a running instance (devenv processes restart nexorious) to send it traces."
  ;;
down)
  docker rm -f "$name" >/dev/null 2>&1 || true
  echo "otel-lgtm stopped."
  ;;
*)
  echo "usage: $0 up|down" >&2
  exit 2
  ;;
esac
