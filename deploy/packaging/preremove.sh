#!/bin/sh
set -e
if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
  systemctl stop holdtemp.service holdtemp-collect.service >/dev/null 2>&1 || true
  if [ "$1" = "remove" ] || [ "$1" = "0" ]; then
    systemctl disable holdtemp.service holdtemp-collect.service >/dev/null 2>&1 || true
  fi
fi
