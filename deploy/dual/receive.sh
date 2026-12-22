#!/bin/bash
# Installed by the administrator, never updated by a dev release.
set -euo pipefail
umask 077
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C
die() { echo "$*" >&2; exit 1; }
[[ $EUID == 0 ]] || die "需要受限部署入口"
branch=${1:?}
case $branch in main|dev) ;; *) exit 1 ;; esac
state=/var/lib/smartcar-delivery/$branch
install -d -m 0700 "$state"
cd "$state"
exec 8>lock
flock -n 8 || die "正在发布"
stage=$(mktemp -d "$state/incoming.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT

# One bounded ASCII header, followed by the signed bytes until EOF.
read -r -t 15 -n 2048 version run signature
[[ $version =~ ^[a-zA-Z0-9._-]{1,80}-[0-9a-f]{40}$ &&
   $run =~ ^[1-9][0-9]{0,14}$ ]] || die "发布头无效"
if [[ -f latest ]]; then
    read -r previous _ < latest
    (( run >= previous )) || die "拒绝过期发布"
fi
base64 -d <<< "$signature" > "$stage/signature"
timeout 180 head -c 67108865 > "$stage/payload"
[[ -s $stage/payload && $(stat -c %s "$stage/payload") -le 67108864 ]] || die "发布文件大小无效"
ssh-keygen -Y verify -f /etc/smartcar-delivery/signers -I "$branch" \
    -n "smartcar-$branch-$run-$version" -s "$stage/signature" < "$stage/payload"

dev_ready() {
    local headers
    for ((i=0; i<20; i++)); do
        if systemctl is-active --quiet smartcar-dev &&
           headers=$(curl -q --noproxy '*' -fs --max-time 2 -D - -o /dev/null http://127.0.0.1:8091/readyz) &&
           grep -q '^HTTP/1\.[01] 204 ' <<< "$headers" &&
           grep -Fxiq "X-Smartcar-Version: $version"$'\r' <<< "$headers"; then
            return 0
        fi
        sleep 1
    done
    return 1
}

trap '' HUP INT TERM
if [[ $branch == main ]]; then
    mkdir "$stage/release"
    tar --no-same-owner -xzf "$stage/payload" -C "$stage/release"
    [[ $(cat "$stage/release/VERSION") == "$version" ]] || die "版本不符"
    bash /usr/local/lib/smartcar/upgrade.sh "$stage/release"
else
    bin=/usr/local/bin/smartcar-dev
    [[ -x $bin && -f /etc/systemd/system/smartcar-dev.service ]] || die "请先初始化开发站"
    if ! cmp -s "$stage/payload" "$bin"; then
        install -m 0700 "$bin" last-good
        install -m 0755 "$stage/payload" "$bin.next"
        mv -fT "$bin.next" "$bin"
        if ! systemctl restart smartcar-dev || ! dev_ready; then
            install -m 0755 last-good "$bin.next"
            mv -fT "$bin.next" "$bin"
            systemctl restart smartcar-dev
            die "开发站启动失败，已换回原程序，请检查数据库兼容性"
        fi
    else
        dev_ready || die "开发站未就绪"
    fi
fi
printf '%s %s\n' "$run" "$version" > "$stage/latest"
mv -fT "$stage/latest" latest
echo "$branch $version OK"
