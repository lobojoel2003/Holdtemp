# Security policy

## Supported versions

Security fixes are made for the latest minor release.

## Reporting a vulnerability

Please report vulnerabilities privately through GitHub's
[security advisory form](https://github.com/lobojoel2003/Holdtemp/security/advisories/new)
rather than in a public issue. You should hear back within a week.

## Running Holdtemp safely

- The hub is meant for a kitchen's local network. If you expose it to the
  internet, put it behind HTTPS (a reverse proxy such as Caddy) and set both
  `auth.staff_pin` and `auth.admin_pin`.
- Set `auth.ingest_tokens` if anyone you don't trust can reach the hub, so
  they can't push fake readings.
- Keep SMS and webhook secrets out of `holdtemp.yaml`: reference them as
  `${VAR}` and put the values in `/etc/default/holdtemp` (mode 640).
- PIN guessing is limited to five tries per address every five minutes.
