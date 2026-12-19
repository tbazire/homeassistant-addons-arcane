# syntax=docker/dockerfile:1
# SPDX-License-Identifier: Apache-2.0
# SPDX-FileCopyrightText: 2026 Tommy Bazire
#
# Dockerfile for the arcane add-on (production channel).
#
# Design (same as the development channel — see arcane_dev/Dockerfile):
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
#   - Runtime = Home Assistant base image (s6-overlay v3 + bashio), per
#     architecture via BUILD_FROM (injected by the CI workflow). The
#     process runs as root inside the container: the Supervisor mounts the
#     Docker socket root-only (docker_api) and Arcane must be able to use
#     it. Confinement = container boundary + custom AppArmor profile.
#
# This production channel is promoted from arcane_dev/ after validation on
# real hardware: ARCANE_UPSTREAM_VERSION below is only bumped here after
# the same bump has been validated in the dev channel.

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

# hadolint ignore=DL3006
FROM ${BUILD_FROM}
ARG BUILD_FROM
ARG BUILD_ARCH
ARG BUILD_VERSION

# Runtime dependencies of the upstream binary on a minimal Alpine base:
#   - ca-certificates: outbound TLS (registry checks, agent links, webhooks)
#   - tzdata:          resolve the IANA zone name provided by bashio::timezone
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
RUN chmod 0755 /usr/local/bin/arcane \
    && mkdir -p /data \
    && ln -sfn /data /app/data

# Native s6-rc service (not the legacy /etc/services.d layout): the add-on
# is a longrun supervised by s6-rc itself, which delivers SIGTERM to the
# service process on stop. The `timeout-stop` file (15000 ms) is the
# graceful-shutdown budget; it stays under the add-on `timeout: 30` so HA
# never flags the add-on as errored on shutdown. `dependencies.d/` files
# guarantee /data is mounted and HA's cont-init scripts ran before we read
# options; `user/contents.d/` includes the service in the boot bundle.
COPY rootfs/ /
RUN chmod +x /etc/s6-overlay/s6-rc.d/arcane/run

# OCI + HA labels.
LABEL io.hass.name="Arcane" \
      io.hass.description="Arcane Docker management add-on for Home Assistant" \
      io.hass.type="addon" \
      org.opencontainers.image.title="Arcane" \
      org.opencontainers.image.description="Arcane Docker management add-on for Home Assistant" \
      org.opencontainers.image.source="https://github.com/tbazire/homeassistant-addons-arcane" \
      org.opencontainers.image.licenses="Apache-2.0"

# No CMD/ENTRYPOINT: provided by the HA base image (s6-overlay v3 [/init]).
