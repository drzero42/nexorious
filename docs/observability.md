# Observability

Nexorious exposes both **metrics** (OTel → Prometheus) and **structured logs** (JSON,
see [logging-conventions.md](logging-conventions.md)). This page covers:

- **Metrics deployment** — a local Grafana for development and the Helm opt-ins
  (ServiceMonitor, Grafana dashboard) for production.
- **Log-based alerting** — ready-made alert rules for Grafana Loki and VictoriaLogs,
  delivered raw or via the chart's opt-in templates.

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

## Metrics in production (Helm)

Both objects are opt-in (default off) and independent of each other. The dashboard
panels and alert rules reference the OTel→Prometheus exporter metric names defined in
[`deploy/observability/prometheus-rules.yaml`](../deploy/observability/prometheus-rules.yaml).

The two sync metrics count different things. `nexorious_sync_items_total{source,outcome}`
counts each sync item once, as it finishes (`completed`, `failed` or `skipped`). That
includes items of a sync that later fails or is cancelled; cancelled items are not
counted. `nexorious_sync_total{source,status}` counts a sync once, on its first finish
(`completed`, `completed_with_errors` or `failed`). A cancelled sync is not counted, and
a sync that a retry completes again is not counted twice.

### ServiceMonitor

Enable with one values key:

```yaml
serviceMonitor:
  main:
    enabled: true
```

This renders the bjw-s common native `ServiceMonitor` — a pure values toggle, no
custom template. It:

- Requires the **Prometheus Operator** (kube-prometheus-stack) CRDs in-cluster.
- Scrapes the nexorious Service `http` port (8000) at `/metrics` every 30 s.
- Sets `jobLabel: app.kubernetes.io/name`, so the generated `job` label is
  `nexorious` — which is why the metrics alert rule `up{job=~".*nexorious.*"}`
  matches the scraped target.

### Grafana dashboard

Enable with:

```yaml
dashboard:
  enabled: true
```

One toggle, two delivery modes via `dashboard.mode`:

| Mode | What is rendered | Discovery |
|---|---|---|
| `configmap` (default) | ConfigMap labeled `grafana_dashboard: "1"` | Grafana sidecar (kube-prometheus-stack default) auto-discovers it |
| `crd` | `GrafanaDashboard` CR (`grafana.integreatly.org/v1beta1`) | grafana-operator, selected by `dashboard.instanceSelector` |

Both modes render the **same JSON** — the single source of truth
`deploy/observability/nexorious-dashboard.json`, which is also what the dev stack
provisions automatically.

> **configmap mode namespace caveat:** the ConfigMap is created in the release
> namespace, but the kube-prometheus-stack Grafana sidecar defaults to watching
> only its **own** namespace (`sidecar.dashboards.searchNamespace` unset). If you
> install nexorious outside the monitoring namespace — the typical case — the
> dashboard is never picked up until the operator sets
> `sidecar.dashboards.searchNamespace: ALL` (or names this namespace). The `crd`
> mode and the PrometheusRule are unaffected (the operator's default selectors
> match all namespaces).

> **crd mode prerequisite:** `dashboard.mode: crd` requires the `GrafanaDashboard`
> CRD installed in-cluster, or `helm install`/`upgrade` fails on the unknown kind.
> `helm template`/`lint` are unaffected. This is why `configmap` is the default.

## Source of truth

Raw rules live under [`deploy/observability/`](../deploy/observability/) and are
the single source of truth (the Helm templates wrap these exact files):

| File | Backend | Loaded by |
|---|---|---|
| `loki-rules.yaml` | Grafana Loki | Loki ruler |
| `victorialogs-rules.yaml` | VictoriaLogs | vmalert (`type: vlogs`) |
| `alertmanager-route.example.yaml` | — | example Alertmanager route (not applied) |

Both backends define the same eight alerts across four categories, two-tier
severity (`critical` / `warning`):

| Alert | Category | Severity | Fires when |
|---|---|---|---|
| `NexoriousDBUnavailable` | DB/startup | critical | any `database unavailable` in 5m (for 2m) |
| `NexoriousStartupFailure` | DB/startup | critical | any migration / River-init failure in 5m |
| `NexoriousPanicRecovered` | generic | critical | any recovered panic in 5m |
| `NexoriousCredentialFailures` | credentials | warning | > 3 auth failures per source in 15m |
| `NexoriousSyncErrors` | sync/job | warning | > 3 external-API failures per source in 15m |
| `NexoriousStuckJobs` | sync/job | warning | any Job recovery failing an item or a Job whose worker gave up (`job recovery: failed interrupted work`) in 15m |
| `NexoriousJobDispatchFailures` | sync/job | warning | any failed Job transition (`job lifecycle: transition failed`) or ending effect that used its last attempt (`job lifecycle: finishing effects failed`) in 10m |
| `NexoriousHighErrorRate` | generic | warning | > 10 ERROR lines in 10m |

Thresholds and windows are conservative starting points — **tune to your volume.**
Most rules filter on the low-cardinality `category` field; a few (DBUnavailable,
migration/startup, stuck jobs, transition failures) also match on `msg` because they
share `category=db` and are only distinguishable by message.

## Grafana Loki (LogQL → ruler → Alertmanager)

1. **Adjust the stream selector.** Every expr selects `{app="nexorious"}`. Change
   this to match the labels your collector (promtail / grafana-alloy) attaches to
   nexorious logs.
2. **Load the rules.** Drop `loki-rules.yaml` into the ruler's per-tenant rule
   directory (e.g. `/rules/fake/` when `auth_enabled: false`) and reload, or use
   the Helm delivery below.
3. The ruler forwards firing alerts to your Alertmanager.

## VictoriaLogs (LogsQL → vmalert → Alertmanager)

```
vmalert -datasource.url=http://victorialogs:9428 \
        -rule.defaultRuleType=vlogs \
        -notifier.url=http://alertmanager:9093 \
        -rule=/etc/vmalert/victorialogs-rules.yaml
```

- Point `-datasource.url` at the VictoriaLogs **base** URL (vmalert appends the
  LogsQL stats path). Use a vmalert instance dedicated to VictoriaLogs.
- **Ingestion:** every expr runs `| unpack_json` to parse nexorious's JSON line
  into the `level`/`category`/`source`/`msg` fields it filters on, so the rules
  fire whether your shipper parsed the JSON into discrete fields **or** shipped
  the raw line into `_msg` (e.g. Fluent Bit with `_msg_field=log` and no JSON
  parser). `unpack_json` reads `_msg` by default and is a no-op on a non-JSON
  `_msg`, so an already-parsed setup is unaffected. Stats use `count(*)` (the
  portable form; bare `count()` parse-errors on some VictoriaLogs versions).
- **Scoping:** VictoriaLogs has no per-app field inside nexorious's JSON. If
  multiple apps ship to the same VictoriaLogs, prepend a top-level app-scoping
  filter (e.g. `app:="nexorious" _time:5m | unpack_json | ...`, a field your
  collector adds — it filters before `unpack_json`) to every expr, or the rules
  will count other apps' logs.

## Helm delivery (opt-in)

All alert objects default **off**. Enable per backend:

```yaml
alerts:
  enabled: true
  loki:
    enabled: true
    ruleLabel: { key: loki_rule, value: "1" }   # match your ruler sidecar
  victoriaLogs:
    enabled: true
    delivery: vmrule                            # vmrule | configmap
    ruleLabels: { project: nexorious }          # match your VMAlert ruleSelector
```

- **Loki** → a `ConfigMap` carrying `alerts.loki.ruleLabel` so the ruler sidecar
  (e.g. `kiwigrid/k8s-sidecar`) discovers it. The bundled grafana/loki v3 chart's
  built-in sidecar uses `{loki.grafana.com/rule: "true"}` instead — set
  `ruleLabel` to match your sidecar's `label`/`labelValue`.
- **VictoriaLogs** → chosen by `alerts.victoriaLogs.delivery`:
  - `vmrule` (default) → a `VMRule` (VictoriaMetrics Operator). The target
    `VMAlert` must point its datasource at VictoriaLogs and select this `VMRule`
    (via `ruleSelector` matching `alerts.victoriaLogs.ruleLabels`, or
    `selectAllByDefault`).
  - `configmap` → a plain `ConfigMap` (key `victorialogs-rules.yaml`) for setups
    **without** the operator. Unlike Loki's ruler, vmalert has no auto-discovery
    sidecar convention — mount this ConfigMap into your own vmalert pod and point
    `-rule` at the mounted file, e.g.:

    ```yaml
    # vmalert pod spec (excerpt)
    volumes:
      - name: nexorious-rules
        configMap:
          name: nexorious-victorialogs-alerts  # for a release named nexorious; `kubectl get configmaps` shows yours
    # container:
    #   args: ["-rule=/etc/vmalert/rules/victorialogs-rules.yaml", ...]
    #   volumeMounts:
    #     - name: nexorious-rules
    #       mountPath: /etc/vmalert/rules
    ```

    Trigger a reload after the ConfigMap updates via vmalert's `/-/reload`
    endpoint (commonly driven by a `configmap-reload` sidecar). `ruleLabels` are
    applied to the ConfigMap so a sidecar-based discovery setup can tag it.

## Alertmanager routing

Routing and receivers are your own infra (the chart ships no secrets). See
[`alertmanager-route.example.yaml`](../deploy/observability/alertmanager-route.example.yaml)
for a `severity`-based route splitting `critical` and `warning` to different
receivers.

## Validating rules before deploy (optional)

- Loki: `cortextool rules lint loki-rules.yaml` (if installed).
- VictoriaLogs: `vmalert -rule=victorialogs-rules.yaml -dryRun ...` (if installed).

These tools are not part of the dev environment; the CI gate validates the Helm
wrapping (`helm lint --strict`), not the LogQL/LogsQL semantics.
