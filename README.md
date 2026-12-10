<p align="center">
  <img src="docs/images/logo.svg" width="96" height="96" alt="Holdtemp logo">
</p>

<h1 align="center">Holdtemp</h1>

<p align="center">
  <strong>Cooler and cooling logs from cheap sensors for small kitchens.</strong><br>
  Stick a $5–40 Bluetooth thermometer in each cooler, put a Raspberry Pi or an old phone in the kitchen,<br>
  and get a text when the walk-in drifts warm, a timer for every pot of chili, and inspection-ready logs.
</p>

<p align="center">
  <a href="https://github.com/lobojoel2003/Holdtemp/actions/workflows/ci.yml"><img src="https://github.com/lobojoel2003/Holdtemp/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/lobojoel2003/Holdtemp/releases/latest"><img src="https://img.shields.io/github/v/release/lobojoel2003/Holdtemp?sort=semver" alt="Latest release"></a>
  <a href="https://github.com/lobojoel2003/Holdtemp/pkgs/container/holdtemp"><img src="https://img.shields.io/badge/container-ghcr.io-0b5d7a" alt="Container image"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/lobojoel2003/Holdtemp" alt="Go version"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-AGPL--3.0%20%2B%20MIT%20drivers-blue" alt="License"></a>
</p>

<p align="center">
  <img src="docs/images/dashboard.png" alt="The Holdtemp dashboard: four coolers and a freezer with live temperatures and 24-hour sparklines, one cooler in alarm, a steam table due for a check, and a pot of pozole cooling" width="900">
</p>

---

## Why

Keeping food out of the danger zone — **cold holding, hot holding and cooling** —
is the core of restaurant food safety. Small restaurants, food trucks, caterers
and school or community kitchens still log temperatures by hand on paper sheets
that get skipped on busy nights and filled in before inspections. A walk-in that
fails overnight is found by the opening cook.

- FDA's 2017–2018 restaurant study found improper holding time and temperature
  among the most common risk factors in fast-food and full-service restaurants,
  and a documented food safety management system was the strongest predictor of
  keeping risk factors under control
  ([FDA](https://www.fda.gov/food/hfp-constituent-updates/fda-releases-2017-2018-report-occurrence-foodborne-illness-risk-factors-fast-food-and-full-service)).
- In FDA's 2008 data, only 45% of full-service restaurants were in compliance on
  holding ([Retail Food Risk Factor Study](https://www.fda.gov/food/retail-food-protection/retail-food-risk-factor-study)).

Vendor systems are subscriptions with their own hardware, aimed at chains.
Holdtemp is free, runs on hardware a kitchen can buy for under $100, and works
with sensors that are already on the shelf.

## What it does

| | |
|---|---|
| 🌡 **Watches every cooler, freezer and hot-holding unit** | Readings every minute from cheap BLE sensors. Door openings during service don't page anyone (each unit has an alarm delay); a compressor that dies at 2 AM does. Sensors that go quiet or run low on battery are reported too. |
| 📱 **Texts the owner** | SMS through Twilio, free push through [ntfy](https://ntfy.sh), or any webhook. Unacknowledged alarms repeat every hour, and a morning summary greets the opening cook. |
| ⏱ **Cooling wizard** | Times a pot through the Food Code's two stages — **135 °F → 70 °F within 2 hours, → 41 °F within 6 hours total** (4 hours for room-temperature ingredients) — reminds the shift to probe it, warns before each deadline and records reheat-or-discard when one is missed. |
| ✅ **One-tap checks** | Hot holding, cold holding, reheating and receiving on a big keypad, with pass/fail as you type and a corrective action required when it fails. In **English, Spanish or Chinese**, chosen per device. |
| 🖨 **Inspection report in one button** | A week of unit logs, manual checks, cooling logs and alarms with corrective actions, laid out for printing or PDF, in any of the three languages. Use your own template to match your health department's form. |
| 🔒 **Records you can trust** | Every entry is stamped by the hub when it's made. There is no way to type a past time. |

<table>
  <tr>
    <td width="62%"><img src="docs/images/cooling.png" alt="Cooling wizard: pozole at 112°F, stage 1 (70°F by 11:13 AM) with 1 h 10 min left, stage 2 (41°F by 3:13 PM), and a chart of the temperature log against both deadlines"></td>
    <td width="19%"><img src="docs/images/check-es-phone.png" alt="A hot-holding check in Spanish on a phone: 129°F entered on a keypad, marked out of range, with corrective action chips"></td>
    <td width="19%"><img src="docs/images/now-zh-dark-phone.png" alt="The dashboard in Chinese, dark theme, on a phone"></td>
  </tr>
  <tr>
    <td><sub>Cooling a pot of pozole through both stages.</sub></td>
    <td><sub>A failed hot-holding check, in Spanish.</sub></td>
    <td><sub>The dashboard in Chinese, dark mode.</sub></td>
  </tr>
</table>

<p align="center">
  <img src="docs/images/report.png" alt="The printable inspection report: kitchen name, period, summary numbers and a daily table per unit with the 08:00, 14:00 and 20:00 readings, low, high, time out of range and alarms" width="720"><br>
  <sub>The printable report: what an inspector asks for, filled in by the sensors.</sub>
</p>

## How it works

<p align="center">
  <img src="docs/images/architecture.svg" alt="Sensors in each cooler talk Bluetooth to the hub, or reach it through gateways over MQTT or HTTP. The hub ingests readings, watches each unit, runs the cooling wizard and nudges the shift, stores everything in SQLite or PostgreSQL, and serves the web app. Its outputs are the kitchen tablet and phones, the owner's phone and the health inspector's report." width="900">
</p>

The hub is one Go binary with the web app built in. It scans Bluetooth itself
on Linux, and also accepts readings over MQTT and HTTP, so a second Pi near the
walk-in, a Ruuvi Gateway, an ESP32 or an old phone can relay sensors that are
out of range. Data lives in SQLite (or PostgreSQL). The app is a progressive web
app: add it to a tablet's home screen and it runs full screen.

## Supported sensors

| Sensor | Format | Notes |
|---|---|---|
| RuuviTag | Data formats 3 and 5 | Rugged and sealed; best for walk-ins and freezers |
| Xiaomi LYWSD03MMC, MHO-C401, CGG1 | ATC1441, pvvx custom, BTHome | ~$5; flash the free pvvx firmware first |
| Shelly BLU H&T, other BTHome v2 devices | BTHome v2 (unencrypted) | |
| Govee H5072, H5075, H5101, H5102, H5174, H5177, H5074 | Govee manufacturer data | Works as sold |
| SwitchBot Meter, Meter Plus | SwitchBot service data | Works as sold |
| Anything else | MQTT or HTTP JSON | ESPHome, Tasmota, Theengs, probe thermometers, scripts |

The decoders live in [`drivers/`](drivers/), a dependency-free Go package under
the **MIT license** so any project can use them. See
[docs/hardware.md](docs/hardware.md) for placement, calibration and range tips.

## Try it in a minute

No sensors needed: the demo is a simulated taqueria with a week of history, an
alarm in progress and a pot cooling.

```bash
docker run --rm -p 8080:8080 ghcr.io/lobojoel2003/holdtemp demo
```

or download the archive for your system from the
[latest release](https://github.com/lobojoel2003/Holdtemp/releases/latest), unpack it and run:

```bash
./holdtemp demo
```

Then open <http://localhost:8080>.

## Install

### Raspberry Pi (recommended)

On 64-bit Raspberry Pi OS (Pi 3, 4, 5, Zero 2 W):

```bash
curl -LO https://github.com/lobojoel2003/Holdtemp/releases/download/v0.1.0/holdtemp_0.1.0_arm64.deb
sudo apt install ./holdtemp_0.1.0_arm64.deb
```

Use `holdtemp_0.1.0_armhf.deb` on 32-bit Raspberry Pi OS (any Pi) and
`holdtemp_0.1.0_amd64.deb` on a PC. The package installs a hardened systemd
service that starts right away; open `http://<pi address>:8080`.

### Docker

```bash
docker run -d --name holdtemp --restart unless-stopped -p 8080:8080 -v holdtemp:/data ghcr.io/lobojoel2003/holdtemp
```

Images are built for `amd64`, `arm64` and `arm/v7`. A compose file with an MQTT
broker is in [`deploy/docker-compose.yml`](deploy/docker-compose.yml).

### From source

```bash
git clone https://github.com/lobojoel2003/Holdtemp && cd Holdtemp
make build && ./holdtemp serve
```

## Set up your kitchen

1. **Open the app** on a phone or tablet and add it to the home screen.
2. **Settings → Units → Add unit** for each cooler, freezer and hot-holding
   well. Pick the sensor from the list of sensors Holdtemp can hear; limits
   default to the Food Code (coolers ≤ 41 °F, hot holding ≥ 135 °F).
3. **Settings → Kitchen**: name, open hours (reminders only go out while open)
   and staff initials for one-tap sign-off.
4. **Alerts**: add a channel to `/etc/holdtemp/holdtemp.yaml` and restart.
   ntfy is free — install the ntfy app and subscribe to a long random topic:

   ```yaml
   notify:
     - type: ntfy
       url: https://ntfy.sh/rosas-kitchen-8f3k2
       events: [critical, warning, recovered, nudge]
       language: es
     - type: twilio
       account_sid: ${TWILIO_ACCOUNT_SID}
       auth_token: ${TWILIO_AUTH_TOKEN}
       from: "+15005550006"
       to: ["+15555550123"]
       events: [critical, recovered, summary]
   ```

   Then Settings → Notification channels → **Send test**.
5. Optionally set `auth.staff_pin` and `auth.admin_pin`.

Every option is explained in the annotated
[example configuration](internal/config/holdtemp.example.yaml) (`holdtemp config` prints it).

## Food Code rules Holdtemp applies

| Rule | Default | FDA Food Code |
|---|---|---|
| Cold holding | ≤ 41 °F (5 °C) | 3-501.16(A)(2) |
| Hot holding | ≥ 135 °F (57 °C) | 3-501.16(A)(1) |
| Cooling, cooked food | 135 → 70 °F within 2 h; → 41 °F within 6 h total | 3-501.14(A) |
| Cooling, room-temperature ingredients | → 41 °F within 4 h | 3-501.14(B) |
| Reheating for hot holding | ≥ 165 °F | 3-403.11(A) |
| Freezer | ≤ 0 °F (practice, not a Food Code limit) | — |

The cooling clock starts when the batch is started, which is never later than
the moment the food reaches 135 °F, so deadlines err on the safe side. Limits
can be changed per unit. Holdtemp helps you keep records; it doesn't replace
calibrated thermometers, your HACCP plan or your local health code, which may
be stricter.

## Integrations

- **MQTT in**: Holdtemp collectors, Theengs Gateway / OpenMQTTGateway, Ruuvi
  Gateway, ESPHome-style values.
- **MQTT out**: retained unit state and alarms for Home Assistant or Node-RED.
- **HTTP in**: generic JSON, Ruuvi Gateway, the Ruuvi Station phone app.
- **CSV exports** and a JSON API with live Server-Sent Events.

Details in [docs/integrations.md](docs/integrations.md). Report templates are
covered in [docs/reports.md](docs/reports.md).

## Versions, builds and releases

Holdtemp follows [Semantic Versioning](https://semver.org/); changes are listed
in [CHANGELOG.md](CHANGELOG.md). Every binary and image carries its version,
commit and **build number** (the CI run that produced it):

```console
$ holdtemp version
holdtemp v0.1.0 (build 12, commit 1a2b3c4, 2026-12-10T16:20:00Z, go1.27.5, linux/arm64)
```

Pushing a `vX.Y.Z` tag runs the [Release workflow](.github/workflows/release.yml):
tests, then [GoReleaser](.goreleaser.yaml) builds Linux (amd64, arm64, ARMv6,
ARMv7), macOS and Windows binaries, `.deb` and `.rpm` packages and SHA-256
checksums, publishes the GitHub release with notes from the changelog, and
pushes the multi-arch image to `ghcr.io/lobojoel2003/holdtemp`.
Every push and pull request runs [CI](.github/workflows/ci.yml): gofmt, vet,
staticcheck, govulncheck, tests with the race detector on SQLite **and**
PostgreSQL, the MQTT client against a real Mosquitto broker, fuzzing of the
sensor decoders, a full snapshot build with a smoke test of the binary and the
container, and CodeQL.

## Development

```bash
make help        # list tasks
make demo        # build and run the demo
make test        # go test -race ./...
make lint        # gofmt, go vet, staticcheck
make web-check   # JavaScript syntax and translation completeness
make snapshot    # build release artifacts locally (needs goreleaser)
```

The web app is plain JavaScript modules with no build step, embedded in the
binary. See [CONTRIBUTING.md](CONTRIBUTING.md) for the project layout and
guidelines; translations and health-department report templates are especially
welcome.

## License

The hub is licensed under the [GNU Affero General Public License v3.0](LICENSE).
The sensor drivers in [`drivers/`](drivers/) are licensed under the
[MIT License](drivers/LICENSE), so they can be reused anywhere.
