# syntax=docker/dockerfile:1.29@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183

# ─── Stage 1: build the React SPA ────────────────────────────────────────────
FROM docker.io/library/node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS frontend-build
WORKDIR /src
COPY ui/frontend/package.json ui/frontend/package-lock.json ./ui/frontend/
RUN cd ui/frontend && npm ci
COPY ui/frontend ./ui/frontend
RUN cd ui/frontend && npm run build && touch dist/.gitkeep

# ─── Stage 1b: build the help served at /help/ (docs/embed.go) ───────────────
# The site reads the guides in docs/, the SPA's logo and favicons and the
# release manifest, and writes docs/dist/.
FROM docker.io/library/node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS guides-build
WORKDIR /src
COPY site/package.json site/package-lock.json ./site/
RUN cd site && npm ci
COPY site ./site
COPY docs ./docs
COPY ui/frontend/public ./ui/frontend/public
COPY .github/.release-please-manifest.json ./.github/
ENV ASTRO_TELEMETRY_DISABLED=1
RUN cd site && npm run build:help

# ─── Stage 2: build the Go binary ────────────────────────────────────────────
FROM docker.io/library/golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS go-build
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend-build /src/ui/frontend/dist ./ui/frontend/dist
COPY --from=guides-build /src/docs/dist ./docs/dist
ARG VERSION=dev
ARG COMMIT=unknown
RUN CGO_ENABLED=0 GOOS=linux \
    go build \
      -trimpath \
      -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
      -o /out/nexorious \
      ./cmd/nexorious
RUN CGO_ENABLED=0 GOOS=linux \
    go build \
      -trimpath \
      -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
      -o /out/nexctl \
      ./cmd/nexctl

# ─── Shared runtime layer (defined exactly once) ─────────────────────────────
# legendary (Epic) and nile (Amazon Games) are the storefront CLIs the sync
# adapters run. nile has no PyPI release: its tagged source is installed with
# its icon folder removed, because setuptools refuses a flat layout with two
# top-level folders ("Multiple top-level packages discovered: nile, assets").
# One patch is applied: nile 1.2.0 checks a library page's HTTP status only
# after it has read the page and decided whether another follows, so a failed
# last page is accepted and a partial library written as complete. The patch
# moves that check ahead of reading the page (deploy/docker/nile/).
#
# Renovate bumps LEGENDARY_VERSION and NILE_VERSION, and both are installed
# only if they match the sha256 pinned next to them. A legendary bump also
# runs deploy/docker/legendary/update-sha256.sh, which rewrites
# LEGENDARY_SHA256 (its wheel on PyPI). A nile bump also runs
# deploy/docker/nile/update-sha256.sh, which rewrites NILE_SHA256 and the
# install block in docs/admin/storefront-sync.md; a nile release the patch no longer
# applies to fails the build, so check whether upstream fixed the bug.
#
# legendary and nile are GPL-3.0, and the image ships a modified nile, so
# THIRD-PARTY.md and the nile patch go into /usr/share/doc/nexorious/ next to
# them: they say what was modified and where the complete source is. The
# licenses' own texts come with each package's dist-info.
#
# Backup and restore run the pg_dump/psql of the database server's major
# version (#1402), so the image ships every client this Alpine release
# packages (17 is in community, 18 and 19 in main) and names their
# directories in PG_CLIENT_PATH. When Alpine is bumped, update this list, the
# table in docs/admin/postgresql-versions.md and CI's PostgreSQL
# version (the newest client) together; a dropped client goes in the release
# notes, as servers of that version lose backups.
FROM docker.io/library/alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e AS runtime-base
# renovate: datasource=pypi depName=legendary-gl
ARG LEGENDARY_VERSION=0.21.1
ARG LEGENDARY_SHA256=e1beedfaaed45ab372b7af047c092723f62a69e65666d81ffe654c61fac09e9c
# renovate: datasource=github-releases depName=imLinguin/nile extractVersion=^v(?<version>.*)$
ARG NILE_VERSION=1.2.0
ARG NILE_SHA256=a06dd595248f0b4bf8fccf2b14a534391c94b810f725b6bbeaca92bc3ac2673d
LABEL org.opencontainers.image.source="https://github.com/drzero42/nexorious" \
      org.opencontainers.image.licenses="MIT AND GPL-3.0-or-later AND GPL-3.0-only"
COPY LICENSE THIRD-PARTY.md /usr/share/doc/nexorious/
COPY deploy/docker/nile/library-status.patch /usr/share/doc/nexorious/nile-library-status.patch
ENV PG_CLIENT_PATH=/usr/libexec/postgresql17:/usr/libexec/postgresql18:/usr/libexec/postgresql19
RUN apk add --no-cache \
      ca-certificates tini \
      postgresql17-client postgresql18-client postgresql19-client \
      python3 py3-requests py3-filelock \
      py3-protobuf py3-pycryptodome py3-pycryptodomex py3-zstandard py3-json5 py3-platformdirs \
 && apk add --no-cache --virtual .pip-tmp py3-pip py3-setuptools patch \
 && echo "legendary-gl==${LEGENDARY_VERSION} --hash=sha256:${LEGENDARY_SHA256}" > /tmp/legendary.txt \
 && pip install --no-cache-dir --break-system-packages --no-deps --require-hashes -r /tmp/legendary.txt \
 && rm /tmp/legendary.txt \
 && wget -qO /tmp/nile.tar.gz "https://github.com/imLinguin/nile/archive/refs/tags/v${NILE_VERSION}.tar.gz" \
 && echo "${NILE_SHA256}  /tmp/nile.tar.gz" | sha256sum -c - \
 && tar -xzf /tmp/nile.tar.gz -C /tmp \
 && rm -rf "/tmp/nile-${NILE_VERSION}"/assets \
 && patch -d "/tmp/nile-${NILE_VERSION}" -p1 < /usr/share/doc/nexorious/nile-library-status.patch \
 && pip install --no-cache-dir --break-system-packages --no-deps --no-build-isolation "/tmp/nile-${NILE_VERSION}" \
 && rm -rf /tmp/nile.tar.gz "/tmp/nile-${NILE_VERSION}" \
 && apk del .pip-tmp \
 && addgroup -g 10001 -S nexorious \
 && adduser -u 10001 -S -G nexorious -h /app -s /sbin/nologin nexorious
WORKDIR /app
RUN mkdir -p /app/storage/backups && chown -R nexorious:nexorious /app
USER nexorious
EXPOSE 8000
# tini runs as PID 1: it reaps the processes orphaned in the container (each
# legendary run leaves a multiprocessing helper behind, #1724) and forwards
# signals to the server, so SIGTERM still drains River jobs.
ENTRYPOINT ["/sbin/tini", "--", "/app/nexorious"]
CMD ["serve"]

# ─── Target: CI release image (prebuilt binary via buildx named context) ─────
FROM runtime-base AS runtime-ci
ARG TARGETARCH
# --chmod=0755 is required: the prebuilt binary arrives via a GitHub Actions
# artifact round-trip, which does NOT preserve the executable bit (it lands as
# 0644). --chown sets owner only, not mode, so without --chmod the binary ships
# non-executable and the container fails with "exec: ... permission denied".
COPY --from=binaries --chown=nexorious:nexorious --chmod=0755 nexorious-linux-${TARGETARCH} /app/nexorious
COPY --from=binaries --chown=nexorious:nexorious --chmod=0755 nexctl-linux-${TARGETARCH} /usr/local/bin/nexctl

# ─── Target: full source build (LAST stage = default target) ─────────────────
FROM runtime-base AS runtime
# --chmod=0755 here is a no-op safety net (the go-build binary is already 0755),
# kept so both targets guarantee an executable binary unconditionally.
COPY --from=go-build --chown=nexorious:nexorious --chmod=0755 /out/nexorious /app/nexorious
COPY --from=go-build --chown=nexorious:nexorious --chmod=0755 /out/nexctl /usr/local/bin/nexctl
