<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- SPDX-FileCopyrightText: 2026 Tommy Bazire -->

# Manual validation checklist — arcane_dev (dev-v0.1.0)

To run before creating the `dev-v*` tag of this channel, and before
promoting any change to the production add-on (`arcane/`).

Legend: `[ ]` to do · `[x]` done · `[!]` skipped (justify below).

- Device under test (model, HA OS version): _
- Date: _
- Packaged upstream Arcane version (Dockerfile `ARCANE_UPSTREAM_VERSION`): _

## 1. Static checks (mirror CI)

- [ ] `python -I tests/test_config_validation.py` exits 0
- [ ] yamllint passes (no error-level findings)
- [ ] shellcheck passes on `rootfs/etc/s6-overlay/s6-rc.d/arcane/run`
- [ ] SPDX headers present on owned files

## 2. Local Docker build

- [ ] `docker build --build-arg BUILD_FROM=ghcr.io/home-assistant/amd64-base:3.21 .` succeeds
- [ ] `docker build --platform linux/arm64 ...` succeeds (QEMU)
- [ ] The image contains `/usr/local/bin/arcane` and `/app/data -> /data`
- [ ] `docker run` (with a fake or real docker.sock) reaches the UI on 3552

## 3. Install & first start

- [ ] Add-on installs from the store on a real HA OS box
- [ ] Container starts; logs show "generating Arcane encryption key (first start)" once
- [ ] `/data/secrets/encryption.key` exists (0600) and is NOT regenerated on restart
- [ ] Watchdog: stopping the arcane process inside the container leads to a restart

## 4. Login & accounts

- [ ] UI reachable on http://\<ha-ip\>:3552 ("Open Web UI" button works)
- [ ] Initial login `arcane` + the `admin_password` option value (or the
      `<addon-data>/initial-admin-password` file when the option is empty)
- [ ] Password change from Arcane's user settings completes
- [ ] New credentials persist across add-on restart

## 5. Docker management (the reason for docker_api)

- [ ] With `ha_docker_access` **false** (default): the local environment
      is disabled in Arcane (no container listing/actions) — the opt-in
      guard works
- [ ] Set `ha_docker_access` to **true** and restart the add-on (this
      section requires the local environment)
- [ ] Arcane lists all containers: `homeassistant`, `supervisor`, add-ons
- [ ] Container detail pages open; logs readable
- [ ] Starting/stopping a NON-system test container works
- [ ] Volumes / images / networks pages render without errors
- [ ] **No action taken on `homeassistant` / `supervisor` during the test**

## 6. Restart resilience

- [ ] Add-on restart: Arcane reconnects, state (projects, credentials) intact
- [ ] Add-on restart: log shows `existing Arcane database found
      (/data/arcane.db, ... bytes)` and a new snapshot appears under
      `/data/backups/db-snapshots/` (5 most recent kept — older ones evicted)
- [ ] Negative test: move `/data/arcane.db` aside and restart — the startup
      log shows the `no valid Arcane database` warning, Arcane re-bootstraps
      (migrations re-run), and the PREVIOUS snapshots are left untouched;
      restore the file afterwards
- [ ] Host reboot: add-on starts on boot (`boot: auto`)

## 7. Shutdown

- [ ] Add-on stop: clean SIGTERM, s6 exits within the 15 s budget
- [ ] Add-on logs show no error on stop; HA shows no errored state

## 8. Security posture

- [ ] `dmesg` shows no AppArmor denials in normal use (UI browse, container
      list, start/stop test container)
- [ ] Encryption key never appears in logs
- [ ] `admin_password` never appears in the add-on logs

## 8b. MQTT bridge (opt-in)

- [ ] Bridge OFF by default: add-on start logs `MQTT bridge disabled
      (mqtt_enabled is false) — idling`; no MQTT connection attempted
- [ ] Enabled WITHOUT an API key: add-on fails to start with the explicit
      `arcane_api_key` error (fail closed)
- [ ] Enabled WITHOUT any broker (`mqtt.host` empty, no Mosquitto):
      explicit `no MQTT broker available` error (fail closed)
- [ ] With Mosquitto installed and a Monitor-role API key set: logs show
      `MQTT bridge starting: broker <host>:<port>` then poll lines; the
      bridge process runs as uid 913 (check with `ps` inside the container)
- [ ] Home Assistant shows the **Arcane** device with 8 sensors
      (total, actionable, critical, high, medium, low, unknown, last update)
- [ ] Sensor values match Arcane's own Vulnerabilities page
- [ ] The total sensor's attributes break the counts down per environment
- [ ] Stopping the bridge (or the broker) flips the sensors to
      **unavailable** (LWT + expire_after) — never stale values
- [ ] The MQTT password and the Arcane API key NEVER appear in the logs

## 9. Release only (tag dev-v*)

- [ ] CI build (3 arches) green; per-arch images + multi-arch manifest pushed
- [ ] Images signed (Cosign): `cosign verify` passes on manifest + per-arch
- [ ] GitHub prerelease created with the CHANGELOG section

## 10. Mutual exclusivity

- [ ] Production add-on NOT installed (or stopped) during the whole session
- [ ] Installing the production add-on afterwards and starting it while this
      one runs FAILS to bind port 3552 (expected) — document any deviation

## Notes

_
