# nexorious Helm chart

Helm chart for [nexorious](https://github.com/drzero42/nexorious) (self-hosted game collection).

Built on the [bjw-s common library](https://bjw-s-labs.github.io/helm-charts/).
Ships an in-cluster PostgreSQL StatefulSet by default (fine for trying
Nexorious out; for anything you care about, use the
[CloudNativePG option](#cloudnativepg-recommended)) and a single Deployment
running the Go binary in two phases:

1. `migrate` initContainer — runs `nexorious migrate` to apply any
   pending schema migrations.
2. `main` container — runs `nexorious serve`; the Go binary embeds the
   React SPA and runs the API, workers, and scheduler in one process.

Each container passes only the subcommand (`args`) to the image's
entrypoint, which runs `/app/nexorious` under `tini`, an init that reaps the
processes the storefront CLIs leave behind.

Image: `ghcr.io/drzero42/nexorious:<appVersion>`.

## Requirements

- Kubernetes 1.31+
- Helm 3.19+
- An [IGDB API client](https://api.igdb.com/v4/getting-started)
- Recommended: the [CloudNativePG](https://cloudnative-pg.io/) operator and
  its CRDs, for the [CloudNativePG database option](#cloudnativepg-recommended)

## Required values

These three values must be set or the chart will fail rendering:

| Value                         | Description                                                                 |
|-------------------------------|-----------------------------------------------------------------------------|
| `nexorious.dbEncryptionKey`   | Random secret that encrypts sensitive data at rest; generate one with `openssl rand -base64 32` |
| `nexorious.igdbClientId`      | IGDB OAuth client id                                                        |
| `nexorious.igdbClientSecret`  | IGDB OAuth client secret                                                    |

Each can alternatively be supplied via an external Secret
(`nexorious.dbEncryptionKeyFrom`, `nexorious.igdbClientIdFrom`,
`nexorious.igdbClientSecretFrom`) — see
[External secret refs](#external-secret-refs-from-pattern).

> **Keep `nexorious.dbEncryptionKey` safe and unchanged** across upgrades
> and restores. Users' stored sync credentials, including those in a
> backup, are encrypted with it. If you lose it or change it, they can no
> longer be decrypted, and affected users have to reconnect their sync
> accounts. Generate the key once and keep it with your values or in the
> Secret you reference, rather than generating a new one on each
> `helm upgrade`.

`nexorious.postgresql.password` is **optional**. When empty (the default),
the chart auto-generates a 32-character random password on first install
and reads it back from the existing managed Secret on subsequent renders
(via Helm's `lookup`), so the value stays stable across upgrades. Set it
explicitly to override, or use `nexorious.postgresql.passwordFrom` to
pull it from an external Secret.

> **Caveat:** `helm template` and `helm install --dry-run` can't `lookup`
> existing cluster state, so they emit a freshly generated password each
> time. Actual `helm install` / `helm upgrade` work correctly.

## Install

```sh
helm install nexorious oci://ghcr.io/drzero42/charts/nexorious \
  --version 0.1.0 \
  --set nexorious.dbEncryptionKey="..." \
  --set nexorious.igdbClientId="..." \
  --set nexorious.igdbClientSecret="..."
```

Upgrade:

```sh
helm upgrade nexorious oci://ghcr.io/drzero42/charts/nexorious --version 0.1.0 -f my-values.yaml
```

> **Note on `--set` for secrets:** the snippet above leaves the encryption
> key and IGDB credentials in your shell history and process arglist.
> For anything beyond local experimentation, use a values file, `--set-file`,
> or — better — an external Secret referenced via the `*From` fields
> ([below](#external-secret-refs-from-pattern)). With a GitOps tool
> (Flux, Argo CD, etc.) you typically commit a `HelmRelease` /
> `Application` that references a pre-existing Secret and never pass
> secrets through Helm flags at all.

### Pinning the image tag

Each released chart pins the nexorious image to its own `appVersion`
(release-please keeps the chart version and `appVersion` in sync), so
installing chart `X.Y.Z` already deploys image `X.Y.Z` without any
extra configuration. Dev builds from `main` use `appVersion: dev`,
which is a moving target and unsuitable for real deployments — pin to
a release chart instead.

To run a *different* image release than the chart was built for,
override both the main container and the migrate initContainer to the
same tag (note: no `v` prefix — image tags are stripped of it):

```yaml
controllers:
  nexorious:
    initContainers:
      migrate:
        image:
          tag: 0.5.0   # match the release you intend to deploy
    containers:
      main:
        image:
          tag: 0.5.0
```

### The PostgreSQL image

A chart upgrade never moves your database to a new PostgreSQL major
version. The bundled StatefulSet's image tag
(`controllers.postgresql.containers.main.image.tag`) and `cnpg.imageName`
are empty by default, and empty means:

- **The database exists:** the chart keeps the image it runs on. The
  StatefulSet keeps its tag, with any digest, under the `repository` from
  your values, so moving `repository` to a mirror keeps the tag. The
  CloudNativePG `Cluster` keeps its `spec.imageName`; a `Cluster` without
  one, such as one on `imageCatalogRef`, gets none from the chart.
- **A new install:** the chart's default, which moves to each new
  PostgreSQL major version.

A value you set always wins; setting a newer major version is how you
upgrade (see "Upgrading PostgreSQL to a new major version" in the
[admin guide](../../docs/admin-guide.md#upgrading-postgresql-to-a-new-major-version)).
When the kept image is on an older major version than the default, the
notes Helm prints after `helm upgrade` say so.

The chart finds the running image with Helm's `lookup`, so this works for
`helm install`/`upgrade` and for Flux, which runs them. **With Argo CD or
`helm template`**, `lookup` sees nothing, and the chart can't tell an
existing database from a new one: it renders the default, and an upgrade
that moves the default would move your database too. Set the image your
database runs on there, for example:

```yaml
# Bundled StatefulSet
controllers:
  postgresql:
    containers:
      main:
        image:
          tag: 18-alpine
# CloudNativePG
cnpg:
  imageName: ghcr.io/cloudnative-pg/postgresql:18-standard-trixie
```

The same goes for a bundled database whose volume outlived its release
(a `retain` policy or `existingClaim`): a new install gets the default,
and PostgreSQL refuses the older data directory with an error naming its
version. Set the tag to that version.

## Resources

The chart ships with conservative defaults for all containers
(nexorious main, migrate initContainer, and postgres). They are sized
for development and small homelab installs — operators should review
and override them for production. Defaults:

| Container             | requests        | limits    |
|-----------------------|-----------------|-----------|
| nexorious main        | 100m / 384Mi    | – / 384Mi |
| migrate initContainer | 100m / 256Mi    | – / 256Mi |
| postgres              | 100m / 256Mi    | – / 256Mi |

Override via standard bjw-s syntax, e.g.:

```yaml
controllers:
  nexorious:
    containers:
      main:
        resources:
          requests:
            cpu: 500m
            memory: 512Mi
          limits:
            memory: 1Gi
```

## External secret refs (`*From` pattern)

Every credential and every DB connection field can come from an external
Secret instead of being inlined in `values.yaml`. When `*From.name`
and `*From.key` are both non-empty, the external Secret is used and the
inline value is ignored.

```yaml
nexorious:
  dbEncryptionKeyFrom:
    name: my-existing-secret
    key: db-encryption-key
  igdbClientIdFrom:
    name: my-existing-secret
    key: igdb-client-id
  igdbClientSecretFrom:
    name: my-existing-secret
    key: igdb-client-secret
```

### DB connection modes (mutually exclusive)

These configure how the **nexorious app** discovers its DSN:

| Mode             | Values                                                   |
|------------------|----------------------------------------------------------|
| Inline URL       | `nexorious.databaseUrl: postgresql://...`                |
| External URL ref | `nexorious.databaseUrlFrom: { name, key }`               |
| Individual keys  | `nexorious.dbHostFrom`, `dbPortFrom`, `dbUserFrom`, `dbPasswordFrom`, `dbNameFrom` (all five required together) |

If none are set, the chart auto-builds `DATABASE_URL` from
`nexorious.postgresql.{username,password,database}` pointing at the
in-cluster `postgresql` StatefulSet. With `cnpg.enabled`, none may be set:
the app reads the CloudNativePG cluster's `-app` Secret instead (see
[CloudNativePG](#cloudnativepg-recommended)).

### In-cluster Postgres credentials

When the bundled Postgres pod is enabled, its own `POSTGRES_USER`,
`POSTGRES_PASSWORD`, and `POSTGRES_DB` env vars are sourced from the
managed credentials Secret by default (populated from the
`nexorious.postgresql.{username,password,database}` inline values). Each
can be redirected to an externally-managed Secret instead:

```yaml
nexorious:
  postgresql:
    usernameFrom: { name: pg-creds, key: user }
    passwordFrom: { name: pg-creds, key: password }
    databaseFrom: { name: pg-creds, key: dbname }
```

This is the path for external-secrets-operator, SealedSecrets, Vault,
etc. The `pg_isready` probes use `sh -c 'pg_isready -U "$POSTGRES_USER"'`
so they pick up the value from the env regardless of whether it came
from the inline value or an external Secret.

## Secret rotation (Stakater Reloader)

Secrets are injected as env vars, so a running pod never picks up a
rotated value — rotating e.g. the IGDB credentials in an external Secret
silently leaves the pod on the old ones until something restarts it.

To close that gap, the chart annotates the nexorious Deployment with
`reloader.stakater.com/auto: "true"` by default. If
[Stakater Reloader](https://github.com/stakater/Reloader) is installed
in the cluster, it restarts the pod whenever a Secret or ConfigMap
referenced by the Deployment changes. Without Reloader the annotation is
inert. The in-cluster PostgreSQL is never annotated.

```yaml
nexorious:
  reloader: false   # opt out, e.g. to control restart timing yourself
```

## CloudNativePG (recommended)

The chart can run its database as a [CloudNativePG](https://cloudnative-pg.io/)
`Cluster` instead of the bundled StatefulSet. CloudNativePG handles what the
bundled StatefulSet leaves to you: major-version upgrades, failover to a
replica, and its own backups with point-in-time recovery. Use it for
anything you care about; the bundled StatefulSet is fine for trying
Nexorious out, and stays the default so existing installs don't change.

**Prerequisite:** the CloudNativePG operator and its CRDs must be installed
in the cluster (see its
[installation guide](https://cloudnative-pg.io/documentation/current/installation_upgrade/)).
Without them, `helm install`/`upgrade` fails on the unknown `Cluster` kind
(`helm template` and `helm lint` work without them).

A new cluster on the chart's default image runs PostgreSQL 19. CloudNativePG
supports PostgreSQL 19, for a new cluster and for an upgrade to it, from
operator releases 1.30.3 and 1.31.0. An older operator starts a new cluster
on 19 without complaint, but doesn't support it. Upgrade the operator first,
or install with `cnpg.imageName` set to
`ghcr.io/cloudnative-pg/postgresql:18-standard-trixie` to start on
PostgreSQL 18. A cluster that has already started on 19 can't move back to
18: to start it on 18 instead, uninstall the release, delete the cluster's
volumes (`kubectl delete pvc -l cnpg.io/cluster=<fullname>-postgresql`), and
install again with that image. Do this only on a new install, before
Nexorious holds any data, since it deletes the database.

```yaml
cnpg:
  enabled: true
# The Cluster replaces the bundled PostgreSQL: turn all three off.
controllers:
  postgresql:
    enabled: false
service:
  postgresql:
    enabled: false
persistence:
  postgresql-data:
    enabled: false
```

The chart renders a `Cluster` named `<fullname>-postgresql`. CloudNativePG
creates the `nexorious.postgresql.database` database owned by
`nexorious.postgresql.appUsername`, a plain role rather than a superuser,
and puts its connection string in the `<fullname>-postgresql-app` Secret.
The app and the `migrate` initContainer read `DATABASE_URL` from that
Secret's `uri` key, so you don't set `nexorious.databaseUrl*` or `db*From`.
Until the operator has created the Secret, the pod waits in
`CreateContainerConfigError`; that's expected on first install. The
`db-role` initContainer doesn't run, because the role is already a plain one.

The chart refuses to render if `cnpg.enabled` is set while any of the three
bundled PostgreSQL resources is still enabled, or while
`nexorious.databaseUrl`, `databaseUrlFrom` or `db*From` is also set.

| Key | Default | Description |
|---|---|---|
| `cnpg.enabled` | `false` | Render the `Cluster` and connect the app to it. |
| `cnpg.instances` | `1` | Number of PostgreSQL instances (one primary, the rest replicas). |
| `cnpg.imageName` | `""` | PostgreSQL image. Empty keeps the image an existing `Cluster` runs on, and gives a new one the chart's default, `ghcr.io/cloudnative-pg/postgresql:19-standard-trixie`, rather than the operator's, which moves with operator releases. The default applies only to a new cluster: an existing one keeps its image through a chart upgrade, so an install on `18-standard-trixie` stays on PostgreSQL 18 until you upgrade it (see [Upgrading PostgreSQL to 19](#upgrading-postgresql-to-19)); set it with Argo CD or `helm template` (see [The PostgreSQL image](#the-postgresql-image)). The tag moves with each minor release of its major version, but the operator updates a cluster only when `cnpg.imageName` changes, so a pod that moves can change minor release and instances can run different ones. To fix one minor release, set a full tag such as `ghcr.io/cloudnative-pg/postgresql:19.<minor>-standard-trixie`. Backup and restore work only on a server major version the Nexorious image ships a client for; see [PostgreSQL versions](../../docs/admin-guide.md#postgresql-versions). |
| `cnpg.storage.size` | `5Gi` | Size of each instance's data volume. |
| `cnpg.storage.storageClass` | `""` | StorageClass for the data volumes. Empty falls back to `global.storageClass`, then to the cluster default. |
| `cnpg.extraSpec` | `{}` | Extra fields deep-merged into the `Cluster` spec. Lists replace rather than merge. |

`cnpg.extraSpec` covers anything the keys above don't, using the
[CloudNativePG API](https://cloudnative-pg.io/documentation/current/cloudnative-pg.v1/),
for example resources and PostgreSQL parameters:

```yaml
cnpg:
  enabled: true
  instances: 2
  extraSpec:
    resources:
      requests:
        cpu: 100m
        memory: 512Mi
      limits:
        memory: 512Mi
    postgresql:
      parameters:
        shared_buffers: 128MB
```

### Upgrading PostgreSQL to 19

A chart upgrade leaves an existing cluster on its PostgreSQL 18 image, and
the notes Helm prints say 19 is available. Upgrading is yours to choose; the
admin guide's
[Upgrading PostgreSQL to a new major version](../../docs/admin-guide.md#upgrading-postgresql-to-a-new-major-version)
covers it for every deployment. On CloudNativePG, the operator must be
1.30.3, 1.31.0 or newer.

**From `ghcr.io/cloudnative-pg/postgresql:18-standard-trixie`**, the chart's
default before PostgreSQL 19: take a backup, then set `cnpg.imageName` to
`ghcr.io/cloudnative-pg/postgresql:19-standard-trixie` and run
`helm upgrade`. The operator stops the database, runs `pg_upgrade`, and
starts it on 19, so the database is down while it works. There is no way
back to 18. With Argo CD or `helm template`, the chart upgrade itself does
this unless `cnpg.imageName` is set to the 18 image first (see
[The PostgreSQL image](#the-postgresql-image)).

**From `ghcr.io/cloudnative-pg/postgresql:18`**, an image you set yourself or
the chart's default before `18-standard-trixie`: that image is on Debian
bullseye, and CloudNativePG upgrades a major version only between images on
the same Debian release, so it takes two steps:

1. Set `cnpg.imageName` to
   `ghcr.io/cloudnative-pg/postgresql:18-standard-trixie`. The operator
   restarts the cluster on the new image; this is not a major upgrade.
2. Once the cluster runs on that image (`kubectl get cluster` shows it
   healthy), set `cnpg.imageName` to
   `ghcr.io/cloudnative-pg/postgresql:19-standard-trixie`.

**A failed major upgrade** doesn't show on the `Cluster`: its phase stays at
"Upgrading Postgres major version" (on 1.31, with the reason "Upgrading
cluster to major version 19"), as if it were still working, and the
database stays stopped. Look at the major-upgrade Job instead, which shows
`Failed`:

```sh
kubectl get jobs -l cnpg.io/cluster=<fullname>-postgresql,cnpg.io/jobRole=major-upgrade
kubectl logs job/<fullname>-postgresql-1-major-upgrade
```

A direct step from `:18` to 19 fails this way: the old bullseye binaries
don't run in the trixie image (`libssl.so.1.1: cannot open shared object
file`), and `pg_upgrade` stops before it touches the data. To recover, set
`cnpg.imageName` to `ghcr.io/cloudnative-pg/postgresql:18-standard-trixie`
and run `helm upgrade`: the cluster starts on PostgreSQL 18 again with its
data, and that completes step 1. Setting `:18` back works too, but
CloudNativePG no longer maintains that tag, so a pod moved to a node without
a copy of it may not be able to pull it. A failed upgrade from
`18-standard-trixie` recovers the same way, by setting that image back.

If you use CloudNativePG's own backups, change their `serverName` together
with the image, so the 19 archive doesn't mix with the 18 one, and take a
new base backup after the upgrade: backups and WAL from before it can't be
used for point-in-time recovery on 19.

### Moving an existing install to CloudNativePG

The chart doesn't copy data from the bundled StatefulSet to the new cluster,
and turning off `persistence.postgresql-data` deletes the bundled database.
Move your data with a Nexorious backup and restore: see
[Switching to CloudNativePG](../../docs/admin-guide.md#switching-to-cloudnativepg)
in the admin guide.

## In-cluster vs external PostgreSQL

The chart ships PostgreSQL in-cluster (`postgresql.enabled: true` by
default). The bundled Postgres password is auto-generated on first
install — see [Required values](#required-values).

The app does not connect to the bundled Postgres as its superuser
(`nexorious.postgresql.username`). A `db-role` initContainer runs
`nexorious ensure-db-role` before `migrate` on every start and makes
`nexorious.postgresql.appUsername` (default `nexorious_app`) a
non-superuser role that owns the database, using the same password. Existing
installs are taken over on their first start after upgrading. This keeps a
crafted backup restore from running programs in the database pod; see
"Database role" in the admin guide.

### Bring your own PostgreSQL (e.g. CloudNativePG)

To have the chart create a CloudNativePG cluster for you, see
[CloudNativePG (recommended)](#cloudnativepg-recommended). To use a database
managed outside the chart, including a CloudNativePG cluster you create
yourself, disable all three in-cluster
Postgres resources and point the nexorious app at the external DB. Three
typical styles:

**Inline DSN (quickest):**
```yaml
controllers:
  postgresql:
    enabled: false
service:
  postgresql:
    enabled: false
persistence:
  postgresql-data:
    enabled: false
nexorious:
  databaseUrl: "postgresql://user:pass@my-pg-host:5432/nexorious"
```

**Full DSN from an external Secret** (e.g. the `app` Secret a CloudNativePG
`Cluster` creates, which contains a `uri` key). Use the `-app` Secret, not
`-superuser`: Nexorious must not connect as a superuser, and warns at startup
and in the admin UI if it does. The `db-role` initContainer only runs with the
bundled Postgres, so nothing changes for an external database:
```yaml
controllers:
  postgresql:
    enabled: false
service:
  postgresql:
    enabled: false
persistence:
  postgresql-data:
    enabled: false
nexorious:
  databaseUrlFrom:
    name: my-cnpg-cluster-app
    key: uri
```

**Individual fields from an external Secret** (when you don't have a
ready-made DSN):
```yaml
controllers:
  postgresql:
    enabled: false
service:
  postgresql:
    enabled: false
persistence:
  postgresql-data:
    enabled: false
nexorious:
  dbHostFrom:     { name: my-db-creds, key: host }
  dbPortFrom:     { name: my-db-creds, key: port }
  dbUserFrom:     { name: my-db-creds, key: user }
  dbPasswordFrom: { name: my-db-creds, key: password }
  dbNameFrom:     { name: my-db-creds, key: dbname }
```

Then:
```sh
helm install nexorious oci://ghcr.io/drzero42/charts/nexorious \
  --version 0.1.0 -f my-values.yaml
```

The `migrate` initContainer applies migrations against the external
database before the main container starts serving — no extra wiring
needed.

## Storage class

By default each enabled PVC (`storage`, `postgresql-data`) is provisioned
without a `storageClassName`, so the cluster's default StorageClass is
used. To pin every PVC (and the CloudNativePG data volumes, unless
`cnpg.storage.storageClass` is set) to a specific class in one place:

```yaml
global:
  storageClass: fast-ssd
```

The chart applies this to any PVC under `persistence:` that does not set
its own `storageClass` — per-PVC overrides win. Set to `-` to disable
dynamic provisioning entirely (you supply pre-bound PVs).

## Ingress

Disabled by default. To expose the app:

```yaml
ingress:
  nexorious:
    enabled: true
    className: nginx
    hosts:
      - host: nexorious.example.com
        paths:
          - path: /
            pathType: Prefix
            service:
              identifier: nexorious
              port: http
    tls:
      - hosts: [nexorious.example.com]
        secretName: nexorious-tls
```

The `nexorious` service serves both API routes (`/api/*`) and the embedded
SPA on port 8000 — no separate frontend service.

## Observability

Metrics are exposed at `/metrics` (on by default — see the admin guide). To
also export traces, set the OTLP endpoint on the main container via the env
block:

```yaml
controllers:
  nexorious:
    containers:
      main:
        env:
          OTEL_EXPORTER_OTLP_ENDPOINT: http://collector.monitoring:4318
```

Tracing is off unless this variable is set. Sampling follows the standard
`OTEL_TRACES_SAMPLER` / `OTEL_TRACES_SAMPLER_ARG` env vars (default: sample
everything).

### ServiceMonitor (opt-in)

| Key | Default | Description |
|---|---|---|
| `serviceMonitor.main.enabled` | `false` | Render a `ServiceMonitor` CR scraping the nexorious Service `http` port at `/metrics`. Requires the Prometheus Operator (kube-prometheus-stack) CRDs in-cluster. |

To enable:

```yaml
serviceMonitor:
  main:
    enabled: true
```

The endpoint is unauthenticated and scrapes on a 30 s interval with a 10 s
timeout. The `service.identifier: nexorious` field names the target Service
explicitly, because automatic detection only works when a single Service is
enabled and the default install also ships a PostgreSQL Service.

### Grafana dashboard (opt-in)

| Key | Default | Description |
|---|---|---|
| `dashboard.enabled` | `false` | Render the dashboard object. Default off. |
| `dashboard.mode` | `configmap` | `configmap` = a ConfigMap labeled `grafana_dashboard: "1"` auto-discovered by the Grafana sidecar (kube-prometheus-stack default); `crd` = a `GrafanaDashboard` CR (`grafana.integreatly.org/v1beta1`) for grafana-operator users. |
| `dashboard.labels` | `{}` | Extra labels merged onto the rendered object (e.g. to target a specific sidecar or Grafana folder). The `grafana_dashboard: "1"` label is always added in configmap mode regardless. |
| `dashboard.instanceSelector` | `matchLabels: {dashboards: grafana}` | (crd mode only) `instanceSelector` matching the grafana-operator Grafana CR. |
| `dashboard.allowCrossNamespaceImport` | `false` | (crd mode only) allow grafana-operator to import the dashboard when the `Grafana` CR is in a different namespace than the release. Required for the common split-namespace case (see caveat below). |

> **configmap mode namespace caveat:** the ConfigMap lands in the release
> namespace, but the kube-prometheus-stack Grafana sidecar defaults to watching
> only its own namespace. If nexorious is installed outside the monitoring
> namespace (the usual case), set `sidecar.dashboards.searchNamespace: ALL` (or
> name this namespace) on the kube-prometheus-stack release, or the dashboard is
> never loaded. The `crd` mode and the PrometheusRule are unaffected.

> **crd mode prerequisite:** `dashboard.mode: crd` requires the
> `GrafanaDashboard` CRD (`grafana.integreatly.org/v1beta1`) to be installed
> in-cluster. `helm lint` and `helm template` work without it, but
> `helm install`/`upgrade` will fail with an "unknown kind" error if the CRD
> is absent.

> **crd mode namespace caveat:** the `GrafanaDashboard` is rendered into the
> release namespace, but grafana-operator only imports a dashboard from a
> namespace other than its `Grafana` CR when the dashboard sets
> `spec.allowCrossNamespaceImport: true`. If nexorious and Grafana live in
> different namespaces (the usual case), set
> `dashboard.allowCrossNamespaceImport: true` — otherwise the operator silently
> skips it (`NoMatchingInstances` / `EmptyAPIReply`).

To enable configmap delivery (kube-prometheus-stack / standard Grafana sidecar):

```yaml
dashboard:
  enabled: true
```

To enable CRD delivery (grafana-operator):

```yaml
dashboard:
  enabled: true
  mode: crd
  instanceSelector:
    matchLabels:
      dashboards: grafana
  # set when Grafana runs in a different namespace than nexorious
  allowCrossNamespaceImport: true
```

## Alerting (opt-in)

| Key | Default | Description |
|---|---|---|
| `alerts.enabled` | `false` | Master switch for log-based alert rules. |
| `alerts.loki.enabled` | `false` | Render the Loki ruler ConfigMap. |
| `alerts.loki.ruleLabel.key` / `.value` | `loki_rule` / `"1"` | Discovery label the ruler sidecar watches. |
| `alerts.victoriaLogs.enabled` | `false` | Render VictoriaLogs alert rules. |
| `alerts.victoriaLogs.delivery` | `vmrule` | `vmrule` = VMRule CR (operator); `configmap` = plain ConfigMap for setups without the operator. |
| `alerts.victoriaLogs.ruleLabels` | `{}` | Extra labels on the rendered object (VMRule ruleSelector match, or ConfigMap discovery tag). |

See [docs/observability.md](../../docs/observability.md) for full setup.

## Notes

- The `migrate` initContainer always runs before the main container; you do
  not need a separate one-off migration job on upgrades.
- The scheduler and background workers run inside the same `main`
  container, and neither is leader-aware: **a single instance is the only
  supported deployment**, so the deployment is fixed at 1 replica in the
  default values. Do not raise it. At startup the server resumes syncs the
  previous process left unfinished, which is only correct when no other
  instance is running.
  The chart also refuses to render `replicas > 1` while the `storage` PVC
  is `ReadWriteOnce` — multiple pods across nodes cannot attach the same
  RWO volume.
- The nexorious Deployment uses the `Recreate` update strategy: the old
  pod stops before the new one starts, so the RWO `storage` volume can
  re-attach wherever the new pod is scheduled. Upgrades therefore have a
  brief downtime window.
- All storage (cover art, uploads, backups) lives on the `storage` PVC
  mounted at `/app/storage`.

## Working on the chart

The bjw-s `common` library dependency is not committed. Fetch the version
pinned in `Chart.lock` before running `helm lint` or `helm template` against
the chart source:

```sh
helm dependency build deploy/helm/
```

This downloads it into `deploy/helm/charts/`, which is gitignored. Re-run it
after a `Chart.lock` change.
