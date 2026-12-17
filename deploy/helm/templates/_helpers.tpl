{{/*
Expand the name of the chart.
*/}}
{{- define "nexorious.name" -}}
{{- include "bjw-s.common.lib.chart.names.name" . }}
{{- end }}

{{/*
Create a default fully qualified app name.
*/}}
{{- define "nexorious.fullname" -}}
{{- include "bjw-s.common.lib.chart.names.fullname" . }}
{{- end }}

{{/*
Name of the credentials secret.
*/}}
{{- define "nexorious.credentialsSecretName" -}}
{{- include "bjw-s.common.lib.chart.names.fullname" . }}-credentials
{{- end }}

{{/*
Sanitised `helm.sh/chart` label value. Mirrors the standard `helm create`
output: replaces "+" (legal in semver build metadata but illegal in a
Kubernetes label value) with "_", caps at 63 chars, and strips a trailing
"-". Needed because Flux's source-controller appends the OCI artifact
digest as build metadata (e.g. `0.0.0-dev-20260520-abc+93a225106d8d`),
which the API server otherwise rejects.
*/}}
{{- define "nexorious.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" -}}
{{- end }}

{{/*
Returns "true" when the managed credentials Secret has at least one
inline credential to write; empty string otherwise. When every credential
source is external (`*From` fields all set) and the bundled Postgres
controller is disabled, the Secret would otherwise render with metadata
but no `stringData` entries — pointless and noisy. Wrap the entire
credentials-secret.yaml body in `{{- if include "nexorious.credentialsSecretNeeded" . }}`.
*/}}
{{- define "nexorious.credentialsSecretNeeded" -}}
{{- $dbEncryptionKeyFrom := default dict .Values.nexorious.dbEncryptionKeyFrom -}}
{{- $igdbClientIdFrom := default dict .Values.nexorious.igdbClientIdFrom -}}
{{- $igdbClientSecretFrom := default dict .Values.nexorious.igdbClientSecretFrom -}}
{{- $databaseUrlFrom := default dict .Values.nexorious.databaseUrlFrom -}}
{{- $dbHostFrom := default dict .Values.nexorious.dbHostFrom -}}
{{- $dbPortFrom := default dict .Values.nexorious.dbPortFrom -}}
{{- $dbUserFrom := default dict .Values.nexorious.dbUserFrom -}}
{{- $dbPasswordFrom := default dict .Values.nexorious.dbPasswordFrom -}}
{{- $dbNameFrom := default dict .Values.nexorious.dbNameFrom -}}
{{- $pgUsernameFrom := default dict .Values.nexorious.postgresql.usernameFrom -}}
{{- $pgPasswordFrom := default dict .Values.nexorious.postgresql.passwordFrom -}}
{{- $pgDatabaseFrom := default dict .Values.nexorious.postgresql.databaseFrom -}}
{{- $omitDbUrl := or $databaseUrlFrom.name $dbHostFrom.name $dbPortFrom.name $dbUserFrom.name $dbPasswordFrom.name $dbNameFrom.name (include "nexorious.cnpgEnabled" .) -}}
{{- $pgEnabled := dig "postgresql" "enabled" true .Values.controllers -}}
{{- if or
      (not $dbEncryptionKeyFrom.name)
      (not $igdbClientIdFrom.name)
      (not $igdbClientSecretFrom.name)
      (and $pgEnabled (or (not $pgUsernameFrom.name) (not $pgPasswordFrom.name) (not $pgDatabaseFrom.name)))
      (not $omitDbUrl) -}}
true
{{- end -}}
{{- end }}

{{/*
Validate a single *From struct: both name and key must be set, or neither.
Input dict: .label (string), .from (object with .name and .key fields).
Returns an error string if invalid, empty string if valid.
Nil-safe: a nil .from is treated as an empty object.
*/}}
{{- define "nexorious._validateFrom" -}}
{{- $from := default dict .from -}}
{{- $name := dig "name" "" $from -}}
{{- $key := dig "key" "" $from -}}
{{- if and (not (empty $name)) (empty $key) -}}
{{- printf "%s: both name and key must be set, or neither" .label -}}
{{- else if and (empty $name) (not (empty $key)) -}}
{{- printf "%s: both name and key must be set, or neither" .label -}}
{{- end -}}
{{- end }}

{{/*
Validate required values.
*/}}
{{- define "nexorious.validateValues" -}}

{{/* --- *From completeness checks --- */}}
{{- $fromFields := list
  (dict "label" "dbEncryptionKeyFrom"         "from" .Values.nexorious.dbEncryptionKeyFrom)
  (dict "label" "igdbClientIdFrom"            "from" .Values.nexorious.igdbClientIdFrom)
  (dict "label" "igdbClientSecretFrom"        "from" .Values.nexorious.igdbClientSecretFrom)
  (dict "label" "databaseUrlFrom"             "from" .Values.nexorious.databaseUrlFrom)
  (dict "label" "dbHostFrom"                  "from" .Values.nexorious.dbHostFrom)
  (dict "label" "dbPortFrom"                  "from" .Values.nexorious.dbPortFrom)
  (dict "label" "dbUserFrom"                  "from" .Values.nexorious.dbUserFrom)
  (dict "label" "dbPasswordFrom"              "from" .Values.nexorious.dbPasswordFrom)
  (dict "label" "dbNameFrom"                  "from" .Values.nexorious.dbNameFrom)
  (dict "label" "postgresql.usernameFrom"     "from" .Values.nexorious.postgresql.usernameFrom)
  (dict "label" "postgresql.passwordFrom"     "from" .Values.nexorious.postgresql.passwordFrom)
  (dict "label" "postgresql.databaseFrom"     "from" .Values.nexorious.postgresql.databaseFrom)
-}}
{{- range $fromFields -}}
  {{- $err := include "nexorious._validateFrom" . -}}
  {{- if not (empty $err) -}}
    {{- fail $err -}}
  {{- end -}}
{{- end -}}

{{/* --- Non-DB credential checks (bypass when *From is configured) --- */}}
{{- $dbEncryptionKeyFromConfigured := not (empty (dig "name" "" (default dict .Values.nexorious.dbEncryptionKeyFrom))) -}}
{{- if not $dbEncryptionKeyFromConfigured -}}
  {{- if or (empty .Values.nexorious.dbEncryptionKey) (eq .Values.nexorious.dbEncryptionKey "change-me-in-production") }}
    {{- fail "nexorious.dbEncryptionKey must be set to a secure random value" }}
  {{- end }}
{{- end }}

{{- $igdbClientIdFromConfigured := not (empty (dig "name" "" (default dict .Values.nexorious.igdbClientIdFrom))) -}}
{{- if not $igdbClientIdFromConfigured -}}
  {{- if empty .Values.nexorious.igdbClientId }}
    {{- fail "nexorious.igdbClientId is required. nexorious will not function without valid IGDB credentials." }}
  {{- end }}
{{- end }}

{{- $igdbClientSecretFromConfigured := not (empty (dig "name" "" (default dict .Values.nexorious.igdbClientSecretFrom))) -}}
{{- if not $igdbClientSecretFromConfigured -}}
  {{- if empty .Values.nexorious.igdbClientSecret }}
    {{- fail "nexorious.igdbClientSecret is required. nexorious will not function without valid IGDB credentials." }}
  {{- end }}
{{- end }}

{{/* --- DB mode exclusivity check --- */}}
{{/* Mode A: inline databaseUrl */}}
{{- $modeA := not (empty .Values.nexorious.databaseUrl) -}}
{{/* Mode B: databaseUrlFrom */}}
{{- $modeB := not (empty (dig "name" "" (default dict .Values.nexorious.databaseUrlFrom))) -}}
{{/* Mode C: any individual db*From field */}}
{{- $modeC := or
  (not (empty (dig "name" "" (default dict .Values.nexorious.dbHostFrom))))
  (not (empty (dig "name" "" (default dict .Values.nexorious.dbPortFrom))))
  (not (empty (dig "name" "" (default dict .Values.nexorious.dbUserFrom))))
  (not (empty (dig "name" "" (default dict .Values.nexorious.dbPasswordFrom))))
  (not (empty (dig "name" "" (default dict .Values.nexorious.dbNameFrom))))
-}}
{{- $activeModes := 0 -}}
{{- if $modeA }}{{- $activeModes = add $activeModes 1 }}{{- end -}}
{{- if $modeB }}{{- $activeModes = add $activeModes 1 }}{{- end -}}
{{- if $modeC }}{{- $activeModes = add $activeModes 1 }}{{- end -}}
{{- if gt $activeModes 1 -}}
  {{- fail "DB connection: at most one of databaseUrl, databaseUrlFrom, or individual db*From fields may be configured" }}
{{- end -}}

{{/* --- individual db*From: all-or-nothing check --- */}}
{{/* modeC is true when ANY db*From.name is set. All five must be set together. */}}
{{- $allDbIndividual := and
  (not (empty (dig "name" "" (default dict .Values.nexorious.dbHostFrom))))
  (not (empty (dig "name" "" (default dict .Values.nexorious.dbPortFrom))))
  (not (empty (dig "name" "" (default dict .Values.nexorious.dbUserFrom))))
  (not (empty (dig "name" "" (default dict .Values.nexorious.dbPasswordFrom))))
  (not (empty (dig "name" "" (default dict .Values.nexorious.dbNameFrom))))
-}}
{{- if and $modeC (not $allDbIndividual) -}}
  {{- fail "db*From individual-keys mode: all five fields (dbHostFrom, dbPortFrom, dbUserFrom, dbPasswordFrom, dbNameFrom) must be configured together" }}
{{- end -}}

{{/* --- CloudNativePG guard --- */}}
{{/* The CNPG Cluster replaces the bundled PostgreSQL and supplies the app's
     connection itself, so it can't be combined with either. */}}
{{- $cnpgEnabled := include "nexorious.cnpgEnabled" . -}}
{{- if $cnpgEnabled -}}
  {{- $bundled := list -}}
  {{- if dig "postgresql" "enabled" true .Values.controllers -}}
    {{- $bundled = append $bundled "controllers.postgresql.enabled" -}}
  {{- end -}}
  {{- if dig "postgresql" "enabled" true (default dict .Values.service) -}}
    {{- $bundled = append $bundled "service.postgresql.enabled" -}}
  {{- end -}}
  {{- if dig "postgresql-data" "enabled" true (default dict .Values.persistence) -}}
    {{- $bundled = append $bundled "persistence.postgresql-data.enabled" -}}
  {{- end -}}
  {{- if $bundled -}}
    {{- fail (printf "cnpg.enabled replaces the bundled PostgreSQL: set %s to false" (join ", " $bundled)) -}}
  {{- end -}}
  {{- if or $modeA $modeB $modeC -}}
    {{- fail "cnpg.enabled connects the app to the CloudNativePG cluster itself: unset nexorious.databaseUrl, databaseUrlFrom and db*From" -}}
  {{- end -}}
{{- end -}}

{{/* --- postgresql-disabled guard --- */}}
{{- $postgresqlEnabled := dig "postgresql" "enabled" true .Values.controllers -}}
{{- if not $postgresqlEnabled -}}
  {{- if not (or $modeA $modeB $modeC $cnpgEnabled) -}}
    {{- fail "postgresql is disabled but no database configuration provided" }}
  {{- end -}}
{{- end -}}

{{/* --- replicas vs RWO storage guard --- */}}
{{/* The storage PVC is shared file state (cover art, uploads, backups).
     With a ReadWriteOnce access mode, replicas spread across nodes cannot
     all attach it. Refuse to render rather than deadlock at deploy time. */}}
{{- $nexReplicas := int (default 1 (dig "nexorious" "replicas" 1 .Values.controllers)) -}}
{{- $storagePvc := default dict (get .Values.persistence "storage") -}}
{{- $storageEnabled := dig "enabled" false $storagePvc -}}
{{- $storageAccessMode := dig "accessMode" "ReadWriteOnce" $storagePvc -}}
{{- if and (gt $nexReplicas 1) $storageEnabled (hasPrefix "ReadWriteOnce" $storageAccessMode) -}}
  {{- fail (printf "controllers.nexorious.replicas=%d but persistence.storage.accessMode=%s: the storage volume cannot be attached by multiple pods across nodes. Use ReadWriteMany storage (e.g. NFS) or keep replicas at 1." $nexReplicas $storageAccessMode) }}
{{- end -}}

{{/* --- postgresql password placeholder check (in-cluster only) --- */}}
{{/* Empty is fine — resolvePostgresPassword auto-generates and persists via
     lookup. We only reject the legacy literal placeholder in case someone
     copy-pastes it from older docs. */}}
{{- if $postgresqlEnabled -}}
  {{- $pw := .Values.nexorious.postgresql.password | default "" -}}
  {{- if eq $pw "change-me-in-production" -}}
    {{- fail "nexorious.postgresql.password is the literal placeholder. Leave empty to auto-generate, or set a real password (or use nexorious.postgresql.passwordFrom)." -}}
  {{- end -}}
{{- end -}}

{{- end }}

{{/*
Compute the database URL.
Uses nexorious.databaseUrl if set; otherwise builds the in-cluster URL. The
in-cluster URL connects as postgresql.appUsername, a plain role the db-role
init container sets up (#1357), not as POSTGRES_USER (a superuser).
The auto-built URL URL-encodes the password so special characters
(: @ / ? # etc.) are safe.
*/}}
{{- define "nexorious.databaseUrl" -}}
{{- if .Values.nexorious.databaseUrl -}}
{{- .Values.nexorious.databaseUrl -}}
{{- else -}}
postgresql://{{ .Values.nexorious.postgresql.appUsername }}:{{ .Values.nexorious.postgresql.password | urlquery }}@{{ include "nexorious.fullname" . }}-postgresql:5432/{{ .Values.nexorious.postgresql.database }}?sslmode=disable
{{- end -}}
{{- end }}

{{/*
Helpers for resolving secret sources via the *From pattern.
Each credential has two helpers: SecretName and SecretKey.
When *From.name is non-empty, the external secret is used.
Otherwise, falls back to the managed credentials secret.
*/}}

{{- define "nexorious.dbEncryptionKeySecretName" -}}
{{- if and .Values.nexorious.dbEncryptionKeyFrom .Values.nexorious.dbEncryptionKeyFrom.name -}}
{{- .Values.nexorious.dbEncryptionKeyFrom.name -}}
{{- else -}}
{{ include "nexorious.fullname" . }}-credentials
{{- end -}}
{{- end }}

{{- define "nexorious.dbEncryptionKeySecretKey" -}}
{{- if and .Values.nexorious.dbEncryptionKeyFrom .Values.nexorious.dbEncryptionKeyFrom.key -}}
{{- .Values.nexorious.dbEncryptionKeyFrom.key -}}
{{- else -}}
DB_ENCRYPTION_KEY
{{- end -}}
{{- end }}

{{- define "nexorious.igdbClientIdSecretName" -}}
{{- if and .Values.nexorious.igdbClientIdFrom .Values.nexorious.igdbClientIdFrom.name -}}
{{- .Values.nexorious.igdbClientIdFrom.name -}}
{{- else -}}
{{- include "nexorious.fullname" . }}-credentials
{{- end -}}
{{- end }}

{{- define "nexorious.igdbClientIdSecretKey" -}}
{{- if and .Values.nexorious.igdbClientIdFrom .Values.nexorious.igdbClientIdFrom.key -}}
{{- .Values.nexorious.igdbClientIdFrom.key -}}
{{- else -}}
IGDB_CLIENT_ID
{{- end -}}
{{- end }}

{{- define "nexorious.igdbClientSecretSecretName" -}}
{{- if and .Values.nexorious.igdbClientSecretFrom .Values.nexorious.igdbClientSecretFrom.name -}}
{{- .Values.nexorious.igdbClientSecretFrom.name -}}
{{- else -}}
{{- include "nexorious.fullname" . }}-credentials
{{- end -}}
{{- end }}

{{- define "nexorious.igdbClientSecretSecretKey" -}}
{{- if and .Values.nexorious.igdbClientSecretFrom .Values.nexorious.igdbClientSecretFrom.key -}}
{{- .Values.nexorious.igdbClientSecretFrom.key -}}
{{- else -}}
IGDB_CLIENT_SECRET
{{- end -}}
{{- end }}

{{- define "nexorious.databaseUrlSecretName" -}}
{{- if include "nexorious.cnpgEnabled" . -}}
{{- include "nexorious.cnpgClusterName" . }}-app
{{- else if and .Values.nexorious.databaseUrlFrom .Values.nexorious.databaseUrlFrom.name -}}
{{- .Values.nexorious.databaseUrlFrom.name -}}
{{- else -}}
{{- include "nexorious.fullname" . }}-credentials
{{- end -}}
{{- end }}

{{- define "nexorious.databaseUrlSecretKey" -}}
{{- if include "nexorious.cnpgEnabled" . -}}
uri
{{- else if and .Values.nexorious.databaseUrlFrom .Values.nexorious.databaseUrlFrom.key -}}
{{- .Values.nexorious.databaseUrlFrom.key -}}
{{- else -}}
DATABASE_URL
{{- end -}}
{{- end }}

{{- define "nexorious.dbHostSecretName" -}}
{{- if and .Values.nexorious.dbHostFrom .Values.nexorious.dbHostFrom.name -}}
{{- .Values.nexorious.dbHostFrom.name -}}
{{- else -}}
{{- include "nexorious.fullname" . }}-credentials
{{- end -}}
{{- end }}

{{- define "nexorious.dbHostSecretKey" -}}
{{- if and .Values.nexorious.dbHostFrom .Values.nexorious.dbHostFrom.key -}}
{{- .Values.nexorious.dbHostFrom.key -}}
{{- else -}}
_nexorious_unused
{{- end -}}
{{- end }}

{{- define "nexorious.dbPortSecretName" -}}
{{- if and .Values.nexorious.dbPortFrom .Values.nexorious.dbPortFrom.name -}}
{{- .Values.nexorious.dbPortFrom.name -}}
{{- else -}}
{{- include "nexorious.fullname" . }}-credentials
{{- end -}}
{{- end }}

{{- define "nexorious.dbPortSecretKey" -}}
{{- if and .Values.nexorious.dbPortFrom .Values.nexorious.dbPortFrom.key -}}
{{- .Values.nexorious.dbPortFrom.key -}}
{{- else -}}
_nexorious_unused
{{- end -}}
{{- end }}

{{- define "nexorious.dbUserSecretName" -}}
{{- if and .Values.nexorious.dbUserFrom .Values.nexorious.dbUserFrom.name -}}
{{- .Values.nexorious.dbUserFrom.name -}}
{{- else -}}
{{- include "nexorious.fullname" . }}-credentials
{{- end -}}
{{- end }}

{{- define "nexorious.dbUserSecretKey" -}}
{{- if and .Values.nexorious.dbUserFrom .Values.nexorious.dbUserFrom.key -}}
{{- .Values.nexorious.dbUserFrom.key -}}
{{- else -}}
_nexorious_unused
{{- end -}}
{{- end }}

{{- define "nexorious.dbPasswordSecretName" -}}
{{- if and .Values.nexorious.dbPasswordFrom .Values.nexorious.dbPasswordFrom.name -}}
{{- .Values.nexorious.dbPasswordFrom.name -}}
{{- else -}}
{{- include "nexorious.fullname" . }}-credentials
{{- end -}}
{{- end }}

{{- define "nexorious.dbPasswordSecretKey" -}}
{{- if and .Values.nexorious.dbPasswordFrom .Values.nexorious.dbPasswordFrom.key -}}
{{- .Values.nexorious.dbPasswordFrom.key -}}
{{- else -}}
_nexorious_unused
{{- end -}}
{{- end }}

{{- define "nexorious.dbNameSecretName" -}}
{{- if and .Values.nexorious.dbNameFrom .Values.nexorious.dbNameFrom.name -}}
{{- .Values.nexorious.dbNameFrom.name -}}
{{- else -}}
{{- include "nexorious.fullname" . }}-credentials
{{- end -}}
{{- end }}

{{- define "nexorious.dbNameSecretKey" -}}
{{- if and .Values.nexorious.dbNameFrom .Values.nexorious.dbNameFrom.key -}}
{{- .Values.nexorious.dbNameFrom.key -}}
{{- else -}}
_nexorious_unused
{{- end -}}
{{- end }}

{{/*
Helpers for the in-cluster Postgres pod's own credentials (POSTGRES_USER,
POSTGRES_PASSWORD, POSTGRES_DB). When nexorious.postgresql.*From.name is
set, the external secret is referenced; otherwise the managed credentials
secret is used, populated from the inline values.
*/}}

{{- define "nexorious.postgresUsernameSecretName" -}}
{{- if and .Values.nexorious.postgresql.usernameFrom .Values.nexorious.postgresql.usernameFrom.name -}}
{{- .Values.nexorious.postgresql.usernameFrom.name -}}
{{- else -}}
{{- include "nexorious.fullname" . }}-credentials
{{- end -}}
{{- end }}

{{- define "nexorious.postgresUsernameSecretKey" -}}
{{- if and .Values.nexorious.postgresql.usernameFrom .Values.nexorious.postgresql.usernameFrom.key -}}
{{- .Values.nexorious.postgresql.usernameFrom.key -}}
{{- else -}}
POSTGRES_USER
{{- end -}}
{{- end }}

{{- define "nexorious.postgresPasswordSecretName" -}}
{{- if and .Values.nexorious.postgresql.passwordFrom .Values.nexorious.postgresql.passwordFrom.name -}}
{{- .Values.nexorious.postgresql.passwordFrom.name -}}
{{- else -}}
{{- include "nexorious.fullname" . }}-credentials
{{- end -}}
{{- end }}

{{- define "nexorious.postgresPasswordSecretKey" -}}
{{- if and .Values.nexorious.postgresql.passwordFrom .Values.nexorious.postgresql.passwordFrom.key -}}
{{- .Values.nexorious.postgresql.passwordFrom.key -}}
{{- else -}}
POSTGRES_PASSWORD
{{- end -}}
{{- end }}

{{- define "nexorious.postgresDatabaseSecretName" -}}
{{- if and .Values.nexorious.postgresql.databaseFrom .Values.nexorious.postgresql.databaseFrom.name -}}
{{- .Values.nexorious.postgresql.databaseFrom.name -}}
{{- else -}}
{{- include "nexorious.fullname" . }}-credentials
{{- end -}}
{{- end }}

{{- define "nexorious.postgresDatabaseSecretKey" -}}
{{- if and .Values.nexorious.postgresql.databaseFrom .Values.nexorious.postgresql.databaseFrom.key -}}
{{- .Values.nexorious.postgresql.databaseFrom.key -}}
{{- else -}}
POSTGRES_DB
{{- end -}}
{{- end }}

{{/*
Resolve .Values.nexorious.postgresql.password when in-cluster Postgres is
enabled, the field is empty, and no passwordFrom is configured. On first
install we generate a 32-char random password; on subsequent renders we
read it back from the existing managed Secret via `lookup` so it stays
stable. The resolved value is cached into .Values so the auto-built
DATABASE_URL and credentials-secret.yaml see the same string. Call BEFORE
bjw-s.common.loader.all and credentials-secret.yaml so both see the
resolved value.

Caveat: `helm template` and `helm install --dry-run` can't `lookup`, so
they emit a freshly generated password each time. Real `helm install`
and `helm upgrade` work correctly.
*/}}
{{- define "nexorious.resolvePostgresPassword" -}}
{{- $pgEnabled := dig "postgresql" "enabled" true .Values.controllers -}}
{{- if $pgEnabled -}}
  {{- $pgPasswordFromConfigured := not (empty (dig "name" "" (default dict .Values.nexorious.postgresql.passwordFrom))) -}}
  {{- if not $pgPasswordFromConfigured -}}
    {{- $current := .Values.nexorious.postgresql.password | default "" -}}
    {{- if eq $current "" -}}
      {{- $secretName := include "nexorious.credentialsSecretName" . -}}
      {{- $existing := lookup "v1" "Secret" .Release.Namespace $secretName -}}
      {{- $existingPw := "" -}}
      {{- if and $existing $existing.data -}}
        {{- $existingPw = index $existing.data "POSTGRES_PASSWORD" | default "" | b64dec -}}
      {{- end -}}
      {{- if $existingPw -}}
        {{- $_ := set .Values.nexorious.postgresql "password" $existingPw -}}
      {{- else -}}
        {{- $_ := set .Values.nexorious.postgresql "password" (randAlphaNum 32) -}}
      {{- end -}}
    {{- end -}}
  {{- end -}}
{{- end -}}
{{- end }}

{{/*
Apply .Values.global.storageClass to every enabled persistence entry that
does not already set its own storageClass. Call BEFORE bjw-s.common.loader.all
so the loader sees the mutated values.
*/}}
{{- define "nexorious.injectGlobalStorageClass" -}}
{{- $sc := dig "storageClass" "" (default dict .Values.global) -}}
{{- if $sc -}}
  {{- range $name, $pvc := .Values.persistence -}}
    {{- if and $pvc (kindIs "map" $pvc) (dig "enabled" false $pvc) -}}
      {{- if not (hasKey $pvc "storageClass") -}}
        {{- $_ := set $pvc "storageClass" $sc -}}
      {{- end -}}
    {{- end -}}
  {{- end -}}
{{- end -}}
{{- end }}

{{/*
Inject legendary persistence entry and LEGENDARY_WORK_DIR env var when
nexorious.legendaryWorkDir is set. Call this BEFORE bjw-s.common.loader.all
so the loader sees the injected values.
*/}}
{{- define "nexorious.injectLegendaryIfEnabled" -}}
{{- if .Values.nexorious.legendaryWorkDir -}}
  {{- $_ := set .Values.persistence "legendary" (dict
      "enabled"        true
      "type"           "emptyDir"
      "advancedMounts" (dict
        "nexorious" (dict
          "main" (list (dict "path" .Values.nexorious.legendaryWorkDir))
        )
      )
  ) -}}
  {{- $_ = set .Values.controllers.nexorious.containers.main.env
      "LEGENDARY_WORK_DIR" .Values.nexorious.legendaryWorkDir -}}
{{- end -}}
{{- end }}

{{/*
Annotate the nexorious controller for Stakater Reloader when
nexorious.reloader is true (the default). Reloader then restarts the pod
whenever a Secret or ConfigMap referenced by the Deployment changes —
e.g. after rotating IGDB credentials in an externally-managed secret,
which a running pod would otherwise never pick up. The annotation is
inert when Reloader is not installed. Deliberately NOT applied to the
postgresql controller: auto-bouncing the database on secret change is
never desirable. Call BEFORE bjw-s.common.loader.all so the loader sees
the injected annotation.
*/}}
{{- define "nexorious.injectReloaderAnnotation" -}}
{{- if .Values.nexorious.reloader -}}
  {{- $annotations := default dict (get .Values.controllers.nexorious "annotations") -}}
  {{- $_ := set $annotations "reloader.stakater.com/auto" "true" -}}
  {{- $_ = set .Values.controllers.nexorious "annotations" $annotations -}}
{{- end -}}
{{- end }}

{{/*
Inject a writable /tmp emptyDir for the main container and the migrate
initContainer. Required because both run with readOnlyRootFilesystem: true
and the app uses os.MkdirTemp("", ...) to stage backup contents
(pg_dump output + cover-art copy) and to buffer multipart restore uploads
before archiving/extracting; the migrate initContainer stages its
pre-migration backup there. Call this BEFORE bjw-s.common.loader.all so
the loader sees the injected entry.
*/}}
{{- define "nexorious.injectTmpDir" -}}
  {{- $_ := set .Values.persistence "tmp" (dict
      "enabled"        true
      "type"           "emptyDir"
      "sizeLimit"      .Values.nexorious.tmpDir.sizeLimit
      "advancedMounts" (dict
        "nexorious" (dict
          "main" (list (dict "path" "/tmp"))
          "migrate" (list (dict "path" "/tmp"))
        )
      )
  ) -}}
{{- end }}

{{/*
Give the migrate initContainer every storage mount the main container has
(#1997). The pre-migration backup reads cover art from STORAGE_PATH and
writes to BACKUP_PATH, so a volume mounted on main at either path, or under
one, must be the same volume on migrate: otherwise migrate sees the storage
PVC's directory underneath it, and the backup fails, lands where main can't
see it, or leaves the cover art out. A persistence entry whose
`advancedMounts.nexorious.main` has such a path gets the same mount under
`advancedMounts.nexorious.migrate`, unless migrate already mounts that path.
Mounts elsewhere (e.g. /var/lib/legendary) are not copied.

Refuses to render when main and migrate set STORAGE_PATH or BACKUP_PATH
differently: the backup must use main's paths. Call BEFORE
bjw-s.common.loader.all, after every helper that adds persistence entries.
*/}}
{{- define "nexorious.injectMigrateStorageMounts" -}}
{{- $ctrl := .Values.controllers.nexorious -}}
{{- $mainEnv := default dict (dig "containers" "main" "env" dict $ctrl) -}}
{{- $migrateEnv := default dict (dig "initContainers" "migrate" "env" dict $ctrl) -}}
{{- range $var := list "STORAGE_PATH" "BACKUP_PATH" -}}
  {{- $mainVal := get $mainEnv $var -}}
  {{- $migrateVal := get $migrateEnv $var -}}
  {{- if ne (toJson $mainVal) (toJson $migrateVal) -}}
    {{- fail (printf "controllers.nexorious: %s must be the same on the main container (%s) and the migrate initContainer (%s): the pre-migration backup uses main's storage" $var (toJson $mainVal) (toJson $migrateVal)) -}}
  {{- end -}}
{{- end -}}
{{- $roots := list -}}
{{- range $var := list "STORAGE_PATH" "BACKUP_PATH" -}}
  {{- $val := get $mainEnv $var -}}
  {{- if and $val (kindIs "string" $val) -}}
    {{- $roots = append $roots (trimSuffix "/" $val) -}}
  {{- end -}}
{{- end -}}
{{- /* Paths migrate mounts already. A mount without a path is at /<name>. */ -}}
{{- $migratePaths := list -}}
{{- range $name, $p := .Values.persistence -}}
  {{- if and $p (kindIs "map" $p) (dig "enabled" true $p) -}}
    {{- range $m := concat (default list (dig "advancedMounts" "nexorious" "migrate" list $p)) (default list (get $p "globalMounts")) -}}
      {{- $migratePaths = append $migratePaths (trimSuffix "/" (default (printf "/%s" $name) $m.path)) -}}
    {{- end -}}
  {{- end -}}
{{- end -}}
{{- range $name, $p := .Values.persistence -}}
  {{- if and $p (kindIs "map" $p) (dig "enabled" true $p) -}}
    {{- range $m := default list (dig "advancedMounts" "nexorious" "main" list $p) -}}
      {{- $path := trimSuffix "/" (default (printf "/%s" $name) $m.path) -}}
      {{- $underRoot := false -}}
      {{- range $root := $roots -}}
        {{- if or (eq $path $root) (hasPrefix (printf "%s/" $root) $path) -}}
          {{- $underRoot = true -}}
        {{- end -}}
      {{- end -}}
      {{- if and $underRoot (not (has $path $migratePaths)) -}}
        {{- $nexMounts := $p.advancedMounts.nexorious -}}
        {{- $_ := set $nexMounts "migrate" (append (default list (get $nexMounts "migrate")) (deepCopy $m)) -}}
        {{- $migratePaths = append $migratePaths $path -}}
      {{- end -}}
    {{- end -}}
  {{- end -}}
{{- end -}}
{{- end }}

{{/*
Returns "true" when the chart wires the app to the bundled Postgres itself:
the postgresql controller is enabled and no custom DB connection
(databaseUrl, databaseUrlFrom, db*From) is configured. Only then does the
chart know the app's role and run the db-role init container.
*/}}
{{- define "nexorious.bundledDbRoleEnabled" -}}
{{- $pgEnabled := dig "postgresql" "enabled" true .Values.controllers -}}
{{- $custom := or
  (not (empty .Values.nexorious.databaseUrl))
  (not (empty (dig "name" "" (default dict .Values.nexorious.databaseUrlFrom))))
  (not (empty (dig "name" "" (default dict .Values.nexorious.dbHostFrom))))
-}}
{{- if and $pgEnabled (not $custom) -}}
true
{{- end -}}
{{- end }}

{{/*
Inject the db-role init container (#1357) ahead of migrate when the chart
wires the app to the bundled Postgres. The official postgres image creates
POSTGRES_USER as a superuser; `nexorious ensure-db-role` connects as it and
makes postgresql.appUsername a plain role that owns the database, so a
restored backup can't run programs in the database pod. It runs on every
start, which also takes over existing installs. Reuses the migrate init
container's image, securityContext and resources so overrides apply to both.
Call BEFORE bjw-s.common.loader.all.
*/}}
{{- define "nexorious.injectDbRoleInit" -}}
{{- if include "nexorious.bundledDbRoleEnabled" . -}}
  {{- $inits := .Values.controllers.nexorious.initContainers -}}
  {{- $migrate := $inits.migrate -}}
  {{- $dbRole := dict
      "image"           (deepCopy $migrate.image)
      "args"            (list "ensure-db-role")
      "securityContext" (deepCopy (default dict $migrate.securityContext))
      "resources"       (deepCopy (default dict $migrate.resources))
      "env"             (dict
        "LOG_LEVEL" "info"
        "DATABASE_URL" (dict "valueFrom" (dict "secretKeyRef" (dict
          "name" (include "nexorious.credentialsSecretName" .)
          "key"  "DATABASE_URL")))
        "DB_ADMIN_USER" (dict "valueFrom" (dict "secretKeyRef" (dict
          "name" (include "nexorious.postgresUsernameSecretName" .)
          "key"  (include "nexorious.postgresUsernameSecretKey" .))))
        "DB_ADMIN_PASSWORD" (dict "valueFrom" (dict "secretKeyRef" (dict
          "name" (include "nexorious.postgresPasswordSecretName" .)
          "key"  (include "nexorious.postgresPasswordSecretKey" .))))
      )
  -}}
  {{- $_ := set $inits "db-role" $dbRole -}}
  {{- $_ = set $migrate "dependsOn" "db-role" -}}
{{- end -}}
{{- end }}

{{/*
Returns "true" when cnpg.enabled is set: the chart renders a CloudNativePG
Cluster and connects the app to the `<cluster>-app` Secret it creates.
*/}}
{{- define "nexorious.cnpgEnabled" -}}
{{- if dig "enabled" false (default dict .Values.cnpg) -}}
true
{{- end -}}
{{- end }}

{{/*
Name of the CloudNativePG Cluster. The operator names its Secrets and
Services after it (`<name>-app`, `<name>-rw`, ...).
*/}}
{{- define "nexorious.cnpgClusterName" -}}
{{- include "nexorious.fullname" . }}-postgresql
{{- end }}

{{/*
With CloudNativePG, make the DATABASE_URL reference of the migrate init
container and the main container required. The values file marks it optional
so the other DB modes can leave it out; for CNPG it is the only connection,
and a required reference keeps the pod waiting until the operator has
created the `<cluster>-app` Secret, instead of starting without a URL.
Call BEFORE bjw-s.common.loader.all.
*/}}
{{- define "nexorious.injectCnpgDatabaseUrl" -}}
{{- if include "nexorious.cnpgEnabled" . -}}
  {{- $ctrl := .Values.controllers.nexorious -}}
  {{- $envs := list (dig "containers" "main" "env" dict $ctrl) (dig "initContainers" "migrate" "env" dict $ctrl) -}}
  {{- range $envs -}}
    {{- $ref := dig "DATABASE_URL" "valueFrom" "secretKeyRef" nil . -}}
    {{- if $ref -}}
      {{- $_ := set $ref "optional" false -}}
    {{- end -}}
  {{- end -}}
{{- end -}}
{{- end }}

{{/*
The images a new database starts on (#1839). An existing database keeps the
image it runs on, so moving a default to a new PostgreSQL major version
changes only new installs. Renovate tracks both defaults through the
`renovate:` comments (the customManagers in .github/renovate.json): keep
each value on the line after its comment.
*/}}
{{- define "nexorious.postgresqlDefaultTag" -}}
{{- /* renovate: datasource=docker depName=postgres */ -}}
19-alpine
{{- end }}

{{- define "nexorious.cnpgDefaultImageName" -}}
{{- /* renovate: datasource=docker depName=ghcr.io/cloudnative-pg/postgresql */ -}}
ghcr.io/cloudnative-pg/postgresql:19-standard-trixie
{{- end }}

{{/*
The tag of an image reference, with its digest: `18-alpine` from
`postgres:18-alpine`, `18-alpine@sha256:...` from
`postgres:18-alpine@sha256:...`. Empty when the reference has no tag.
*/}}
{{- define "nexorious.imageTag" -}}
{{- $ref := toString . -}}
{{- $digest := "" -}}
{{- if contains "@" $ref -}}
  {{- $parts := splitList "@" $ref -}}
  {{- $ref = first $parts -}}
  {{- $digest = printf "@%s" (last $parts) -}}
{{- end -}}
{{- $name := splitList "/" $ref | last -}}
{{- if contains ":" $name -}}
  {{- splitList ":" $name | last -}}{{- $digest -}}
{{- end -}}
{{- end }}

{{/*
The PostgreSQL major version an image tag starts with: `18` from
`18-alpine`. Empty when the tag doesn't start with one, such as `latest`.
*/}}
{{- define "nexorious.majorVersion" -}}
{{- regexFind "^[0-9]+" (toString .) -}}
{{- end }}

{{/*
Returns "true" when the kept tag (.kept) starts with a PostgreSQL major
version older than the one the default tag (.default) starts with. A tag
that doesn't start with a major version, such as `latest`, never is.
*/}}
{{- define "nexorious.olderMajor" -}}
{{- $kept := include "nexorious.majorVersion" .kept -}}
{{- $default := include "nexorious.majorVersion" .default -}}
{{- if and $kept $default (lt (atoi $kept) (atoi $default)) -}}
true
{{- end -}}
{{- end }}

{{/*
The tag the bundled PostgreSQL StatefulSet's `main` container runs now,
with any digest. Empty when the StatefulSet doesn't exist, and under
`helm template`, where `lookup` returns nothing.
*/}}
{{- define "nexorious.postgresqlRunningTag" -}}
{{- if dig "postgresql" "enabled" true .Values.controllers -}}
  {{- $ctrl := include "bjw-s.common.lib.controller.getByIdentifier" (dict "rootContext" . "id" "postgresql") | fromYaml -}}
  {{- $sts := lookup "apps/v1" "StatefulSet" .Release.Namespace $ctrl.name -}}
  {{- range dig "spec" "template" "spec" "containers" list (default dict $sts) -}}
    {{- if eq .name "main" -}}
      {{- include "nexorious.imageTag" .image -}}
    {{- end -}}
  {{- end -}}
{{- end -}}
{{- end }}

{{/*
The bundled PostgreSQL image tag: the one the admin set, else the one the
StatefulSet runs now, else the default for a new database.
*/}}
{{- define "nexorious.postgresqlImageTag" -}}
{{- $set := dig "postgresql" "containers" "main" "image" "tag" "" .Values.controllers | default "" | toString -}}
{{- coalesce $set (include "nexorious.postgresqlRunningTag" .) (include "nexorious.postgresqlDefaultTag" .) -}}
{{- end }}

{{/*
Set the bundled PostgreSQL image tag (nexorious.postgresqlImageTag), so a
chart upgrade that moves the default leaves an existing database on its
image. The repository stays the one from the values. Call BEFORE
bjw-s.common.loader.all.
*/}}
{{- define "nexorious.injectPostgresqlImageTag" -}}
{{- if dig "postgresql" "enabled" true .Values.controllers -}}
  {{- $_ := set .Values.controllers.postgresql.containers.main.image "tag" (include "nexorious.postgresqlImageTag" .) -}}
{{- end -}}
{{- end }}

{{/*
The chart's CloudNativePG Cluster as it is now, as JSON; `{}` when it
doesn't exist, under `helm template`, and without cnpg.enabled, where the
chart never looks it up: a lookup of a kind whose CRD is not installed
fails the render. Read it with `include "nexorious.cnpgCluster" . | fromJson`.
*/}}
{{- define "nexorious.cnpgCluster" -}}
{{- if include "nexorious.cnpgEnabled" . -}}
  {{- lookup "postgresql.cnpg.io/v1" "Cluster" .Release.Namespace (include "nexorious.cnpgClusterName" .) | default dict | toJson -}}
{{- else -}}
  {{- dict | toJson -}}
{{- end -}}
{{- end }}

{{/*
The `spec.imageName` of the chart's CloudNativePG Cluster as it is now.
Empty when the Cluster doesn't exist or has no imageName (see
nexorious.cnpgCluster).
*/}}
{{- define "nexorious.cnpgRunningImageName" -}}
{{- dig "spec" "imageName" "" (include "nexorious.cnpgCluster" . | fromJson) -}}
{{- end }}

{{/*
The CloudNativePG Cluster's `spec.imageName`: cnpg.imageName when the admin
set it; else the image the Cluster runs now; else, for a new Cluster, the
default. Empty, so the chart renders no imageName, when cnpg.extraSpec sets
imageCatalogRef or the existing Cluster has no imageName: CloudNativePG
rejects a Cluster with both.
*/}}
{{- define "nexorious.cnpgImageName" -}}
{{- if .Values.cnpg.imageName -}}
  {{- .Values.cnpg.imageName -}}
{{- else if not (hasKey (default dict .Values.cnpg.extraSpec) "imageCatalogRef") -}}
  {{- if include "nexorious.cnpgCluster" . | fromJson -}}
    {{- include "nexorious.cnpgRunningImageName" . -}}
  {{- else -}}
    {{- include "nexorious.cnpgDefaultImageName" . -}}
  {{- end -}}
{{- end -}}
{{- end }}

{{/*
The NOTES.txt message for a database kept on an older PostgreSQL major
version than a new install would get: the version available, or empty.
*/}}
{{- define "nexorious.postgresqlNewerMajor" -}}
{{- $kept := "" -}}
{{- $default := "" -}}
{{- if include "nexorious.cnpgEnabled" . -}}
  {{- $running := include "nexorious.cnpgRunningImageName" . -}}
  {{- if and $running (eq $running (include "nexorious.cnpgImageName" .)) -}}
    {{- $kept = include "nexorious.imageTag" $running -}}
    {{- $default = include "nexorious.imageTag" (include "nexorious.cnpgDefaultImageName" .) -}}
  {{- end -}}
{{- else -}}
  {{- $running := include "nexorious.postgresqlRunningTag" . -}}
  {{- if and $running (eq $running (include "nexorious.postgresqlImageTag" .)) -}}
    {{- $kept = $running -}}
    {{- $default = include "nexorious.postgresqlDefaultTag" . -}}
  {{- end -}}
{{- end -}}
{{- if include "nexorious.olderMajor" (dict "kept" $kept "default" $default) -}}
  {{- include "nexorious.majorVersion" $default -}}
{{- end -}}
{{- end }}
