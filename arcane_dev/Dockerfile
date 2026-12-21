# syntax=docker/dockerfile:1
# SPDX-License-Identifier: Apache-2.0
# SPDX-FileCopyrightText: 2026 Tommy Bazire
#
# Dockerfile for the arcane_dev add-on (development channel).
#
# Design:
#   - We do NOT build Arcane. The runtime stage copies the official,
#     unmodified manager binary from the upstream release image
#     (ghcr.io/getarcaneapp/manager:${ARCANE_UPSTREAM_VERSION}).
#   - Upstream images are distroless (no shell) and contain exactly one
#     file: /app/arcane — a fully static Go binary (CGO_ENABLED=0) with the
#     SvelteKit UI embedded via go:embed. It therefore runs unchanged on
#     the musl-based Home Assistant add-on base.
#   - BuildKit resolves the COPY --from image manifest for the target
#     platform, so the per-arch CI build (buildx + QEMU) automatically
#     picks the amd64/arm64/armv7 upstream binary.
#   - A second artifact rides in the same container: the `arcane-mqtt`
#     bridge (source: bridge/ at the repository root, shared by both
#     channels). It is a small static Go binary polled by its own s6
#     service; it only performs GET requests against Arcane's loopback
#     API and publishes to MQTT. The builder stage runs on the CI
#     runner's platform and cross-compiles via TARGETARCH — no QEMU for
#     the Go build; only the runtime stage emulates armv7. go.sum is
#     committed: `go mod download` verifies every module against it (and
#     the sum.golang.org checksum database), keeping builds reproducible.
#   - Runtime = Home Assistant base image (s6-overlay v3 + bashio), per
#     architecture via BUILD_FROM (injected by the CI workflow). Two
#     processes: Arcane runs as root (the Supervisor mounts the Docker
#     socket root-only; docker_api), the MQTT bridge runs as the
#     unprivileged user `arcane-mqtt` (uid 913) — it needs neither the
#     socket nor /data. Confinement = container boundary + custom
#     AppArmor profile.
#
# NOTE: this Dockerfile is built with the REPOSITORY ROOT as build context
# (see .github/workflows/build-dev.yaml): `bridge/` is shared by both
# channels and `arcane_dev/rootfs/` is copied by its path.
#
# Bumping the packaged Arcane version = changing ARCANE_UPSTREAM_VERSION
# below. Done first in this dev channel, validated on real hardware, then
# promoted to the production add-on (arcane/).

ARG BUILD_FROM
ARG BUILD_ARCH
ARG BUILD_VERSION
# Upstream Arcane release to package. Pinned to an exact version tag
# (vX.Y.Z) — NEVER 'latest' or 'next'.
# https://github.com/getarcaneapp/arcane/releases
ARG ARCANE_UPSTREAM_VERSION=v3.4.1

# Official upstream image, resolved by buildx for the TARGET platform
# (multi-arch manifest: amd64/arm64/armv7). A dedicated stage is REQUIRED:
# BuildKit does not support variable expansion in `COPY --from`, so the
# ARG must be consumed by a FROM instead.
FROM ghcr.io/getarcaneapp/manager:${ARCANE_UPSTREAM_VERSION} AS upstream

# MQTT bridge builder. Cross-compiled on the runner platform (TARGETARCH
# is provided by buildx; empty in plain `docker build`, which then just
# compiles for the host — CI always sets it).
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS bridge-builder
ARG TARGETARCH
WORKDIR /src
COPY bridge/ ./
RUN go mod download \
    && CGO_ENABLED=0 GOOS=linux GOARCH="${TARGETARCH}" \
       go build -trimpath -ldflags="-s -w" -o /out/arcane-mqtt ./cmd/arcane-mqtt

# hadolint ignore=DL3006
FROM ${BUILD_FROM}
ARG BUILD_FROM
ARG BUILD_ARCH
ARG BUILD_VERSION

# Runtime dependencies of the binaries on a minimal Alpine base:
#   - ca-certificates: outbound TLS (registry checks, agent links,
#     webhooks, MQTT over TLS for the bridge)
#   - tzdata:          resolve the IANA zone name provided by bashio
#   - git:             Arcane deploys Compose stacks from git repositories;
#                      used only if the feature shells out, harmless otherwise
RUN apk add --no-cache ca-certificates tzdata git

# Arcane resolves ALL of its state against /app/data (SQLite database,
# projects directory, git work dir, initial admin password file). There is
# no environment variable to move that path, so we make /app/data a symlink
# to /data — the persistent volume mounted by Home Assistant. Everything
# Arcane persists therefore survives restarts and HA backups.
WORKDIR /app
COPY --from=upstream /app/arcane /usr/local/bin/arcane
COPY --from=bridge-builder /out/arcane-mqtt /usr/local/bin/arcane-mqtt
RUN chmod 0755 /usr/local/bin/arcane /usr/local/bin/arcane-mqtt \
    && adduser -D -H -u 913 -s /sbin/nologin arcane-mqtt \
    && mkdir -p /data \
    && ln -sfn /data /app/data

# Native s6-rc services (not the legacy /etc/services.d layout):
#   - arcane:      the manager longrun, supervised by s6-rc, which delivers
#                  SIGTERM on stop. The `timeout-stop` file (15000 ms) is
#                  the graceful-shutdown budget; it stays under the add-on
#                  `timeout: 30` so HA never flags the add-on as errored on
#                  shutdown. `dependencies.d/` files guarantee /data is
#                  mounted and HA's cont-init scripts ran before we read
#                  options; `user/contents.d/` includes services in the
#                  boot bundle.
#   - arcane_mqtt: the MQTT bridge longrun (non-root); it depends on
#                  `arcane` so the API is up before it polls.
COPY arcane_dev/rootfs/ /
RUN chmod +x /etc/s6-overlay/s6-rc.d/arcane/run \
             /etc/s6-overlay/s6-rc.d/arcane_mqtt/run

# OCI + HA labels.
LABEL io.hass.name="Arcane (Dev)" \
      io.hass.description="Development channel of the Arcane Docker management add-on for Home Assistant" \
      io.hass.type="addon" \
      org.opencontainers.image.title="Arcane (Dev)" \
      org.opencontainers.image.description="Development channel of the Arcane Docker management add-on for Home Assistant" \
      org.opencontainers.image.source="https://github.com/tbazire/homeassistant-addons-arcane" \
      org.opencontainers.image.licenses="Apache-2.0"

# Upstream Arcane manager label (docker/Dockerfile upstream carries the
# same one). Arcane uses it to FIND ITS OWN CONTAINER through the Docker
# API (self-container detection): it is required for the vulnerability
# scanner, which must resolve the daemon-visible host path of the mounted
# Docker socket before bind-mounting it into its Trivy helper containers
# — without the label, scans fail with "failed to resolve socket path ...
# to a daemon-visible host path" (the add-on cannot use cgroup:host and
# its hostname is not a container name, so the label is the only working
# detection path). HA ignores image labels; the value must stay "true"
# (upstream filters on label=com.getarcaneapp.arcane=true).
LABEL com.getarcaneapp.arcane="true"

# No CMD/ENTRYPOINT: provided by the HA base image (s6-overlay v3 [/init]).
