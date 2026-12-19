<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- SPDX-FileCopyrightText: 2026 Tommy Bazire -->

# Manual validation checklist — arcane (v0.1.0)

To run before creating the `v*` tag of the production channel. The same
change must have been validated in the dev channel first
(`arcane_dev/tests/test_checklist.md`); this checklist focuses on the
stable promotion itself.

Legend: `[ ]` to do · `[x]` done · `[!]` skipped (justify below).

- Device under test (model, HA OS version): _
- Date: _
- Packaged upstream Arcane version (Dockerfile `ARCANE_UPSTREAM_VERSION`): _
- Dev channel version(s) this release was promoted from: _

## 1. Static checks (mirror CI)

- [ ] `python -I tests/test_config_validation.py` exits 0
- [ ] yamllint passes (no error-level findings)
- [ ] shellcheck passes on `rootfs/etc/s6-overlay/s6-rc.d/arcane/run`
- [ ] SPDX headers present on owned files
- [ ] `config.yaml` version has no `-dev` suffix; slug/image/name are the stable ones

## 2. Install & first start

- [ ] Add-on installs from the store on a real HA OS box
- [ ] Container starts; logs show "generating Arcane encryption key (first start)" once
- [ ] `/data/secrets/encryption.key` exists (0600) and is NOT regenerated on restart
- [ ] First-start migrations fit the add-on `timeout: 30`

## 3. Login & accounts

- [ ] UI reachable on http://\<ha-ip\>:3552 ("Open Web UI" button works)
- [ ] Initial login `arcane` + the `admin_password` option value (or the
      add-on data folder file when the option is empty)
- [ ] Password change from Arcane's user settings completes
- [ ] New credentials persist across add-on restart

## 4. Docker management (the reason for docker_api)

- [ ] With `ha_docker_access` **false** (default): the local environment
      is disabled in Arcane (no container listing/actions) — the opt-in
      guard works
- [ ] Set `ha_docker_access` to **true** and restart the add-on (this
      section requires the local environment)
- [ ] Arcane lists all containers: `homeassistant`, `supervisor`, add-ons
- [ ] Container detail pages open; logs readable
- [ ] Starting/stopping a NON-system test container works
- [ ] **No action taken on `homeassistant` / `supervisor` during the test**

## 5. Restart resilience & shutdown

- [ ] Add-on restart: state (projects, credentials) intact
- [ ] Host reboot: add-on starts on boot (`boot: auto`)
- [ ] Add-on stop: clean SIGTERM within the 15 s budget, no errored state

## 6. Security posture

- [ ] `dmesg` shows no AppArmor denials in normal use
- [ ] Encryption key never appears in logs
- [ ] `admin_password` never appears in the add-on logs
- [ ] No secrets in the repository / in the image

## 7. Release only (tag v*)

- [ ] CI build (3 arches) green; per-arch images + multi-arch manifest pushed
- [ ] Images signed (Cosign): `cosign verify` passes on manifest + per-arch
- [ ] GitHub release created (NOT a prerelease) with the CHANGELOG section

## 8. Mutual exclusivity

- [ ] Dev add-on NOT installed (or stopped) during the whole session

## Notes

_
