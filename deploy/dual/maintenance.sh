#!/bin/bash
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
site=${2-main}
if [[ $EUID != 0 || $# -lt 1 || $# -gt 2 || ( $site != main && $site != dev ) ]]; then
    echo '用法：sudo smartcar-maintenance on|off|status [main|dev]' >&2
    exit 1
fi
cd /var/lib/smartcar-maintenance
case $1 in
    on) touch "$site.manual" ;;
    off) rm -f "$site.manual" ;;
    # Deployment must never clear a manual maintenance window.
    begin) touch "$site.deploy" ;;
    end) rm -f "$site.deploy" ;;
    status) ;;
    *) exit 1 ;;
esac
if [[ -e $site.manual || -e $site.deploy ]]; then
    echo "$site: 维护中"
    if [[ -e $site.deploy ]]; then echo "部署维护标记仍在"; fi
else
    echo "$site: 维护模式已关闭"
fi
