# Changelog — Arcane (Dev)

All notable changes to the **Arcane (Dev)** add-on are documented in this
file. Format: [Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/).
Versions follow [Semantic Versioning 2.0.0](https://semver.org/spec/v2.0.0.html).
Releases are tagged `dev-vX.Y.Z` (tag = version without the `-dev` suffix)
and are always published as GitHub prereleases.

This development channel ships the same packaging code as the production
add-on (`arcane/`) but releases changes — including Arcane upstream version
bumps — before they are promoted to stable.

## [Unreleased]

_Nothing yet._

## [0.1.7-dev] - 2026-12-21

### Fixed

- Local vulnerability scans failed with `failed to resolve socket path
  "/var/run/docker.sock" to a daemon-visible host path`. Upstream Trivy
  scanning creates helper containers through the Docker daemon and must
  resolve the daemon-visible host path of the mounted socket by
  identifying Arcane's own container — cgroup-based detection is
  unavailable to HA add-ons (no `cgroup: host`) and the hostname is not a
  container name, so the image now carries the upstream manager label
  `com.getarcaneapp.arcane="true"` (the same label the official upstream
  image sets). Arcane finds itself through the Docker API label filter,
  reads its own mounts and resolves the socket correctly. Bonus: the
  scanner's auto-detected network mode now uses real container data
  instead of the bridge fallback.

## [0.1.6-dev] - 2026-12-21

### Added

- **MQTT bridge (opt-in)**: a second s6 longrun in the same container —
  `arcane-mqtt`, a small static Go binary (paho.mqtt.golang, built in the
  Dockerfile, source shared at `bridge/` between both channels) — polls
  Arcane's API with **GET requests only** and publishes aggregated
  vulnerability counts to Home Assistant via **MQTT Discovery**
  (`mqtt_enabled`, default **false**). Home Assistant gets one "Arcane"
  device with 8 sensors: total, actionable (critical+high not ignored),
  critical, high, medium, low, unknown, last update; the total sensor
  carries a per-environment breakdown as attributes.
  - Broker auto-discovery through the Supervisor (Mosquitto add-on);
    an explicit `mqtt.host` wins for external brokers; TLS supported.
  - **Least-privilege auth**: the bridge authenticates with the personal
    API key of a dedicated **Monitor-role** user (`X-Api-Key`) — Monitor
    can only list environments and read vulnerability data; it cannot
    manage containers, trigger scans or change settings.
  - **Unprivileged execution**: the bridge runs as uid 913 (`s6-setuidgid`)
    — no Docker socket, no `/data` access; loopback-only toward Arcane.
  - **Fail-safe**: fails closed on missing key/broker; retained states +
    LWT + `expire_after` (3× poll) make sensors *unavailable* instead of
    stale; per-environment API failures are logged and skipped.
  - Polling every `vuln_poll_interval` minutes (5–1440, default 15).
- CI: new `Go bridge` lint job (gofmt, go vet, go test); build workflows
  switched to the repository root as Docker context (the shared `bridge/`
  source is copied by path).

## [0.1.5-dev] - 2026-12-20

### Fixed

- **Persistent database location (root cause of the "configuration lost at
  every restart" incident).** Arcane's upstream default database URL is
  **relative** (`file:data/arcane.db?...`) and resolves against the
  process working directory. Upstream containers run with `WORKDIR /app`,
  but s6-overlay executes run scripts from its own runtime service
  directory (under `/run`, which is ephemeral) — so the SQLite database
  was created **outside the persistent `/data` volume** and vanished at
  every stop/recreate. Consequence observed on real hardware: configured
  environments/agents disappeared at each restart while the login kept
  working (every fresh bootstrap re-created the default admin with the
  `admin_password` option value — the same password). The `run` script
  now `cd`s to `/app` (where `data/` is the `/data` symlink) **and**
  exports `ARCANE_DATABASE_URL` pinned to the absolute
  `file:/data/arcane.db?...` with upstream's exact pragmas (WAL journal,
  busy timeout, immediate tx lock). Static regression guard added to
  `tests/test_config_validation.py`.

## [0.1.4-dev] - 2026-12-20

### Added

- **Database state visibility + pre-start snapshot.** Arcane silently
  re-bootstraps from an empty, truncated or absent database (migrations
  re-run from version 0, default admin recreated) — and with the
  `admin_password` option set the recreated admin uses the **same
  password**, so the loss is otherwise indistinguishable from a normal
  start (real incident: configured environments/agents vanished while the
  login kept working). The `run` script now:
  - logs whether a valid database was found at start, and emits a loud
    warning when it is absent, empty or invalid (fresh bootstrap ahead —
    previous configuration will NOT reappear);
  - snapshots `/data/arcane.db` (+ WAL sidecars) to
    `/data/backups/db-snapshots/<timestamp>/` **before** Arcane starts,
    keeping the 5 most recent; an invalid/empty database is never
    snapshotted, so the last good copies survive for manual restore.
  Snapshots live in the add-on data volume and are therefore included in
  Home Assistant backups. This protects against database loss/corruption;
  it cannot recover a deliberately wiped data folder.

## [0.1.3-dev] - 2026-12-19

### Added

- New **`ha_docker_access`** option, **false by default**: explicit
  opt-in for managing THIS Home Assistant box's Docker environment.
  With the option off, Arcane runs with upstream
  `ARCANE_LOCAL_DOCKER_ENABLED=false` and refuses every call to the
  local socket (`ErrLocalDockerDisabled`) — the UI then targets remote
  environments only (Arcane agents on other hosts), so the add-on can
  administer Docker hosts other than Home Assistant without touching
  the box. With the option on, a startup warning is logged: Arcane may
  manage ALL containers of the box (core, supervisor, add-ons).
- Note: `docker_api` still mounts the socket into the container (static
  manifest permission that cannot be conditional) — the toggle is an
  application-level guard against accidental management, not a
  container boundary.

## [0.1.2-dev] - 2026-12-19

### Added

- New **`admin_password`** option: sets the initial password of the
  default `arcane` administrator (exported as
  `ARCANE_DEFAULT_ADMIN_PASSWORD`). When set, Arcane no longer generates
  the `initial-admin-password` file inside the data directory — the
  password is chosen directly in the add-on configuration panel (masked
  `password` field). Applied on first start only (empty database);
  Arcane's default policy is enforced both upstream and by the `run`
  script with an explicit error message: at least 12 characters with an
  uppercase letter, a lowercase letter, a digit and a symbol. Leave empty
  to keep the previous generated-file flow.

## [0.1.1-dev] - 2026-12-19

### Fixed

- Startup crash (`bashio::timezone: command not found`): the s6 service
  script called a bashio function that does not exist; under `set -e` the
  error killed the service before Arcane could start. The correct
  `bashio::info.timezone` (host zone resolved through the Supervisor) is
  now used. A failed resolution no longer exports an empty `TZ` — in the
  Go runtime `$TZ=""` forces UTC, whereas no `TZ` at all follows
  `/etc/localtime` (mounted from the host).

## [0.1.0-dev] - 2026-12-19

### Added

- Initial release of the development channel.
- Packaging of upstream [Arcane](https://github.com/getarcaneapp/arcane)
  **v3.4.1** (official binary copied unmodified from
  `ghcr.io/getarcaneapp/manager:v3.4.1`; UI embedded, no build needed).
- Persistent state: `/app/data` symlinked to the Home Assistant data volume
  (`/data`) — SQLite database, Compose projects, git work dir, secrets and
  the `initial-admin-password` file all survive restarts and backups.
- Encryption key generated on first start, persisted at
  `/data/secrets/encryption.key` (0600), passed as `ARCANE_ENCRYPTION_KEY`.
- Direct port access: container port 3552 → host port 3552, `webui`
  template button, `watchdog` probing Arcane's `/api/health`.
- `docker_api: true` — the add-on's only non-default permission; Arcane
  manages the Docker daemon powering Home Assistant.
- Custom AppArmor profile (`apparmor.txt`): scoped file/network access,
  Docker socket access, cgroup reads, writes to `/proc`/`/sys` denied.
- s6-overlay v3 native longrun service (SIGTERM delivered on stop,
  `timeout-stop` 15000 ms, under the add-on `timeout: 30`).
- Options: `log_level` (mapped to `ARCANE_LOG_LEVEL`, HA `warning` →
  Arcane `warn`) and `app_url` (→ `ARCANE_APP_URL`).
- Multi-arch images aarch64 / amd64 / armv7 (armv7 included because
  upstream publishes linux/arm/v7; i386 is not published upstream).
- CI: per-arch builds with Cosign keyless signing, multi-arch manifest,
  GitHub prerelease wired to this changelog, static config validation
  tests, yamllint + shellcheck + SPDX header checks.

### Notes

- No Home Assistant ingress: upstream Arcane does not support base-path
  hosting (getarcaneapp/arcane#4073). Will be added when it merges.
- The process runs as root inside the container (Docker socket is mounted
  root-only); confinement relies on the container boundary + the AppArmor
  profile. See `DOCS.md` §Security review.

<!-- Compare links (added as releases accumulate)
[0.1.0-dev]: https://github.com/tbazire/homeassistant-addons-arcane/compare/<previous>...dev-v0.1.0
-->
