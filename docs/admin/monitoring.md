---
sidebar:
  order: 17
---

# Monitoring and operations

- **Logs** — Nexorious logs to standard output; set `LOG_LEVEL=debug` when you need more detail. With the native packages it runs under systemd, so its output lands in the journal — `journalctl -u nexorious` (add `-f` to follow). In Docker or Kubernetes, collect stdout however you collect logs from anything else.
- **Metrics** — Nexorious exposes Prometheus metrics at `/metrics` (on by default; disable with `OTEL_METRICS_ENABLED=false`). The endpoint is unauthenticated and carries no secrets — its labels are bounded (storefront, status, outcome; never per-user). It stays scrapable even while the app is starting up, migrating, or in restore-maintenance mode, so a scrape never flaps the target. Alongside Go SQL/database query metrics you get River job metrics (the `river_work_*` family — job counts and durations) and the sync-outcome business metrics `nexorious_sync_total{source,status}` and `nexorious_sync_items_total{source,outcome}`. The River and `nexorious_sync_*` series are registered lazily, so they appear once the first background job (respectively, the first sync) has run. Point any Prometheus-compatible scraper at `http://<host>:<PORT>/metrics`.
- **Tracing** — set `OTEL_EXPORTER_OTLP_ENDPOINT` to an OTLP/HTTP collector (e.g. `http://collector:4318`) and Nexorious exports traces: each background job becomes one waterfall — the River job at the root, outbound storefront/IGDB API calls beneath it, and the individual database queries under those. Outbound requests also carry a `traceparent` header, and every log line written inside a traced job includes matching `trace_id`/`span_id` fields, so you can jump from a log line to the exact trace. Everything is sampled by default; dial it down with the standard `OTEL_TRACES_SAMPLER` / `OTEL_TRACES_SAMPLER_ARG` env vars. Two things to know: queries and API calls made while serving ordinary HTTP requests appear as small standalone traces (there is deliberately no HTTP-server span), and span attributes carry no secrets — SQL statements are recorded as templates with placeholders, never argument values, and query strings are stripped from recorded request URLs. Leave the variable unset and tracing is off entirely.
- **Memory limit** — when `nexorious serve` runs under a container memory limit (cgroup v1 or v2), it tells Go's garbage collector to keep the server's memory under that limit minus 160 MiB, so it collects garbage before the container runs out of memory instead of being killed. The 160 MiB is room for one Legendary or Nile run during an Epic or Amazon sync, which runs as a separate program under the same container limit. If the limit minus 160 MiB would be less than half the limit (any limit below 320 MiB), Nexorious sets nothing. The Helm chart and the Docker Compose file give the server 384 MiB, which makes the Go limit 224 MiB; keep the server's limit at 320 MiB or more if you lower it. The server logs at startup which limit it runs with and where it came from (`limit_source`: `cgroup`, `GOMEMLIMIT` or `none`). To choose the limit yourself, set Go's own `GOMEMLIMIT` variable (e.g. `GOMEMLIMIT=400MiB`, or `GOMEMLIMIT=off` for no limit); Nexorious never overrides it. The 160 MiB covers one storefront sync at a time: if several Epic or Amazon syncs can run at once (up to `WORKER_COUNT`), give the container a larger memory limit. Other commands (`migrate`, `ensure-db-role`, …) keep Go's default.
- **Profiling (pprof)** — for diagnosing memory or goroutine problems (for example an unexplained OOM under a tight memory limit), set `PPROF_ENABLED=true` to start a loopback-only `net/http/pprof` listener on `PPROF_ADDR` (default `127.0.0.1:6060`). It is intentionally **not** exposed publicly and is unauthenticated, so reach it from your workstation by tunnelling in first — e.g. `kubectl port-forward <pod> 6060:6060`, then `go tool pprof http://localhost:6060/debug/pprof/heap` (or `.../goroutine`). Leave it off in normal operation.
- **Version** — `nexorious version` on the host, and the running version is shown in the app's sidebar, so you can confirm what's actually deployed.
- **Notifications** — Nexorious's notifications are configured per user (in each user's profile), not centrally. As an operator you mainly care that the server can reach whatever channels users configure (for example outbound network access for email or webhooks). The other side of that: a channel is an address a user types, and the server connects to it, so every user can make the server connect to anything it is allowed to reach. `NOTIFY_BLOCKED_DESTINATIONS` sets the limit. The default, `local`, keeps users away from the server's own machine and from link-local addresses, and still lets them use a notification service on your network. Set `private` on an instance whose users you would not let onto that network; channels then only reach public addresses. Set `none` if a notification service runs on the same machine as Nexorious and is addressed as `localhost`. The check is made on the address actually connected to, so a host name or a redirect pointing at a blocked address is refused too. If the server uses an outbound HTTP proxy (`HTTPS_PROXY`), webhook sends connect to the proxy, and the proxy decides what they can reach; a proxy on the server's own machine is itself a blocked address under `local` and `private`, so it needs `none`. An XMPP channel looks up its server through DNS, and that lookup is held to the same limit: when your DNS resolver sits on a blocked address the lookup is refused, and the channel connects to the host named in its URL. Every send is also limited to 30 seconds and in how much of a response it reads, whatever the channel's URL says.
- **Browser push** — users can also turn on push notifications in their browsers, which needs nothing from you beyond two things: Nexorious served over HTTPS (browsers only offer push to a secure page; `localhost` counts as one), and outbound HTTPS from the server to the browser vendors' push services — Google's for Chrome, Edge and other Chromium browsers, Mozilla's for Firefox, and Apple's for Safari. A push goes through those services, which see the push's size, timing and the browser it is for, but not its content: it is encrypted for the browser. Pushes are held to `NOTIFY_BLOCKED_DESTINATIONS` and to the same time and size limits as other channels. The server creates its push key (VAPID) on first use and keeps it, encrypted, in the database, so every instance shares it and a restored backup brings it along; there is no setting for it, and no setting to turn push off.

## Metrics in production (Helm)

The chart can render a `ServiceMonitor` and the Grafana dashboard for you. Both objects are opt-in (default off) and independent of each other. The dashboard
panels and alert rules reference the OTel→Prometheus exporter metric names defined in
[`deploy/observability/prometheus-rules.yaml`](../../deploy/observability/prometheus-rules.yaml).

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
[`deploy/observability/nexorious-dashboard.json`](../../deploy/observability/nexorious-dashboard.json).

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

## Log-based alerts

Nexorious writes structured JSON logs, and ships ready-made alert rules for Grafana Loki and VictoriaLogs in [`deploy/observability/`](../../deploy/observability/), loaded raw or through the chart's opt-in templates:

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

### Grafana Loki (LogQL → ruler → Alertmanager)

1. **Adjust the stream selector.** Every expr selects `{app="nexorious"}`. Change
   this to match the labels your collector (promtail / grafana-alloy) attaches to
   nexorious logs.
2. **Load the rules.** Drop `loki-rules.yaml` into the ruler's per-tenant rule
   directory (e.g. `/rules/fake/` when `auth_enabled: false`) and reload, or use
   the Helm delivery below.
3. The ruler forwards firing alerts to your Alertmanager.

### VictoriaLogs (LogsQL → vmalert → Alertmanager)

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

### Helm delivery (opt-in)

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

### Alertmanager routing

Routing and receivers are your own infra (the chart ships no secrets). See
[`alertmanager-route.example.yaml`](../../deploy/observability/alertmanager-route.example.yaml)
for a `severity`-based route splitting `critical` and `warning` to different
receivers.
