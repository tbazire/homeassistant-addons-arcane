<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- SPDX-FileCopyrightText: 2026 Tommy Bazire -->

# Arcane — Home Assistant Add-ons

Home Assistant add-ons packaging [Arcane](https://github.com/getarcaneapp/arcane),
the modern Docker management web UI (containers, images, volumes, networks and
Compose stacks), for Home Assistant OS / Supervised installations.

The add-ons run the official, unmodified Arcane binary (web UI embedded)
inside the add-on container and give it access to the Docker daemon that
powers Home Assistant itself, so you can inspect and manage everything from
Arcane's UI on port `3552`.

## ⚠️ Read before installing

- **Arcane can see and control EVERY container of your Home Assistant box**:
  `homeassistant` (core), `supervisor`, all add-ons and any container you run
  yourself. Stopping or removing the wrong container (e.g. `supervisor`) WILL
  break your installation. Treat Arcane's UI with the same care as SSH access.
- **Do not enable Arcane's auto-update or apply updates** to Home Assistant
  system containers from Arcane — updating `homeassistant`/`supervisor`
  outside the Supervisor bypasses its safety logic.
- The add-on exposes Arcane on **port 3552** (HTTP, direct access — no Home
  Assistant ingress: upstream Arcane does not support base-path hosting yet,
  see [getarcaneapp/arcane#4073](https://github.com/getarcaneapp/arcane/discussions/4073)).
- Arcane ships its own authentication. The initial user is `arcane` with a
  random password written to the add-on data folder at first start (see each
  add-on's README).

## Add-ons in this repository

| Add-on folder | Add-on name | Channel | Image |
|---------------|-------------|---------|-------|
| `arcane/`     | Arcane      | stable  | `ghcr.io/tbazire/{arch}-arcane` |
| `arcane_dev/` | Arcane (Dev) | development | `ghcr.io/tbazire/{arch}-arcane-dev` |

The two add-ons are **mutually exclusive**: they use the same port (3552) and
manage the same Docker daemon — install and run only ONE of them at a time.

The dev channel receives changes first (including Arcane upstream version
bumps); a release is promoted to the stable channel only after validation on
real hardware.

## Installation

1. In Home Assistant, go to **Settings → Add-ons → Add-on Store → ⋮ →
   Repositories** and add:
   `https://github.com/tbazire/homeassistant-addons-arcane`
2. Install **Arcane** (stable) or **Arcane (Dev)**.
3. Start the add-on and use *Open Web UI*, or browse `http://<ha-ip>:3552`.
4. Log in with user `arcane` and the password from the add-on data folder
   (`initial-admin-password` file), then change it at the prompt.

Detailed installation and configuration instructions live in each add-on's
own `README.md`.

## Versioning / release flow

Both add-ons live in independent folders with their own changelog, version
and image, released via git tags:

- dev channel: version `X.Y.Z-dev`, git tag `dev-vX.Y.Z` (GitHub prerelease)
- stable channel: version `X.Y.Z`, git tag `vX.Y.Z`

Bumping the packaged Arcane upstream version is a one-line change
(`ARCANE_UPSTREAM_VERSION` in each add-on's Dockerfile), applied first in the
dev channel, validated, then promoted to the stable channel.

## License

Apache-2.0 — see [LICENSE](LICENSE). The packaged Arcane binary is upstream
software released under the BSD-3-Clause license — see [NOTICE](NOTICE).
Add-on images are signed with Sigstore Cosign (keyless, GitHub Actions OIDC).
