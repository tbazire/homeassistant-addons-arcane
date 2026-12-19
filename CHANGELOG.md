# Changelog

All notable changes to this repository are documented in this file.

Per-add-on details live in each add-on's own changelog:

- `arcane/CHANGELOG.md` (stable channel)
- `arcane_dev/CHANGELOG.md` (development channel)

Format: [Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/).
Versions follow [Semantic Versioning 2.0.0](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

_Nothing yet._

## [0.1.0] - 2026-12-19

### Added

- Initial repository with two independent add-on folders:
  `arcane/` (stable) and `arcane_dev/` (development), both packaging
  upstream [Arcane](https://github.com/getarcaneapp/arcane) v3.4.1.
- Multi-arch images (aarch64, amd64, armv7), Cosign keyless signing,
  multi-arch manifests, GitHub Releases wired to per-add-on changelogs.
- CI: build (stable + dev), release (stable + dev), lint (yamllint,
  shellcheck, SPDX headers, add-on config validation tests).
