# Contributing to Holdtemp

Thanks for helping kitchens keep food out of the danger zone. Bug reports,
sensor decoders, translations and report templates for local health
departments are all very welcome.

## Getting started

You need Go (see `go.mod` for the version) and, for the web checks, Node.js 22.

```bash
git clone https://github.com/lobojoel2003/Holdtemp && cd Holdtemp
make demo        # builds and runs a simulated kitchen on http://localhost:8080
make test        # Go tests with the race detector
make lint        # gofmt, go vet, staticcheck
make web-check   # JavaScript syntax and translation completeness
```

Store tests also run against PostgreSQL when `HOLDTEMP_TEST_POSTGRES` holds a
connection string, as CI does.

## Layout

| Path | What lives there |
|---|---|
| `cmd/holdtemp` | the command line: serve, demo, collect, scan, report |
| `drivers/` | BLE advertisement decoders (MIT licensed, no dependencies) |
| `internal/hub` | ingestion, alarms, cooling wizard, checks, reminders |
| `internal/store` | SQLite/PostgreSQL storage and migrations |
| `internal/sources` | BLE scanner, MQTT bridge, payload parsers, simulator |
| `internal/notify` | ntfy, Twilio SMS and webhook channels |
| `internal/report` | printable report and CSV export |
| `internal/web` | HTTP API, auth, live events |
| `internal/i18n` | notification and report strings (en, es, zh) |
| `web/static` | the progressive web app (no build step) |

## Guidelines

- Keep food-safety logic conservative and cite the Food Code section it
  implements.
- New sensor formats go in `drivers/` with test vectors from the vendor's
  documentation or a real capture.
- Every user-visible string needs English, Spanish and Chinese. `make
  web-check` and `go test ./internal/i18n` catch missing ones.
- Run `make lint test web-check` before opening a pull request.
- Files carry SPDX headers: `AGPL-3.0-or-later` for the hub, `MIT` for `drivers/`.
  By contributing you agree that your contribution is licensed the same way.

## Releases

Versions follow [Semantic Versioning](https://semver.org/). To release:

1. Move the `[Unreleased]` notes in `CHANGELOG.md` under a new version heading.
2. Commit, then tag and push: `git tag -a v0.2.0 -m "Holdtemp v0.2.0" && git push origin v0.2.0`.
3. The Release workflow tests, builds every platform with GoReleaser (the
   GitHub run number becomes the build number), publishes the GitHub release
   with notes from the changelog, and pushes the container image to GHCR.
