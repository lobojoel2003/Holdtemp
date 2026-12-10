# Hardware and setup

Holdtemp needs three things: a sensor in each cooler, something in the
kitchen that hears them (the hub), and a phone or tablet to look at.

## Sensors

Any of these work out of the box. Prices are typical street prices.

| Sensor | Approx. price | Battery | Notes |
|---|---|---|---|
| [RuuviTag](https://ruuvi.com/ruuvitag/) | $40 | CR2477, 1–2 years | Rugged, sealed, rated −40 to +85 °C. The best choice for walk-ins and freezers. Data formats 3 and 5. |
| Xiaomi LYWSD03MMC, MHO-C401, CGG1 | $5 | CR2032 | Flash the free [pvvx firmware](https://github.com/pvvx/ATC_MiThermometer) (from a browser, in a minute). Its custom format, the older ATC1441 format and BTHome are all read. |
| Shelly BLU H&T and other BTHome v2 devices | $20 | CR2032 | Unencrypted [BTHome v2](https://bthome.io). |
| Govee H5075, H5072, H5101, H5102, H5174, H5177, H5074 | $12 | AAA / CR2477 | Read as sold, no flashing. |
| SwitchBot Meter, Meter Plus | $15 | AAA | Read as sold. |

Coin-cell sensors in a freezer read low battery voltage while cold; that is
normal. Holdtemp warns at 2.5 V (or 15 %) by default (`sensors.low_battery_mv`).

**Placement.** Put the sensor where food is, not by the fan or the door: a
middle shelf toward the back of a walk-in, the top shelf of a reach-in. Air
temperature moves faster than food temperature, which is why each unit has an
alarm delay (30 minutes for coolers by default) — door openings during service
never page anyone, a dead compressor always does.

**Calibration.** Put each sensor in an ice bath (crushed ice and water) for 15
minutes. It should read 32 °F / 0 °C. If it reads 33 °F, enter −1 °F as its
calibration offset in Settings → Sensors. Probe thermometers used for manual
checks should be calibrated the same way.

**Probe thermometers.** For cooling logs you can type temperatures from any
probe thermometer. If you have a Bluetooth or ESP32 probe that publishes to
MQTT or HTTP, pick it as the probe when you start a batch and Holdtemp logs it
automatically.

## The hub

### Raspberry Pi (recommended)

Any Pi with Bluetooth works: Zero 2 W, 3, 4 or 5. Install 64-bit Raspberry Pi
OS Lite, then:

```bash
curl -LO https://github.com/lobojoel2003/Holdtemp/releases/latest/download/holdtemp_0.1.0_arm64.deb
sudo apt install ./holdtemp_0.1.0_arm64.deb
```

(32-bit Raspberry Pi OS, including on a Pi Zero or Pi 1: use the `armhf` package. A PC running Debian or Ubuntu: `amd64`. Fedora and friends: the `.rpm` packages.)

The package creates a `holdtemp` user in the `bluetooth` group, installs
`/etc/holdtemp/holdtemp.yaml`, starts `holdtemp.service` and keeps data in
`/var/lib/holdtemp`. Open `http://<pi address>:8080` on a phone. To change
settings:

```bash
sudo nano /etc/holdtemp/holdtemp.yaml
sudo systemctl restart holdtemp
journalctl -u holdtemp -f
```

To see which sensors are in range before assigning them:

```bash
sudo systemctl stop holdtemp
holdtemp scan
sudo systemctl start holdtemp
```

Give the Pi a fixed address on your router (or use `http://<hostname>.local:8080`).
Plug it into a UPS or at least a different circuit than the walk-in, so a
tripped breaker is reported rather than shared.

### A walk-in out of range

Bluetooth reaches 10–30 m through a kitchen, less through a walk-in's steel
walls. If the hub can't hear a sensor:

1. Put a second, cheaper Pi (a Zero 2 W) near the walk-in and run
   `holdtemp-collect.service`, pointing it at the hub's MQTT broker
   (`HOLDTEMP_MQTT_BROKER=tcp://hub.local:1883` in `/etc/default/holdtemp`).
   On the hub, install `mosquitto` and set `mqtt.enabled: true`.
2. Or use a Ruuvi Gateway, an ESP32 running Theengs/OpenMQTTGateway, or an
   old Android phone running the Ruuvi Station app with data forwarding. See
   [integrations.md](integrations.md).

### An old phone as the kitchen screen

Any phone or tablet with a modern browser can show the app. Open the hub's
address, then *Add to Home Screen*: it runs full screen and keeps working
through short Wi-Fi drops. Mount it near the pass, plug it in, and turn on
*Beep for reminders and alarms* in Settings so cooling reminders are heard.

### Docker

```bash
docker run -d --name holdtemp -p 8080:8080 -v holdtemp:/data ghcr.io/lobojoel2003/holdtemp
```

Put `holdtemp.yaml` in the volume (`/data/holdtemp.yaml`). Built-in BLE needs
the host's BlueZ: mount `/run/dbus/system_bus_socket` and run the container as
root, or use a collector/gateway over MQTT. A compose file with Mosquitto is in
[`deploy/docker-compose.yml`](../deploy/docker-compose.yml).
