<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- SPDX-FileCopyrightText: 2026 Tommy Bazire -->

# Arcane (Dev)

![Channel][channel_dev]
![Version][version_dev]
![License][license_badge]

> **Development channel of the Arcane add-on.** It receives changes first —
> including Arcane upstream version bumps — so you can preview upcoming
> releases. Install it only if you are comfortable testing pre-release
> software; the stable [`arcane/`](../arcane) add-on is promoted from this
> channel after validation on real hardware.

[Arcane](https://getarcane.app) is a modern, self-hosted Docker management
web UI (containers, images, volumes, networks and Compose stacks). This
add-on runs the official, unmodified Arcane binary inside a supervised
container and gives it access to the Docker daemon that powers Home
Assistant itself.

## ⚠️ Mutually exclusive with the production add-on

This add-on binds the **same port (3552)** and manages the **same Docker
daemon** as the production `Arcane` add-on. **Do not run both at the same
time** on one Home Assistant instance.

## ⚠️ Handle with care

Arcane can see and control **every container of your Home Assistant box**:
`homeassistant` (core), `supervisor`, all add-ons and any container you run
yourself. Stopping or removing the wrong container **WILL break your
installation**. Do not enable Arcane's auto-update on Home Assistant system
containers — updating `homeassistant`/`supervisor` outside the Supervisor
bypasses its safety logic.

## How it works

```text
┌─────────────────────────── Home Assistant OS / Supervised ───────────────────────────┐
│                                                                                      │
│  ┌── Browser ───────────┐         ┌── arcane add-on container ─────────────────────┐  │
│  │                      │  HTTP   │                                                │  │
│  │  http://ha:3552  ────┼────────►│  /usr/local/bin/arcane (official upstream      │  │
│  │  (Open Web UI)       │  :3552  │  binary, SvelteKit UI embedded, Go backend)    │  │
│  └──────────────────────┘         │        │                                       │  │
│                                   │        │ Docker Engine API (Unix socket)       │  │
│                                   │        ▼                                       │  │
│                                   │  /var/run/docker.sock  (docker_api: true)      │  │
│                                   └────────┬───────────────────────────────────────┘  │
│                                            │                                          │
│                                   ┌────────▼──────────────────────────────────┐       │
│                                   │  Docker daemon: homeassistant, supervisor,│       │
│                                   │  add-ons, your containers                 │       │
│                                   └───────────────────────────────────────────┘       │
└──────────────────────────────────────────────────────────────────────────────────────┘
```

- The upstream binary is copied **as-is** from the official Arcane release
  image (tag pinned by `ARCANE_UPSTREAM_VERSION` in the Dockerfile).
- Everything Arcane persists (SQLite database, Compose projects, secrets)
  lives in the add-on's `/data` — backed up by Home Assistant.
- An encryption key is generated on first start and stored in
  `/data/secrets/encryption.key` (0600). **It never leaves your box**: if
  you delete it, Arcane can no longer decrypt its stored secrets and they
  must be re-entered.
- Before every start, the add-on checks Arcane's database and snapshots it
  to `/data/backups/db-snapshots/` (5 most recent kept). If the database is
  missing, empty or invalid, a loud startup warning is logged — Arcane
  would otherwise silently re-bootstrap a fresh database, and with the
  `admin_password` option set the recreated admin uses the **same
  password**, making the loss invisible.

## Prerequisites

- Home Assistant OS or Supervised installation (the add-on needs the
  Supervisor's `docker_api` support).
- A recent browser — Arcane's UI is a modern SPA.

## Installation

1. Add this repository to the Add-on Store:
   **Settings → Add-ons → Add-on Store → ⋮ → Repositories**, then add
   `https://github.com/tbazire/homeassistant-addons-arcane`.
2. Install **Arcane (Dev)**. Do **not** install it alongside the production
   add-on (see above).
3. Start the add-on. The first start generates the encryption key and runs
   Arcane's database migrations (may take a few seconds).
4. Open the UI via *Open Web UI* or `http://<ha-ip>:3552`.

## First login

Arcane creates an initial admin user on first start:

- **Username**: `arcane`
- **Password**: the value of the **`admin_password`** option (recommended:
  set it BEFORE starting the add-on for the first time). Arcane's default
  password policy applies: at least 12 characters with an uppercase
  letter, a lowercase letter, a digit and a symbol.
- If `admin_password` is left **empty**, a random password is generated
  and written to the add-on *data* directory (not `addon_configs`), i.e.
  `/usr/share/hassio/addons/data/arcane_dev/initial-admin-password` on the
  host — via SSH, or via the Samba `share` share:
  `share/hassio/addons/data/arcane_dev/initial-admin-password`.
- The password is only consumed when the database is empty (first start):
  changing the option later does not reset an existing admin's password.

## Configuration

| Option | Default | Description |
|--------|---------|-------------|
| `log_level` | `info` | Add-on and Arcane log verbosity (`trace` … `error`). |
| `app_url` | *(empty)* | Public URL when Arcane is **not** reached through `http://host:3552` (e.g. behind a reverse proxy). Passed to Arcane as `ARCANE_APP_URL`. Leave empty for normal direct access. |
| `admin_password` | *(empty)* | Initial password of the default `arcane` admin, applied on **first start only** (empty database). Passed to Arcane as `ARCANE_DEFAULT_ADMIN_PASSWORD`; when set, no `initial-admin-password` file is generated. Policy: ≥ 12 chars, upper/lower/digit/symbol. |
| `ha_docker_access` | `false` | **Opt-in guard.** When **false** (default), Arcane only manages **remote** Docker environments (Arcane agents on other hosts) and cannot touch this Home Assistant box (`ARCANE_LOCAL_DOCKER_ENABLED=false`). Set to **true** to let Arcane manage this box's containers — including system ones. Applies after an add-on restart. |
| `mqtt_enabled` | `false` | **Opt-in MQTT bridge** (see §MQTT below). When **true**, a separate read-only process polls Arcane's API and publishes vulnerability counts to Home Assistant via MQTT Discovery. Requires `arcane_api_key` and an MQTT broker (Mosquitto add-on auto-discovered). |
| `mqtt.host` / `mqtt.port` | *(empty)* / `1883` | Broker address. Leave the host **empty** to auto-discover the Mosquitto broker add-on through the Supervisor; an explicit host always wins (external broker). |
| `mqtt.user` / `mqtt.password` | *(empty)* | Broker credentials (masked password; only used when a username is set). |
| `mqtt.ssl` | `false` | Connect to the broker over TLS (system CA store; typically port 8883). |
| `mqtt.discovery_prefix` | `homeassistant` | HA MQTT Discovery prefix. |
| `mqtt.prefix` | `arcane` | Prefix of the bridge's state topics (`arcane/vulnerabilities/…`, `arcane/bridge/status`). |
| `arcane_api_key` | *(empty)* | **Required when the bridge is ON.** Personal API key (`arc_…`) of a dedicated **Monitor-role** user created in Arcane — see §MQTT below. Masked in the UI, never logged. |
| `vuln_poll_interval` | `15` | Polling period in minutes (5–1440). Sensors go *unavailable* after 3 intervals without an update. |

**Note — no Home Assistant ingress (yet):** upstream Arcane does not support
serving the UI under a base path
([getarcaneapp/arcane#4073](https://github.com/getarcaneapp/arcane/discussions/4073)),
so the add-on exposes the direct port `3552` instead. When upstream lands
base-path support, the ingress will be added to this add-on.

## MQTT — vulnerability data in Home Assistant

An **opt-in bridge** (`mqtt_enabled`, default **false**) runs inside the
same container, next to Arcane. It polls Arcane's API (**GET requests
only**) every `vuln_poll_interval` minutes and publishes the aggregated
vulnerability counts of every environment (local + agents) to MQTT
Discovery — Home Assistant then shows an **Arcane** device with 8 sensors:
total, actionable (critical+high not ignored), critical, high, medium, low,
unknown, and last update. The *total* sensor carries a per-environment
breakdown as attributes.

**Setup**

1. Install the **Mosquitto broker** add-on (or use an external broker via
   `mqtt.host`) — auto-discovery means no other broker setting is needed.
2. In Arcane's UI, create a **dedicated user with the Monitor role**, then
   create a **personal API key** for it. Monitor can list environments and
   read vulnerability data — it **cannot** manage containers, trigger
   scans or change settings, so even a leaked key stays read-only.
3. Paste the key into the `arcane_api_key` option, turn `mqtt_enabled` on,
   save and restart the add-on.

**Security posture**

- Read-only by construction: the bridge performs GET requests only — it
  never triggers scans and never touches containers.
- Runs as an **unprivileged user** (uid 913): no access to the Docker
  socket, no write access to `/data`.
- Talks to Arcane over **loopback only**; no port is exposed.
- Credentials (`arcane_api_key`, `mqtt.password`) are masked in the UI and
  never logged.
- Sensors go **unavailable** (last-will + expiry) when the bridge or the
  broker dies — never stale values.

## Security

- The add-on requests **exactly one** non-default permission:
  `docker_api` (the Docker socket). No `host_network`, no privileged mode,
  no USB/GPIO/UART, no host PID/DBus/IPC.
- The process runs as **root inside the container** because the Supervisor
  mounts the Docker socket root-only. Confinement is provided by the
  container boundary + a **custom AppArmor profile** (`apparmor.txt`) that
  scopes file/network access (including the socket) and denies writes to
  `/proc` and `/sys`.
- Managing the **Home Assistant Docker environment is opt-in**: the
  `ha_docker_access` option defaults to **false**, and Arcane then refuses
  every call to the local socket (upstream `ARCANE_LOCAL_DOCKER_ENABLED=false`)
  — the add-on can administer remote Docker hosts only. Note: the socket
  remains mounted in the container (`docker_api` is a static permission);
  the toggle guards against accidental management, it is not a container
  boundary.
- No secrets ship in this repository: the encryption key is generated on
  first start and persisted locally; the initial admin password comes from
  the `admin_password` option (stored by the Supervisor, masked in the UI)
  or is generated by Arcane itself when the option is empty.
- Published images are **signed with Sigstore Cosign** (keyless, GitHub
  Actions OIDC) and assembled into a multi-arch manifest
  (`cosign verify ghcr.io/tbazire/arcane-dev:<version>`).
- The optional MQTT bridge is **read-only and unprivileged**: GET requests
  only, uid 913, loopback-only toward Arcane, masked credentials, sensors
  go unavailable instead of showing stale values.

## Troubleshooting

| Symptom | Likely cause | Fix |
|---------|--------------|-----|
| Add-on fails to start, logs mention the Docker socket | Add-on started without `docker_api` | Reinstall/update the add-on; `docker_api: true` is mandatory |
| UI unreachable on 3552 | Production add-on running simultaneously | Stop/uninstall the other channel (mutually exclusive) |
| `port is already allocated` | Another service binds 3552 | Change the host port mapping in the add-on config |
| Login fails / password lost | Credentials unknown or lost | See DOCS.md §Diagnostics; to start over on an EMPTY data folder, set `admin_password` and restart |
| Login still works but configuration (environments/agents, settings) is gone | **Add-on < 0.1.5-dev:** the SQLite database was stored outside the persistent volume (upstream default DB URL is cwd-relative; s6-overlay's run-script cwd is ephemeral) — every restart silently reset it, and with `admin_password` set the recreated admin reused the same password | Update to ≥ 0.1.5-dev and re-create the configuration **once** — it now persists across restarts; `/data/backups/db-snapshots/` guards future losses |
| No "Arcane" device in Home Assistant | Bridge disabled, no broker reachable, or the MQTT integration listens on another broker than the bridge | Check the logs for `MQTT bridge disabled` / broker errors; make sure HA's MQTT integration points at the SAME broker (discovery prefix `homeassistant`) |
| Bridge logs `HTTP 401`/`403` | Invalid/expired API key, or the key's user lacks Monitor permissions (needs `environments:list` + `vulnerabilities:list`) | Re-create the personal API key of the Monitor user and update the `arcane_api_key` option |
| Sensors stay empty / counts of 0 | No vulnerability scan has run yet (scans are daily-scheduled or manual in Arcane), or the local environment is disabled (`ha_docker_access` off) and no agents exist | Trigger a scan from Arcane's UI or wait for the schedule; remote agents report independently |
| Decryption errors after restoring a backup | Encryption key mismatch | Restore `/data/secrets/encryption.key` together with the database |
| AppArmor denials in `dmesg` | Untested confinement edge case | Please open an issue with the denial lines |

## Reporting bugs

Open a GitHub issue on
[tbazire/homeassistant-addons-arcane](https://github.com/tbazire/homeassistant-addons-arcane/issues)
with: add-on version, HA type/OS version, the `ARCANE_UPSTREAM_VERSION`
being packaged, and relevant add-on logs (log level `debug`).
Upstream Arcane bugs belong in
[getarcaneapp/arcane](https://github.com/getarcaneapp/arcane/issues).

## License

Apache-2.0 for the packaging — see
[LICENSE](../LICENSE). The packaged Arcane binary is upstream software
released under the BSD-3-Clause license — see [NOTICE](../NOTICE).

[channel_dev]: https://img.shields.io/badge/channel-dev-orange
[version_dev]: https://img.shields.io/badge/version-0.1.0--dev-blue
[license_badge]: https://img.shields.io/badge/license-Apache--2.0-green
