#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# SPDX-FileCopyrightText: 2026 Tommy Bazire
#
# Static validation of the arcane_dev add-on manifest (config.yaml).
#
# Pure stdlib + PyYAML, no test framework: run standalone from CI
# (lint.yaml, "addon-config" job) or from a developer shell:
#
#     python tests/test_config_validation.py
#
# Exit codes: 0 = all checks passed, 1 = at least one check failed,
# 2 = PyYAML is missing.

from pathlib import Path

EXPECTED_SLUG = "arcane_dev"
EXPECTED_ARCH = ["aarch64", "amd64", "armv7"]

# Permissions that MUST NOT appear in the manifest. The add-on needs exactly
# one non-default permission (docker_api) and nothing else. This list is the
# same as the eebus_bridge add-on's forbidden list, minus docker_api which is
# required here.
FORBIDDEN_KEYS = [
    "privileged",
    "full_access",
    "host_pid",
    "host_dbus",
    "host_ipc",
    "host_network",
    "usb",
    "gpio",
    "uart",
    "device",
    "devicetree",
    "kernel_modules",
    "udev",
]

REQUIRED_KEYS = [
    "name",
    "version",
    "slug",
    "description",
    "arch",
    "image",
    "init",
    "startup",
    "boot",
    "timeout",
    "ports",
    "webui",
    "watchdog",
    "docker_api",
    "apparmor",
    "map",
    "options",
    "schema",
    "services",
]

failures = []


def check(cond, message):
    if cond:
        print(f"OK   {message}")
    else:
        print(f"FAIL {message}")
        failures.append(message)


def main():
    try:
        import yaml
    except ImportError:
        print("PyYAML is required: pip install pyyaml")
        return 2

    addon_dir = Path(__file__).resolve().parents[1]
    repo_root = addon_dir.parents[0]
    config = yaml.safe_load((addon_dir / "config.yaml").read_text(encoding="utf-8"))

    print(f"Validating {addon_dir / 'config.yaml'}")

    # -- Required top-level keys ------------------------------------------
    for key in REQUIRED_KEYS:
        check(key in config, f"manifest declares '{key}'")

    # -- Identity ----------------------------------------------------------
    check(config.get("slug") == EXPECTED_SLUG, f"slug is '{EXPECTED_SLUG}'")
    version = config.get("version")
    check(isinstance(version, str) and version.strip() != "",
          "version is a non-empty string")
    if isinstance(version, str):
        check(version.endswith("-dev"),
              f"version '{version}' carries the '-dev' channel suffix")
    expected_image = f"ghcr.io/tbazire/{{arch}}-{EXPECTED_SLUG.replace('_', '-')}"
    check(config.get("image") == expected_image,
          f"image follows the per-arch convention ({expected_image})")
    check("Dev" in str(config.get("name")), "name marks the dev channel")

    # -- Architectures -------------------------------------------------------
    # armv7 kept because upstream Arcane publishes linux/arm/v7; i386 is not
    # published upstream, armhf/riscv64 are irrelevant for HA.
    check(config.get("arch") == EXPECTED_ARCH, f"arch is exactly {EXPECTED_ARCH}")

    # -- Security posture ----------------------------------------------------
    check(config.get("docker_api") is True,
          "docker_api is explicitly true (Docker socket mounted; the ONLY "
          "non-default permission)")
    for key in FORBIDDEN_KEYS:
        check(key not in config, f"forbidden permission '{key}' is absent")
    check("ingress" not in config,
          "no ingress key (upstream Arcane lacks base-path support)")

    # -- Lifecycle -----------------------------------------------------------
    check(config.get("init") is False, "init is false (mandatory with s6-overlay v3)")
    check(config.get("apparmor") is True, "apparmor is true (custom apparmor.txt profile)")
    check(config.get("startup") == "services", "startup is services")
    check(config.get("boot") == "auto", "boot is auto")
    check(isinstance(config.get("timeout"), int) and config["timeout"] >= 30,
          "timeout >= 30 (first-start migrations must fit)")

    # -- Port / web UI -------------------------------------------------------
    ports = config.get("ports") or {}
    check(ports.get("3552/tcp") == 3552,
          "container port 3552/tcp is mapped to host port 3552")
    webui = str(config.get("webui", ""))
    check(webui.startswith("http://") and "[HOST]" in webui and "[PORT:3552]" in webui,
          "webui points at http://[HOST]:[PORT:3552]")
    watchdog = str(config.get("watchdog", ""))
    check("/api/health" in watchdog,
          "watchdog probes Arcane's /api/health endpoint")

    # -- Data mapping ----------------------------------------------------------
    data_map = [e for e in (config.get("map") or []) if isinstance(e, dict)]
    check(
        any(e.get("type") == "data" and e.get("read_only") is False for e in data_map),
        "map grants the persistent data volume read-write",
    )

    # -- Options / schema alignment ---------------------------------------------
    options = config.get("options") or {}
    schema = config.get("schema") or {}
    for key in options:
        check(key in schema, f"option '{key}' has a schema entry")
    for key in schema:
        check(key in options, f"schema entry '{key}' has a default option value")
    check(options.get("log_level") in {"trace", "debug", "info", "warning", "error"},
          "default log_level is a valid level")
    check(options.get("app_url") == "", "default app_url is empty (direct access)")
    check(options.get("admin_password") == "",
          "default admin_password is empty (no pre-set admin credential)")
    check(str(schema.get("admin_password", "")).startswith("password"),
          "admin_password schema uses the masked 'password' type")
    check(options.get("ha_docker_access") is False,
          "default ha_docker_access is false (HA Docker environment is opt-in)")
    check(str(schema.get("ha_docker_access", "")).startswith("bool"),
          "ha_docker_access schema uses the 'bool' type")

    # -- Run script: database persistence guard --------------------------------
    # Arcane's upstream default DSN is cwd-relative ("file:data/arcane.db");
    # under s6-overlay the run script's cwd is an ephemeral runtime service
    # directory, so the database must be pinned to the absolute /data path
    # (and the process cd'ed to /app for any other relative path), or state
    # silently resets at every stop/recreate. Regression guard.
    run_script = (addon_dir / "rootfs/etc/s6-overlay/s6-rc.d/arcane/run").read_text(
        encoding="utf-8"
    )
    check("cd /app" in run_script,
          "run script cd's to /app before exec (upstream cwd for relative paths)")
    check('ARCANE_DATABASE_URL="file:/data/arcane.db?' in run_script,
          "run script pins ARCANE_DATABASE_URL to the absolute /data path")

    # -- MQTT bridge -------------------------------------------------------------
    # The bridge is an opt-in, read-only, unprivileged companion process.
    # These checks pin its security posture in the manifest and run script.
    check(options.get("mqtt_enabled") is False,
          "default mqtt_enabled is false (the MQTT bridge is opt-in)")
    mqtt_schema = schema.get("mqtt") or {}
    check(isinstance(mqtt_schema, dict) and str(mqtt_schema.get("password", "")).startswith("password"),
          "mqtt.password schema uses the masked 'password' type")
    check(isinstance(mqtt_schema, dict) and str(mqtt_schema.get("host", "")).startswith("str"),
          "mqtt.host is optional (Supervisor broker auto-discovery when empty)")
    check(options.get("arcane_api_key") == "",
          "default arcane_api_key is empty (no credential ships in the repo)")
    check(str(schema.get("arcane_api_key", "")).startswith("password"),
          "arcane_api_key schema uses the masked 'password' type")
    poll = options.get("vuln_poll_interval")
    check(isinstance(poll, int) and 5 <= poll <= 1440,
          "vuln_poll_interval default is within the documented 5-1440 range")
    check(config.get("services") == ["mqtt:want"],
          "services declares mqtt:want (optional broker, started before the add-on)")
    mqtt_script = (addon_dir / "rootfs/etc/s6-overlay/s6-rc.d/arcane_mqtt/run").read_text(
        encoding="utf-8"
    )
    check("sleep infinity" in mqtt_script,
          "arcane_mqtt run idles when disabled (no s6 restart loop)")
    check("arcane_api_key" in mqtt_script and "exit.nok" in mqtt_script,
          "arcane_mqtt run fails closed when enabled without an API key")
    check("s6-setuidgid arcane-mqtt" in mqtt_script,
          "arcane_mqtt drops privileges to the unprivileged arcane-mqtt user")
    check((repo_root / "bridge" / "cmd" / "arcane-mqtt" / "main.go").is_file(),
          "MQTT bridge Go source exists (bridge/cmd/arcane-mqtt)")
    dockerfile = (addon_dir / "Dockerfile").read_text(encoding="utf-8")
    check("bridge-builder" in dockerfile and "arcane-mqtt" in dockerfile and "adduser" in dockerfile,
          "Dockerfile builds the bridge binary and creates the unprivileged user")
    check('com.getarcaneapp.arcane="true"' in dockerfile,
          "Dockerfile carries the upstream Arcane manager label "
          "(self-container detection needed by the Trivy scanner)")

    # -- Repository LICENSE ---------------------------------------------------
    check((repo_root / "LICENSE").is_file(), "LICENSE exists at the repository root")

    if failures:
        print(f"\n{len(failures)} check(s) FAILED")
        return 1
    print("\nAll checks passed.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
