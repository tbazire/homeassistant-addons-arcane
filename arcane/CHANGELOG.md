# Changelog — Arcane (production)

All notable changes to the **Arcane** add-on (production channel) are
documented in this file. Format:
[Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/). Versions
follow [Semantic Versioning 2.0.0](https://semver.org/spec/v2.0.0.html).
Releases are tagged `vX.Y.Z`; a release is a GitHub prerelease only when
its version string contains a dash (which stable releases never do).

Changes are developed and validated in the development channel
(`arcane_dev/`) before being promoted here; each stable entry references
the dev versions it was promoted from.

## [Unreleased]

_Nothing yet._

## [0.1.0] - 2026-12-19

### Added

- Initial release of the production channel — promoted from
  `arcane_dev/` **0.1.0-dev**, **0.1.1-dev**, **0.1.2-dev**,
  **0.1.3-dev**, **0.1.4-dev**, **0.1.5-dev**, **0.1.6-dev** +
  **0.1.7-dev**.
- Packaging of upstream [Arcane](https://github.com/getarcaneapp/arcane)
  **v3.4.1** (official binary copied unmodified from
  `ghcr.io/getarcaneapp/manager:v3.4.1`; UI embedded, no build needed).
- Persistent state: `/app/data` symlinked to the Home Assistant data
  volume (`/data`) — SQLite database, Compose projects, git work dir,
  secrets and the `initial-admin-password` file all survive restarts and
  backups.
- Encryption key generated on first start, persisted at
  `/data/secrets/encryption.key` (0600), passed as
  `ARCANE_ENCRYPTION_KEY`.
- Direct port access: container port 3552 → host port 3552, `webui`
  template button, `watchdog` probing Arcane's `/api/health`.
- `docker_api: true` — the add-on's only non-default permission; Arcane
  manages the Docker daemon powering Home Assistant.
- Custom AppArmor profile (`apparmor.txt`): scoped file/network access,
  Docker socket access, cgroup reads, writes to `/proc`/`/sys` denied.
- s6-overlay v3 native longrun service (SIGTERM delivered on stop,
  `timeout-stop` 15000 ms, under the add-on `timeout: 30`).
- Options: `log_level` (mapped to `ARCANE_LOG_LEVEL`, HA `warning` →
  Arcane `warn`), `app_url` (→ `ARCANE_APP_URL`), `admin_password`
  (→ `ARCANE_DEFAULT_ADMIN_PASSWORD`; when set, the initial `arcane`
  admin is created with it on first start and no
  `initial-admin-password` file is generated; Arcane's default policy
  enforced: ≥ 12 chars, upper/lower/digit/symbol) and `ha_docker_access`
  (→ `ARCANE_LOCAL_DOCKER_ENABLED`, **false by default**: the local Home
  Assistant Docker environment is disabled until explicitly enabled;
  remote environments only).
- Database state visibility + pre-start snapshots: the `run` script
  validates `/data/arcane.db` before Arcane starts, snapshots it (with
  WAL sidecars) to `/data/backups/db-snapshots/` (5 most recent kept) and
  logs a loud warning when the database is missing/invalid. Arcane
  silently re-bootstraps from an empty database — and with
  `admin_password` set the recreated admin uses the same password, so
  such a loss is otherwise invisible (real incident: configured agents
  vanished while the login kept working).
- **MQTT bridge (opt-in)**: a second s6 longrun in the same container —
  `arcane-mqtt`, a small static Go binary (source shared at `bridge/`) —
  polls Arcane's API with **GET requests only** and publishes aggregated
  vulnerability counts to Home Assistant via **MQTT Discovery**
  (`mqtt_enabled`, default **false**): one "Arcane" device with 8 sensors
  (total, actionable, critical/high/medium/low/unknown, last update;
  per-environment breakdown as attributes). Broker auto-discovered from
  the Supervisor (Mosquitto add-on) or explicit `mqtt.host`; TLS
  supported. **Least-privilege auth** via the personal API key of a
  dedicated Monitor-role user (`X-Api-Key`) — read-only upstream, no
  container actions. The bridge runs **unprivileged** (uid 913),
  loopback-only toward Arcane; fails closed on missing key/broker;
  retained states + LWT + `expire_after` keep sensors honest.
  Polling every `vuln_poll_interval` minutes (5–1440, default 15).
- Multi-arch images aarch64 / amd64 / armv7 (armv7 included because
  upstream publishes linux/arm/v7; i386 is not published upstream).
- CI: per-arch builds with Cosign keyless signing, multi-arch manifest,
  GitHub release wired to this changelog, static config validation tests,
  yamllint + shellcheck + SPDX header checks, and a Go lint/test job for
  the MQTT bridge.

### Fixed

- s6 service script called the nonexistent `bashio::timezone` function,
  crashing the add-on at startup (`command not found` under `set -e`).
  Now uses `bashio::info.timezone` (host zone via the Supervisor) and
  never exports an empty `TZ` (Go would force UTC; without `TZ` Arcane
  follows `/etc/localtime`, mounted from the host).
- **Persistent database location.** Arcane's upstream default database
  URL is relative (`file:data/arcane.db`) and resolved against the
  process cwd — which under s6-overlay is an ephemeral runtime service
  directory, not `/app`: the SQLite database was created outside the
  persistent volume and vanished at every stop/recreate. The `run`
  script now `cd`s to `/app` and pins `ARCANE_DATABASE_URL` to the
  absolute `/data` path (upstream pragmas kept: WAL, busy timeout,
  immediate tx lock).
- **Local vulnerability scans.** Upstream Trivy scanning must identify
  Arcane's own container to resolve the daemon-visible host path of the
  mounted Docker socket; cgroup detection is unavailable to HA add-ons,
  so scans failed with `failed to resolve socket path … to a
  daemon-visible host path`. The image carries the upstream manager
  label `com.getarcaneapp.arcane="true"`, letting Arcane find itself
  through the Docker API (and derive the scanner's network mode).

### Notes

- No Home Assistant ingress: upstream Arcane does not support base-path
  hosting (getarcaneapp/arcane#4073). Will be added when it merges.
- The process runs as root inside the container (Docker socket is mounted
  root-only); confinement relies on the container boundary + the AppArmor
  profile. See `DOCS.md` §Security review.

<!-- Compare links (added as releases accumulate)
[0.1.0]: https://github.com/tbazire/homeassistant-addons-arcane/compare/<previous>...v0.1.0
-->
