# Changelog

All notable changes to Holdtemp are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/). Every build also carries a build
number (the CI run number), shown by `holdtemp version` and in the app under
Settings → About.

## [Unreleased]

## [0.1.0] - 2026-12-10

First public release.

### Added

- **Hub** (`holdtemp serve`): one Go binary for a Raspberry Pi, an old PC or
  Docker. SQLite by default, PostgreSQL optional; schema migrations built in.
- **Sensor drivers** (MIT licensed, `drivers/`): RuuviTag data formats 3 and 5,
  BTHome v2 (Shelly BLU H&T, pvvx), Xiaomi LYWSD03MMC/MHO-C401/CGG1 with the
  ATC1441 or pvvx firmware, Govee H5072/H5075/H5101/H5102/H5174/H5177/H5074 and
  SwitchBot Meter / Meter Plus. Raw advertisements from gateways are decoded
  too.
- **Ingest** from the built-in BLE scanner (Linux/BlueZ), MQTT (Holdtemp
  collectors, Theengs Gateway/OpenMQTTGateway, Ruuvi Gateway, ESPHome-style
  single values) and HTTP (generic JSON, Ruuvi Gateway, Ruuvi Station app).
- **`holdtemp collect`**: forwards a second Pi's nearby sensors over MQTT.
- A small built-in MQTT 3.1.1 client (TCP or TLS, keep-alive, last will,
  automatic reconnection), so the hub has no third-party MQTT dependency.
- **Alarms** per unit with an alarm delay that rides out door openings,
  hysteresis before clearing, hourly repeats until acknowledged, sensor
  offline and low battery alerts, and a morning summary.
- **Cooling wizard** following FDA Food Code 3-501.14: 135 °F → 70 °F within
  2 hours and → 41 °F within 6 hours in total, or 4 hours for room-temperature
  ingredients; warnings before each deadline, reminders to probe, and the
  reheat-or-discard decision recorded when a stage is missed.
- **One-tap checks** for hot holding, cold holding, reheating and receiving,
  with pass/fail shown as you type and a required corrective action when a
  check fails. Entries are stamped by the hub and cannot be backdated.
- **Notifications** to ntfy, SMS through Twilio and JSON webhooks, each
  channel in its own language and unit; MQTT publishes unit state and alerts
  for Home Assistant and similar.
- **Progressive web app** in English, Spanish and Simplified Chinese: live
  dashboard, unit charts with a table view, check keypad, cooling timers,
  settings for units, sensors (with calibration offsets) and staff, light and
  dark themes, optional staff and admin PINs.
- **Inspection report**: one button prints a week (or any range) of unit
  logs, manual checks, cooling logs and alarms with corrective actions, in any
  of the three languages and either unit; custom templates for local health
  department formats; CSV exports.
- **`holdtemp demo`**: a simulated kitchen with a week of history.
- Release tooling: GoReleaser archives for Linux (amd64, arm64, armv6, armv7),
  macOS and Windows; `.deb` and `.rpm` packages with a hardened systemd
  service; multi-arch container images on GHCR; CI with tests on SQLite,
  PostgreSQL and a real Mosquitto broker, fuzzing, staticcheck, govulncheck
  and CodeQL. Builds use the latest stable Go.

[Unreleased]: https://github.com/lobojoel2003/Holdtemp/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/lobojoel2003/Holdtemp/releases/tag/v0.1.0
