<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- SPDX-FileCopyrightText: 2026 Tommy Bazire -->

# Arcane (Dev) — Technical documentation

Technical documentation for integrators and contributors. End-user
instructions live in [README.md](README.md).

## Architecture

The add-on is a single s6-overlay v3 **longrun** service supervising the
official Arcane manager binary — nothing else runs in the container:

```text
Home Assistant Supervisor
        │ mounts
        │  ├─ /data                    (add-on data volume, rw)
        │  └─ /var/run/docker.sock     (docker_api, root-only)
        ▼
s6-overlay v3 (/init, root)  —  base: ghcr.io/home-assistant/<arch>-base:3.21
        ├─ s6-rc: arcane (longrun, timeout-stop 15000 ms)
        │       └─ run (with-contenv bashio)
        │               ├─ prepares /data layout, generates encryption key
        │               ├─ exports ARCANE_* environment variables
        │               └─ exec /usr/local/bin/arcane   (root, PUID/PGID=0)
        │                       ├─ HTTP listener 0.0.0.0:3552 (UI + REST API)
        │                       └─ Docker Engine API over /var/run/docker.sock
        └─ s6-rc: arcane_mqtt (longrun, non-root uid 913, opt-in)
                └─ run (with-contenv bashio)
                        ├─ idles when disabled; fails closed on bad config
                        ├─ exports MQTT_*/BRIDGE_* environment variables
                        └─ exec s6-setuidgid arcane-mqtt /usr/local/bin/arcane-mqtt
                                ├─ GET loopback 127.0.0.1:3552 (read-only API client)
                                └─ MQTT publisher (QoS 1, retained, LWT)
```

The Arcane binary is the **official upstream release**, copied unmodified
from `ghcr.io/getarcaneapp/manager:${ARCANE_UPSTREAM_VERSION}`:

- fully static Go binary (CGO_ENABLED=0) — runs as-is on the musl-based
  HA base;
- the SvelteKit UI is **embedded** in the binary (upstream `go:embed`),
  so the image needs no frontend assets;
- upstream images are distroless (no shell), which is why we copy the
  binary into the HA base instead of reusing their image directly: we need
  a shell + bashio to read options, generate the encryption key and
  integrate with the Supervisor.

### Runtime dependencies added on the HA base

`ca-certificates` (outbound TLS), `tzdata` (IANA zone resolution) and
`git` (only needed if Arcane shells out for git operations — harmless
otherwise; upstream Arcane itself documents git-based stack deployments).

## Data layout

Arcane resolves **all** of its state against `/app/data`. Upstream offers
no variable to move that path, so the Dockerfile creates
`/app/data → /data` (symlink). `/data` is the Supervisor-mounted add-on
data volume, which Home Assistant includes in its backups.

| Path | Content |
|------|---------|
| `/data/arcane.db` | SQLite database (WAL) — containers metadata, users, secrets |
| `/data/initial-admin-password` | One-time initial admin password (written ONLY when the `admin_password` option is empty) |
| `/data/projects/` | Deployed Compose stacks (`ARCANE_PROJECTS_DIRECTORY` default) |
| `/data/git/` | Git work dir for stack repositories (`ARCANE_GIT_WORK_DIR`) |
| `/data/backups/` | Volume backups created from Arcane |
| `/data/backups/db-snapshots/<timestamp>/` | Pre-start snapshots of `arcane.db` (+ WAL sidecars) made by the `run` script — 5 most recent kept |
| `/data/secrets/encryption.key` | Arcane encryption key — generated on first start, 0600 |
| `/data/options.json` | Add-on options, written by the Supervisor (0600 root) |

### Encryption key

`ARCANE_ENCRYPTION_KEY` is **mandatory** upstream (passphrase ≥ 32
characters). The `run` script generates 48 alphanumeric characters from
`/dev/urandom` on first start, persists them at
`/data/secrets/encryption.key` (0600) and exports the variable.

Consequences:

- **Back up `/data` as a whole.** Restoring the database without the key
  (or the key without the database) makes stored secrets undecryptable;
  registry credentials would then need to be re-entered.
- The key is never logged, never leaves the box, and never appears in this
  repository.

### Database state check and pre-start snapshots

Arcane **silently re-bootstraps** from an empty, truncated or absent
`arcane.db` (migrations re-run from version 0, default admin recreated,
`environments`/`agents` and settings gone). Because the recreated admin
uses the `admin_password` option value when it is set — i.e. the **same
password** the user already knows — such a loss is otherwise completely
invisible (real incident: configured agents vanished while the login kept
working).

Root cause of that incident, **fixed in 0.1.5-dev**: upstream's default
database URL is **cwd-relative** (`file:data/arcane.db`), and s6-overlay
executes run scripts from an ephemeral runtime service directory (under
`/run`), not from the Dockerfile's `WORKDIR /app`. The database therefore
never lived on the volume at all — every stop/recreate reset it. The run
script now `cd`s to `/app` **and** pins `ARCANE_DATABASE_URL` to the
absolute `/data` path (upstream pragmas kept: WAL, busy timeout, immediate
tx lock); a static regression check guards it in
`tests/test_config_validation.py`.

The `run` script therefore, **before** Arcane starts:

1. checks the SQLite header of `/data/arcane.db`;
2. on a valid database: logs `existing Arcane database found` and copies
   it (+ `-wal`/`-shm` sidecars, if present) to
   `/data/backups/db-snapshots/<timestamp>/`, keeping the 5 most recent
   (timestamped names sort chronologically);
3. otherwise: logs a loud `no valid Arcane database` warning explaining
   that a fresh bootstrap is ahead — and takes **no** snapshot, so the
   last good copies survive for a manual restore.

Restore procedure: stop the add-on, copy
`/data/backups/db-snapshots/<timestamp>/arcane.db*` back to `/data/`
(restoring `encryption.key` from the same era as well keeps stored secrets
decryptable), start the add-on. Snapshots live on the data volume and are
thus included in Home Assistant backups. This protects against database
loss/corruption — it cannot recover a deliberately wiped data folder.

## Environment mapping

| Add-on option | Environment variable | Notes |
|---------------|----------------------|-------|
| `log_level` | `ARCANE_LOG_LEVEL` | HA `warning` → Arcane `warn` |
| `app_url` | `ARCANE_APP_URL` | Only exported when non-empty |
| `admin_password` | `ARCANE_DEFAULT_ADMIN_PASSWORD` | Only exported when non-empty; consumed on first bootstrap (empty DB) |
| `ha_docker_access` | `ARCANE_LOCAL_DOCKER_ENABLED` | `false` (default) disables the LOCAL environment: no code path reaches the mounted socket; remote environments only |
| *(fixed)* | `ARCANE_DATABASE_URL` | Pinned to the absolute `file:/data/arcane.db?...` — upstream's default DSN is **cwd-relative**, and s6-overlay's run-script cwd is an ephemeral service directory (see §Database state check) |
| *(fixed)* | `ARCANE_PORT=3552` | Upstream default, matches the port mapping |
| *(fixed)* | `ARCANE_ENVIRONMENT=production`, `ARCANE_IN_CONTAINER=true` | Upstream image defaults |
| *(fixed)* | `PUID=0`, `PGID=0` | Keep root: the Docker socket is root-only |
| *(fixed)* | `TZ` | `bashio::info.timezone` (Supervisor), else `/etc/localtime` |
| *(generated)* | `ARCANE_ENCRYPTION_KEY` | See above |
| *(bridge)* | `MQTT_HOST/PORT/USERNAME/PASSWORD/SSL/CLIENT_ID/DISCOVERY_PREFIX/TOPIC_PREFIX` | Broker config resolved by the `arcane_mqtt` run script (explicit `mqtt.host` wins over Supervisor auto-discovery) |
| *(bridge)* | `BRIDGE_ARCANE_URL`, `BRIDGE_ARCANE_API_KEY`, `BRIDGE_POLL_SECONDS` | Loopback Arcane URL, Monitor-role API key, poll period (`vuln_poll_interval` × 60 s) |

Everything else is left at upstream defaults on purpose (minimal surface,
upstream-comparable behavior).

## MQTT bridge

The optional bridge (`mqtt_enabled`, default **false**) is a second s6
longrun in the same container. When disabled it idles (`sleep infinity` —
no s6 restart loop); when enabled it **fails closed** on missing
configuration (API key, resolvable broker), resolves the broker (explicit
`mqtt.host` first, else Supervisor auto-discovery of the Mosquitto add-on),
exports the configuration as environment variables and execs
`/usr/local/bin/arcane-mqtt` as the unprivileged `arcane-mqtt` user
(uid 913 — no Docker socket, no `/data` access).

- **Read-only**: GET requests only, against `http://127.0.0.1:3552` —
  `GET /api/environments` then `GET /api/agents/{id}/vulnerabilities/summary`
  per active environment (upstream v3.4.1 endpoints). It aggregates counts
  across environments; per-environment failures are logged and skipped.
- **Topics** (prefix `arcane` configurable):
  - `arcane/vulnerabilities/{total,actionable,critical,high,medium,low,unknown}`
    — counts, retained, QoS 1;
  - `arcane/vulnerabilities/last_computed` — ISO-8601 timestamp;
  - `arcane/vulnerabilities/environments` — per-environment JSON (attached
    to the `total` sensor as attributes);
  - `arcane/bridge/status` — LWT `online`/`offline` (retained).
- **Discovery**: `<discovery_prefix>/sensor/arcane_mqtt/<unique_id>/config`,
  a single device (`identifiers: [arcane-addon]`), `availability_topic` =
  `arcane/bridge/status`, `expire_after` = 3× the poll interval — a dead
  or stalled bridge turns the sensors *unavailable*, never stale.
- **Least privilege upstream**: the API key should be the **personal key
  of a dedicated Monitor-role user** — upstream scopes Monitor to
  `environments:list/read` + `vulnerabilities:list/read` (no container
  action, no scan trigger, no settings). Keys are stored SHA-256-hashed
  upstream; the raw key is shown once at creation.
- **Local environment**: with `ha_docker_access` false (default) the local
  environment (`"0"`) refuses the summary request — the bridge logs it and
  publishes remote environments only. Local *scans* additionally require
  the guard ON (Trivy runs through the local Docker daemon upstream).
- **Supply chain**: `go.sum` is committed and every module is
  checksum-verified at build time (`go mod download`, plus the
  sum.golang.org database); the binary is static (`CGO_ENABLED=0`,
  `-trimpath -ldflags="-s -w"`).

## Lifecycle

### Start

1. s6-overlay boots (root), mounts are ready, `legacy-cont-init` ran.
2. `run` creates `/data/{projects,git,backups,secrets}`, validates the
   database and snapshots it (see §Database state check), generates the
   encryption key if missing, exports the environment, then `exec`s the
   binary.
3. Arcane runs its database migrations (first start takes a few seconds —
   hence add-on `timeout: 30`). On an empty database it creates the
   default admin: with the `admin_password` option set, using that
   password (no file written); otherwise generating a random one into
   `initial-admin-password`.
4. The UI is served on port 3552; the Supervisor's `watchdog` probes
   `/api/health`.

### Stop (SIGTERM from HA)

s6-rc sends SIGTERM to the service process (native longrun supervision,
like the eebus_bridge add-on). `timeout-stop: 15000` gives Arcane a 15 s
graceful-shutdown budget — comfortably above its SQLite checkpoint work —
while staying under the add-on `timeout: 30`, so HA never flags the add-on
as errored on shutdown. A SIGKILL fallback still applies if the process
ignores SIGTERM.

### Crash

s6-rc restarts the service automatically. If Arcane exits repeatedly the
Supervisor eventually reports the add-on as failed; the watchdog health
probe (`/api/health`) also catches a hung process.

## Security review

Threat model: an attacker who can reach Arcane's UI can manage every
container of the Home Assistant box. The controls below scope what the
add-on itself exposes — they cannot make a password-protected Docker
control panel "safe" if credentials are weak.

- **Least privilege at the manifest level**: `docker_api` is the ONLY
  non-default permission (asserted by `tests/test_config_validation.py`).
  No `host_network`, `privileged`, `full_access`, `host_pid`, `host_dbus`,
  `host_ipc`, USB/GPIO/UART, ingress.
- **Root inside the container, by design**: the Supervisor mounts the
  Docker socket root-only; dropping privileges (the upstream default user
  65532) would break socket access. `PUID=0`/`PGID=0` keep the daemon
  root. This matches the official "SSH & Web Terminal" add-on in its
  `docker_api` mode. User isolation is deliberately traded for socket
  access; confinement is the container boundary + AppArmor.
- **Custom AppArmor profile** (`apparmor.txt`): grants the s6/bashio
  bootstrap, the Docker socket, `/data`, CA bundles, cgroup reads; denies
  writes to `/proc`/`/sys`; no `sys_admin`/`mount`/`ptrace`. Single
  permissive profile strategy (eebus_bridge heritage) — tighten after
  observing real denials on deployed hardware.
- **Secrets handling**: encryption key generated on-device, 0600, never
  logged; the initial admin password comes from the `admin_password`
  option (stored by the Supervisor, masked in the UI, exported as
  `ARCANE_DEFAULT_ADMIN_PASSWORD`) or, when the option is empty, is
  generated by upstream Arcane itself; nothing sensitive ships in the
  repository; `.gitignore` blocks key material.
- **Local Docker opt-in**: `ha_docker_access` defaults to false →
  `ARCANE_LOCAL_DOCKER_ENABLED=false` → `DockerHost()` fails with
  `ErrLocalDockerDisabled`, so no code path reaches the local socket;
  the UI hides local-only features (local environment management,
  self-upgrade checks, local system backups). The socket stays mounted
  (static `docker_api` permission) — the toggle is an application-level
  guard against accidental management, not a container boundary.
- **Supply chain**: upstream binary pinned to an exact version tag (never
  `latest`/`next`); upstream images are Cosign-signed; our images are
  signed keyless via GitHub Actions OIDC and assembled into a multi-arch
  manifest that is signed as well.
- **Operational warnings** (documented in the README): never
  stop/remove/restart `homeassistant` or `supervisor` containers from
  Arcane; never enable auto-update on system containers.
- **Trivy helper containers**: running a local vulnerability scan makes
  Arcane create ephemeral Trivy containers through the Docker daemon (it
  bind-mounts the socket into them — that is why self-container detection
  must work). This is upstream's design; the helper uses Arcane's pinned
  Trivy tooling image and lives only for the scan. Same trust boundary as
  Arcane itself, which can already create containers.

## Known limitations & deviations from upstream compose

| Upstream recommendation | This add-on | Impact |
|--------------------------|-------------|--------|
| `cgroup: host` | Not available to HA add-ons | Cgroup-based self-container detection is unavailable; the image carries the upstream `com.getarcaneapp.arcane="true"` label instead, which Arcane uses to find its own container through the Docker API (required by the vulnerability scanner — see §Diagnostics). |
| Ingress / reverse-proxy sub-path | Not supported upstream (#4073) | Direct port 3552 only; will be revisited when upstream merges base-path support. |
| Native TLS / `ssl:` options | Not exposed | Front Arcane with your own reverse proxy; set `app_url` so generated links stay correct. |
| Docker socket proxy | Not used | The real socket is mounted (root-only). This is inherent to running inside HA OS. |

## Bumping the packaged Arcane version

1. Check the upstream release notes:
   <https://github.com/getarcaneapp/arcane/releases>
2. Change `ARG ARCANE_UPSTREAM_VERSION=...` in `Dockerfile` (this folder).
3. Add a `Changed` entry to `CHANGELOG.md` with the new version.
4. Bump `version:` in `config.yaml` (`X.Y.Z-dev`), update the README badge.
5. Run the static checks, build locally, then validate on real hardware
   (`tests/test_checklist.md`).
6. Tag `dev-vX.Y.Z` and push — CI builds, signs and publishes the images
   and the GitHub prerelease.
7. Once validated, promote to the production add-on (`arcane/`): same
   change, version `X.Y.Z`, tag `vX.Y.Z`.

## Diagnostics

| Symptom | Cause | Resolution |
|---------|-------|------------|
| `permission denied` on `/var/run/docker.sock` in Arcane logs | Add-on installed without `docker_api` or PUID/PGID overridden | Reinstall the add-on; keep the run script's `PUID=0`/`PGID=0` |
| UI returns 404 on `/` | Accessing through HA ingress path | Use the direct URL `http://<ha-ip>:3552` (no ingress support) |
| Login fails and no `initial-admin-password` file | Admin was bootstrapped from the `admin_password` option (no file is written in that mode) | Use that password; to start over, empty the add-on data folder and restart with a fresh `admin_password` |
| Login still works but configuration (environments/agents, settings) is gone; log showed `no valid Arcane database` | Database was missing, empty or corrupted at start: Arcane re-bootstrapped a fresh one (with `admin_password` set, the recreated admin uses the same password — the loss is silent) | Stop the add-on, restore `/data/backups/db-snapshots/<timestamp>/arcane.db*` (+ the era-matching `encryption.key`) to `/data/`, restart; otherwise re-create the configuration |
| Decryption errors on secrets | Database restored without its encryption key | Restore `/data/secrets/encryption.key` together with `/data/arcane.db` |
| AppArmor denials in `dmesg` (`DENIED` … `apparmor="DENIED"`) | Confinement too tight for a path/operation | Open an issue with the denial lines; profile updated in the next `-dev` release |
| Add-on stuck in `starting` | First-start migrations exceed 30 s (slow storage) | Check logs; increase `timeout` only if confirmed — report it first |
| No "Arcane" device in HA; bridge logs broker errors | No broker running, wrong `mqtt.host`, or HA's MQTT integration listens on another broker | Install Mosquitto (auto-discovery) or set `mqtt.host`; point HA's MQTT integration at the SAME broker |
| Bridge logs `GET /api/...: HTTP 401` | API key invalid, expired, or its user lacks Monitor permissions (`environments:list` + `vulnerabilities:list`) | Re-create the Monitor user's personal API key in Arcane and update `arcane_api_key` |
| Sensors available but always 0 | No vulnerability scan has run yet (daily schedule or manual in Arcane), or local env disabled + no agents | Trigger a scan from Arcane's UI; remote agents report independently |
| Scan fails: `failed to resolve socket path "/var/run/docker.sock" to a daemon-visible host path` | Arcane could not identify its own container (image without the Arcane manager label — add-ons < 0.1.7-dev) | Update to ≥ 0.1.7-dev: the image carries the upstream `com.getarcaneapp.arcane="true"` label, self-detection and Trivy socket resolution work |

## Test plan

See [`tests/test_checklist.md`](tests/test_checklist.md) — manual,
hardware-validated checklist to run before tagging `dev-v*` and before any
promotion to the production add-on.
