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

# ─── Storage directories for the runtime image, which has no shell to make them ─
FROM --platform=$BUILDPLATFORM docker.io/library/alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e AS app-dir
RUN mkdir -p /app/storage/backups

# ─── Shared runtime layer (defined exactly once) ─────────────────────────────
# Distroless has CA certificates, time zone data and a writable /tmp, and no
# shell or package manager: nothing below can use RUN.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS runtime-base
LABEL org.opencontainers.image.source="https://github.com/drzero42/nexorious" \
      org.opencontainers.image.licenses="MIT"
COPY LICENSE THIRD-PARTY.md /usr/share/doc/nexorious/
# By number, since the image has no passwd entry for it. Existing volumes
# belong to 10001, so never change it.
COPY --from=app-dir --chown=10001:10001 /app /app
WORKDIR /app
USER 10001:10001
EXPOSE 8000
# The server runs as PID 1: it starts no other program, so there is nothing to
# reap, and it drains River jobs itself on SIGTERM.
ENTRYPOINT ["/app/nexorious"]
CMD ["serve"]

# ─── Target: CI release image (prebuilt binary via buildx named context) ─────
FROM runtime-base AS runtime-ci
ARG TARGETARCH
# --chmod=0755 is required: the prebuilt binary arrives via a GitHub Actions
# artifact round-trip, which does NOT preserve the executable bit (it lands as
# 0644). --chown sets owner only, not mode, so without --chmod the binary ships
# non-executable and the container fails with "exec: ... permission denied".
COPY --from=binaries --chown=10001:10001 --chmod=0755 nexorious-linux-${TARGETARCH} /app/nexorious

# ─── Target: full source build (LAST stage = default target) ─────────────────
FROM runtime-base AS runtime
# --chmod=0755 here is a no-op safety net (the go-build binary is already 0755),
# kept so both targets guarantee an executable binary unconditionally.
COPY --from=go-build --chown=10001:10001 --chmod=0755 /out/nexorious /app/nexorious
