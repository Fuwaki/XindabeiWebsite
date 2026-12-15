#!/bin/sh
# Keep the configuration and PostgreSQL data independent of the executable.
set -eu
cd "$(dirname "$0")"
die() { echo "$*" >&2; exit 1; }
[ "$(id -u)" = 0 ] || die "请使用 sudo sh install.sh"
[ "$(uname -m)" = x86_64 ] || die "发布包仅支持 Linux x64"
bin=/usr/local/bin/smartcar
unit=/etc/systemd/system/smartcar.service
conf=/etc/smartcar/config.env
state=/var/lib/smartcar-release
candidate=./smartcar-linux-x64
mode=${1:-install}
case "$mode" in install|update|rollback) ;; *) die "用法 sh install.sh [install|update|rollback]";; esac
umask 077
install -d -m 0755 /usr/local/bin
install -d -m 0700 /etc/smartcar "$state"
mkdir "$state/lock" 2>/dev/null || die "有其他部署任务，检查 $state/lock"
revert=no
snapshot=$state/last-good

# Rename within each target filesystem. A running server keeps its old inode.
replace() {
    install -m 0755 "$1" "$bin.next" &&
    install -m 0644 "$2" "$unit.next" &&
    mv -f "$bin.next" "$bin" &&
    mv -f "$unit.next" "$unit" &&
    systemctl daemon-reload
}
restart() {
    systemctl restart smartcar || return 1
    n=0
    while [ "$n" -lt 15 ]; do
        if systemctl is-active --quiet smartcar; then
            if [ "$1" = legacy ]; then
                "$candidate" live >/dev/null 2>&1 && return 0
            elif "$bin" probe >/dev/null 2>&1; then
                return 0
            fi
        fi
        sleep 1
        n=$((n+1))
    done
    return 1
}
cleanup() {
    result=$?
    trap - EXIT INT HUP TERM
    if [ "$revert" = yes ]; then
        echo "启动检查失败，正在恢复原程序和服务文件" >&2
        if replace "$snapshot/bin" "$snapshot/unit" && restart "$previous"; then
            echo "原版本已恢复" >&2
        else
            echo "恢复失败，检查 journalctl -u smartcar 和 $snapshot" >&2
        fi
        result=1
    fi
    rm -f "$bin.next" "$unit.next"
    rmdir "$state/lock"
    exit "$result"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
sha256sum -c --status SHA256SUMS || die "发布包校验失败，未安装"
[ "$("$candidate" version)" = "$(cat VERSION)" ] || die "版本号不匹配"
if [ "$mode" = install ] && [ ! -e "$bin" ]; then
    if [ ! -e "$conf" ]; then
        key=$("$candidate" keygen)
        sed "s/GENERATE_ON_INSTALL/$key/" config.env.example > "$conf"
    fi
    chmod 0600 "$conf"
    replace "$candidate" smartcar.service
    echo "请编辑 $conf，运行 sudo $bin admin init 和 sudo systemctl enable --now smartcar"
    exit 0
fi
[ -x "$bin" ] && [ -f "$unit" ] && [ -s "$conf" ] || die "已有安装不完整，请检查程序、服务和配置"
export SMARTCAR_CONFIG="$conf"
unset DATABASE_URL ORIGIN APP_SECRET LISTEN
previous=modern
# The first public build has no version or readiness command.
SMARTCAR_CONFIG=/dev/null "$bin" version >/dev/null 2>&1 || previous=legacy
if [ "$mode" = rollback ]; then
    [ -x "$snapshot/bin" ] && [ -f "$snapshot/unit" ] && [ -f "$snapshot/kind" ] || die "没有可回退版本"
    target=$(cat "$snapshot/kind")
    if [ "$target" = modern ]; then "$snapshot/bin" check; fi
    source_bin=$snapshot/bin
    source_unit=$snapshot/unit
    snapshot=$state/before-rollback
else
    if cmp -s "$candidate" "$bin" && cmp -s smartcar.service "$unit"; then
        echo "已经安装相同版本，保留原回退点"
        exit 0
    fi
    "$candidate" check
    source_bin=$candidate
    source_unit=smartcar.service
    target=modern
fi
install -d -m 0700 "$snapshot"
install -m 0700 "$bin" "$snapshot/bin"
install -m 0600 "$unit" "$snapshot/unit"
printf '%s\n' "$previous" > "$snapshot/kind"
revert=yes
replace "$source_bin" "$source_unit"
restart "$target" || exit 1
revert=no
echo "服务已就绪，配置和数据保留"
if [ "$target" = modern ]; then "$bin" version; fi
