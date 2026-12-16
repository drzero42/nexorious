# Observability

Nexorious exposes both **metrics** (OTel → Prometheus) and **structured logs** (JSON,
see [logging-conventions.md](logging-conventions.md)). This page is for developers:
the local Grafana for development and where the alert rules come from.

Running them in production — scraping metrics, the Helm opt-ins (ServiceMonitor,
Grafana dashboard), loading the Loki and VictoriaLogs alert rules and routing them in
Alertmanager — is in the admin guide's [Monitoring and operations](admin/monitoring.md)
page.

## Local Grafana for development

A dev instance (devenv, see [agents/dev-instance.md](agents/dev-instance.md)) can report to one shared
`grafana/otel-lgtm` container (Grafana + Tempo + Prometheus + Loki), started with
`devenv tasks run otel:up` and stopped with `devenv tasks run otel:down`. It needs Docker.

| Service | Where |
|---|---|
| Grafana (anonymous Admin) | http://localhost:4000 |
| OTLP gRPC / HTTP | localhost:4317 / localhost:4318 |

**How telemetry flows:**

- **Traces** are pushed from each running dev instance over OTLP
  (`OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318`, set when otel-lgtm is running as the
  server starts).
- **Metrics** are scraped from each instance's `/metrics` endpoint by otel-lgtm's bundled
  Prometheus, configured at `dev/otel-lgtm/prometheus.yaml`.
- An instance's traces carry the service name `nexorious-<worktree>` and its metrics the label
  `worktree`, so instances in different worktrees can be told apart in Explore.

The Grafana dashboard **"Nexorious — Observability"** is provisioned from
`deploy/observability/nexorious-dashboard.json` — the same file used in production. It has no
instance filter, so its panels sum over the running instances. Sync and job panels only show
data once you trigger activity (e.g. run a sync).

## Source of truth

Raw rules live under [`deploy/observability/`](../deploy/observability/) and are
the single source of truth: the Helm templates wrap these exact files, and the dev
stack provisions the same dashboard. The alerts they define are listed on the admin
guide's [Monitoring and operations](admin/monitoring.md#log-based-alerts) page.

Most rules filter on the low-cardinality `category` field; a few (DBUnavailable,
migration/startup, stuck jobs, transition failures) also match on `msg` because they
share `category=db` and are only distinguishable by message.

## Validating rules before deploy (optional)

- Loki: `cortextool rules lint loki-rules.yaml` (if installed).
- VictoriaLogs: `vmalert -rule=victorialogs-rules.yaml -dryRun ...` (if installed).

These tools are not part of the dev environment; the CI gate validates the Helm
wrapping (`helm lint --strict`), not the LogQL/LogsQL semantics.
