# Integrations and API

Everything the app does goes through a small JSON API under `/api/v1/`.
Temperatures are always in °C in the API; the app converts for display.

## Sending readings to Holdtemp

### HTTP

`POST /api/v1/ingest` accepts one reading, an array, or `{"readings": [...]}`:

```bash
curl -X POST http://hub.local:8080/api/v1/ingest \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <one of auth.ingest_tokens>' \
  -d '{"id": "line-probe", "temp_f": 38.4}'
```

Recognised fields: `id` / `sensor` / `sensor_id` / `mac`; `temp_c`, `tempc`,
`temp_f`, `tempf`, or `temperature`/`temp` (°C, or `?unit=F`); `humidity`/`hum`;
`battery_mv`, `volt` (V), `battery_pct`/`batt`; `rssi`; `ts` (Unix seconds or
milliseconds, or RFC 3339). A raw BLE advertisement in hex under `data` is
decoded with the sensor drivers.

Two gateway formats have their own endpoints:

- `POST /api/v1/ingest/ruuvi-gateway` — Ruuvi Gateway "custom HTTP server".
- `POST /api/v1/ingest/ruuvi-station` — data forwarding from the Ruuvi Station
  phone app (Settings → Data forwarding), so an old Android phone can be the
  collector.

If the gateway can't send headers, append `?token=<token>` to the URL. With no
`ingest_tokens` configured, the endpoints accept readings from anyone on the
network.

### MQTT

Enable `mqtt:` in `holdtemp.yaml` (broker `tcp://host:1883`, or
`ssl://host:8883` for TLS; MQTT 3.1.1) and list topics with their format:

| format | Typical topic | Payload |
|---|---|---|
| `holdtemp` | `holdtemp/readings/+` | the HTTP JSON above (what `holdtemp collect` sends) |
| `theengs` | `home/+/BTtoMQTT/+` | Theengs Gateway / OpenMQTTGateway JSON (`tempc`, `hum`, `batt`, or undecoded `manufacturerdata`/`servicedata`) |
| `ruuvi-gateway` | `ruuvi/+/+` | Ruuvi Gateway MQTT JSON with the raw advertisement in `data` |
| `value` | `esphome/+/sensor/+/state` | a bare number; the sensor id is the topic (`unit: F` if it's in °F) |

Unknown sensors show up in Settings → Sensors, ready to be assigned to a unit.

## Getting data out

### MQTT state (Home Assistant, Node-RED, …)

With `mqtt.publish_state: true`, Holdtemp publishes:

- `holdtemp/state/<unit-slug>` (retained): `{"unit", "state", "temp_c", "temp_f", "humidity", "ts"}`
- `holdtemp/alerts`: every alarm as it opens, is acknowledged or clears
- `holdtemp/status/<client-id>`: `online` / `offline` (last will)

### Webhooks

A `webhook` notification channel POSTs
`{"source": "holdtemp", "event", "title", "body", "url", "time"}` for the events
it subscribes to.

### CSV

`GET /api/v1/export/{readings,checks,cooling,alerts}.csv?from=YYYY-MM-DD&to=YYYY-MM-DD`

### Live events

`GET /api/v1/events` is a Server-Sent Events stream: `reading`, `units`,
`alert`, `check`, `cooling`, `sensor`, `settings` and `notice` (rendered
reminders and alarms in every language).

## API reference

| Method | Path | Role | |
|---|---|---|---|
| GET | `/healthz` | — | liveness and database check |
| GET | `/api/v1/status` | — | version, build, role; kitchen settings when signed in |
| POST | `/api/v1/login`, `/api/v1/logout` | — | `{"pin": "…"}` |
| GET | `/api/v1/units` | staff | units with live state |
| POST, PUT, DELETE | `/api/v1/units[/{id}]` | admin | create, edit, archive |
| GET | `/api/v1/units/{id}/series?hours=24&points=288` | staff | min/avg/max buckets |
| GET, PUT | `/api/v1/sensors[/{id}]` | staff / admin | label, `offset_c`, `ignored` |
| GET, POST | `/api/v1/checks` | staff | list (`?days=` or `from`/`to`), log a check |
| GET, POST | `/api/v1/cooling` | staff | active and recent batches, start one |
| GET | `/api/v1/cooling/{id}` | staff | a batch and its temperature log |
| POST | `/api/v1/cooling/{id}/temps` | staff | `{"temp_c", "staff"}` |
| POST | `/api/v1/cooling/{id}/resolve` | staff | `{"action": "reheat_restart"|"discard", "staff", "note"}` |
| GET | `/api/v1/alerts?open=1` | staff | open alarms (or `?days=` for history) |
| POST | `/api/v1/alerts/{id}/ack` | staff | `{"staff", "action", "note"}` |
| GET, PUT | `/api/v1/settings` | staff / admin | kitchen name, hours, staff, language, unit |
| POST | `/api/v1/notify/test` | admin | `{"channel": "name"}` |
| GET | `/report?from&to&lang&unit` | staff | printable inspection report |

Roles: with no PINs configured everyone is admin. With `auth.staff_pin`, the
app asks for it once per device; `auth.admin_pin` additionally protects unit,
sensor and settings changes. POST and PUT bodies must be JSON.
