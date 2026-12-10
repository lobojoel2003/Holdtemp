#!/bin/sh
set -e
if ! getent group holdtemp >/dev/null; then
  groupadd --system holdtemp
fi
if ! getent passwd holdtemp >/dev/null; then
  useradd --system --gid holdtemp --home-dir /var/lib/holdtemp --no-create-home --shell /usr/sbin/nologin holdtemp
fi
if getent group bluetooth >/dev/null; then
  usermod -a -G bluetooth holdtemp || true
fi
mkdir -p /var/lib/holdtemp
chown holdtemp:holdtemp /var/lib/holdtemp
chmod 750 /var/lib/holdtemp
if [ -f /etc/holdtemp/holdtemp.yaml ]; then
  chown root:holdtemp /etc/holdtemp/holdtemp.yaml
  chmod 640 /etc/holdtemp/holdtemp.yaml
fi
if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
  systemctl daemon-reload
  systemctl enable holdtemp.service >/dev/null 2>&1 || true
  systemctl restart holdtemp.service || true
  echo "Holdtemp is running: open http://$(hostname -I 2>/dev/null | awk '{print $1}'):8080 on a phone or tablet."
fi
