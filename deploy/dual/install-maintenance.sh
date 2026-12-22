#!/bin/bash
set -euo pipefail
[[ $EUID == 0 ]] || { echo "请使用 sudo" >&2; exit 1; }
cd "$(dirname "$0")"
install -d -m 0755 /var/lib/smartcar-maintenance
install -m 0644 maintenance.html /var/lib/smartcar-maintenance/maintenance.html
install -m 0644 maintenance.caddy /etc/caddy/smartcar-maintenance.caddy
install -m 0755 maintenance.sh /usr/local/sbin/smartcar-maintenance
