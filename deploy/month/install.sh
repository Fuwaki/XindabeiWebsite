#!/bin/bash
# For a fresh single-purpose Debian/Ubuntu VPS. See README.md before use.
set -euo pipefail
export LC_ALL=C
die() { echo "$*" >&2; exit 1; }
here=$(cd "$(dirname "$0")" && pwd)
archive="$here/smartcar-linux-x64.tar.gz"
stop=
if [[ ${1:-} == --until ]]; then
    stop=${2:?请指定 YYYY-MM-DD 停站日期}
    shift 2
fi
mode=${1:-}
case "$mode" in
    --private) (( $# == 1 )) || die "私有模式不接受域名、IP 或网段参数" ;;
    --campus) (( $# >= 4 )) || die "校内模式需要域名、网卡地址、学校核准的来源网段" ;;
    --public) (( $# == 2 )) || die "公网模式需要获批域名" ;;
    *) die "请指定 --private，或 --campus 域名 校内IP 来源网段 [更多网段...]" ;;
esac
services=(smartcar.service)
if [[ $mode == --private ]]; then
    origin=http://127.0.0.1:8090
else
    domain=${2,,}
    shift 2
    [[ ${#domain} -le 253 && $domain =~ ^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$ ]] ||
        die "请输入核准的域名，不含协议、端口或路径"
    origin=https://$domain
    services+=(caddy.service)
fi
if [[ $mode == --public ]]; then
    case "$domain" in
        *.localhost|*.local|*.internal|*.home.arpa|*.test|*.invalid|*.example)
            die "公网模式需要可签发公网证书的域名" ;;
    esac
fi
[[ -s $archive ]] || die "未找到 Linux x64 发布包 $archive"
[[ -s $here/manage.sh ]] || die "安装目录缺少 manage.sh"
bash -n "$here/manage.sh"
bash "$here/manage.sh" plan "$stop" >/dev/null
(( EUID == 0 )) || die "请使用 sudo"
[[ $(uname -m) == x86_64 && -d /run/systemd/system ]] || die "需要 x86_64 Linux 和 systemd"
. /etc/os-release
case "$ID:$VERSION_ID" in
    debian:12|debian:13|ubuntu:24.04|ubuntu:26.04) ;;
    *) die "请使用全新的 Debian 12/13 或 Ubuntu 24.04/26.04 LTS" ;;
esac
exec 8>/run/smartcar-install.lock
flock -n 8 || die "已有安装任务"
units=/etc/systemd/system
manage=/usr/local/sbin/smartcar-month
bin=/usr/local/bin/smartcar
for path in /etc/{smartcar,caddy,postgresql} /var/lib/{smartcar,private/smartcar,smartcar-release,caddy,postgresql} \
    "$bin" "$manage" "$units"/smartcar* "$units"/{postgresql,caddy}.service*; do
    [[ ! -e $path && ! -L $path ]] || die "已存在 $path，拒绝覆盖。此脚本只用于新机。"
done
for name in caddy pg_lsclusters smartcar nginx apache2; do
    if command -v "$name" >/dev/null; then die "检测到 $name，拒绝接管已有服务"; fi
done
if [[ $mode == --private ]]; then
    busy=$(ss -Hltun '( sport = :5432 or sport = :8090 )')
else
    busy=$(ss -Hltun '( sport = :80 or sport = :443 or sport = :5432 or sport = :8090 or sport = :2019 )')
    getent ahosts "$domain" >/dev/null || die "请先将域名解析到服务器"
fi
[[ -z $busy ]] || die "站点或数据库端口已有占用，未更改配置"
free=$(df -Pm /var/lib | awk 'END {print $4}')
(( free >= 12 * 1024 )) || die "本地视频和数据库需要更多可用磁盘空间"

stage=$(mktemp -d /var/tmp/smartcar-month.XXXXXXXX)
trap 'rm -rf -- "$stage"' EXIT
tar -C "$stage" --no-same-owner -xzf "$archive"
cd "$stage"
sha256sum --check --status SHA256SUMS || die "发布包校验失败"
[[ $(./smartcar-linux-x64 version) == "$(cat VERSION)" ]] || die "版本校验失败"

if [[ $mode == --campus ]]; then
    command -v python3 >/dev/null && command -v openssl >/dev/null ||
        die "校内模式需要 Python 3 和 OpenSSL"
    tls=/root/smartcar-tls
    [[ -s $tls/fullchain.pem && -s $tls/privkey.pem ]] || die "请由管理员在 $tls 准备校方证书链和对应私钥"
    openssl verify -purpose sslserver -verify_hostname "$domain" -untrusted "$tls/fullchain.pem" "$tls/fullchain.pem"
    openssl x509 -in "$tls/fullchain.pem" -noout -checkend 86400
    openssl x509 -in "$tls/fullchain.pem" -pubkey -noout > cert.pub
    openssl pkey -in "$tls/privkey.pem" -passin pass: -pubout > key.pub
    cmp -s cert.pub key.pub || die "证书与私钥不匹配"
    python3 -I "$here/campus.py" "$domain" "$@" > Caddyfile.month
    ip -o addr show | awk '{split($4,a,"/"); print a[1]}' | grep -Fx "$1" >/dev/null ||
        die "本机没有指定的校内 IP 地址"
    getent ahosts "$domain" | awk '{print $1}' | grep -Fx "$1" >/dev/null ||
        die "请核对域名与虚拟机校内地址"
elif [[ $mode == --public ]]; then
    sed "s/^car\.example\.edu\.cn /$domain /" Caddyfile > Caddyfile.month
    grep -Fx "$domain {" Caddyfile.month >/dev/null || die "发布包的 Caddyfile 格式不兼容"
fi

export DEBIAN_FRONTEND=noninteractive LC_ALL=C.UTF-8
apt-get update
packages=(postgresql ffmpeg ca-certificates curl)
if [[ $mode != --private ]]; then
    # Keep the distro's default HTTP site from answering during setup.
    [[ ! -e /run/systemd/system/caddy.service && ! -L /run/systemd/system/caddy.service ]] ||
        die "已有临时 Caddy 单元，请由管理员核对"
    systemctl mask --runtime caddy.service
    trap 'systemctl unmask --runtime caddy.service; rm -rf -- "$stage"' EXIT
    packages+=(caddy)
fi
apt-get install -y --no-remove --no-install-recommends "${packages[@]}"
if [[ $mode != --private ]]; then
    systemctl unmask --runtime caddy.service
    trap 'rm -rf -- "$stage"' EXIT
    systemctl disable --now caddy
fi
systemctl enable --now postgresql
if [[ $mode == --private ]]; then
    # Verify the new cluster before putting any application data in it.
    if ! ss -Hltn 'sport = :5432' | awk '$4 != "127.0.0.1:5432" && $4 != "[::1]:5432" {exit 1} END {if (!NR) exit 1}'; then
        systemctl stop postgresql
        die "数据库未按预期仅监听回环地址，已停止数据库"
    fi
fi
ffprobe -version >/dev/null
ffmpeg -hide_banner -encoders 2>/dev/null | grep -w libx264 >/dev/null || die "FFmpeg 缺少 libx264"
if [[ $mode == --campus ]]; then
    install -d -o root -g caddy -m 0750 /etc/caddy/smartcar
    install -o root -g caddy -m 0640 "$tls/fullchain.pem" "$tls/privkey.pem" /etc/caddy/smartcar/
fi
if [[ $mode != --private ]]; then
    caddy validate --adapter caddyfile --config "$stage/Caddyfile.month"
fi

umask 077
unset SMARTCAR_CONFIG DATABASE_URL ORIGIN APP_SECRET LISTEN FORUM_ENABLED VIDEO_DIR VIDEO_QUOTA_MIB
unset S3_ENDPOINT S3_REGION S3_BUCKET S3_STYLE S3_ACCESS_KEY S3_SECRET_KEY
password=$(./smartcar-linux-x64 keygen)
secret=$(./smartcar-linux-x64 keygen)
[[ $password =~ ^[a-f0-9]{64}$ && $secret =~ ^[a-f0-9]{64}$ ]] || die "密钥生成失败"
# Keep at least half the free space for PostgreSQL, logs and a full backup.
free=$(df -Pm /var/lib | awk 'END {print $4}')
quota=$(( (free - 6144) / 2 ))
if (( quota > 40960 )); then quota=40960; fi
(( quota >= 700 )) || die "依赖安装后视频空间不足"
install -d -m 0700 /etc/smartcar
cat > /etc/smartcar/config.env <<EOF
DATABASE_URL=postgres://smartcar:$password@127.0.0.1:5432/smartcar?sslmode=disable&search_path=smartcar
ORIGIN=$origin
LISTEN=127.0.0.1:8090
APP_SECRET=$secret
FORUM_ENABLED=false
VIDEO_QUOTA_MIB=$quota
EOF
# Use local peer authentication for setup. Send the password via stdin.
(cd / && runuser -u postgres -- psql -X -v ON_ERROR_STOP=1 -d postgres) <<EOF
CREATE ROLE smartcar LOGIN PASSWORD '$password';
CREATE DATABASE smartcar ENCODING 'UTF8' TEMPLATE template0;
REVOKE ALL ON DATABASE smartcar FROM PUBLIC;
GRANT CONNECT ON DATABASE smartcar TO smartcar;
\connect smartcar
CREATE SCHEMA smartcar AUTHORIZATION smartcar;
EOF
unset password secret
sh install.sh >/dev/null
"$bin" check
"$bin" admin init > /etc/smartcar/admin-once
# Apply only to this brand new database. Keep the 300 second limit.
(cd / && runuser -u postgres -- psql -X -v ON_ERROR_STOP=1 -d smartcar \
    -c 'UPDATE smartcar.video_settings SET kbps = 1500 WHERE singleton;')
echo "本地视频配额 ${quota} MiB，成片平均码率上限 1.5 Mbps，可在管理页调整。"
if [[ $mode != --private ]]; then
    install -m 0600 /etc/caddy/Caddyfile /etc/smartcar/Caddyfile.original
    install -m 0644 Caddyfile.month /etc/caddy/Caddyfile
fi
install -Dm 0755 "$here/manage.sh" "$manage"

for svc in "${services[@]}"; do
    install -d -m 0755 "$units/$svc.d"
    printf '[Service]\nExecCondition=%s valid\n' "$manage" > "$units/$svc.d/month.conf"
    chmod 0644 "$units/$svc.d/month.conf"
done
# ffmpeg runs in the same cgroup. Leave room for the encoder on the proposed VM.
memory_kib=$(awk '/^MemTotal:/ {print $2}' /proc/meminfo)
if (( memory_kib >= 3500000 )); then
    printf 'MemoryHigh=768M\nMemoryMax=1024M\n' >> "$units/smartcar.service.d/month.conf"
elif (( memory_kib >= 1600000 )); then
    printf 'MemoryHigh=448M\nMemoryMax=640M\n' >> "$units/smartcar.service.d/month.conf"
fi
cat > "$units/smartcar-daily.service" <<EOF
[Unit]
Description=Back up the Smartcar database locally
After=postgresql.service
[Service]
Type=oneshot
ExecCondition=$manage valid
ExecStart=$manage daily
UMask=0077
EOF
cat > "$units/smartcar-daily.timer" <<'EOF'
[Unit]
Description=Daily Smartcar database snapshot
[Timer]
OnCalendar=*-*-* 02:30:00 Asia/Shanghai
Persistent=yes
[Install]
WantedBy=timers.target
EOF
chmod 0644 "$units/smartcar-daily.service" "$units/smartcar-daily.timer"
cat > "$units/smartcar-month.service" <<EOF
[Unit]
Description=Stop the dedicated competition site
[Service]
Type=oneshot
ExecStart=/usr/bin/systemctl stop ${services[*]}
EOF
chmod 0644 "$units/smartcar-month.service"
"$manage" init "$stop"
systemctl enable --now smartcar-daily.timer
systemctl start smartcar-daily.service
systemctl enable --now smartcar
for _ in {1..20}; do
    if "$bin" probe >/dev/null 2>&1; then break; fi
    sleep 1
done
"$bin" probe
if [[ $mode == --private ]]; then
    if [[ $(ss -Hltn 'sport = :8090' | awk '{print $4}') != 127.0.0.1:8090 ]]; then
        systemctl disable --now smartcar
        die "服务未按预期仅监听 127.0.0.1:8090，已停用"
    fi
    code=$(curl -sS --noproxy '*' --max-time 8 -o /dev/null -w '%{http_code}' "$origin/")
    [[ $code == 200 ]] || die "私有站点首页检查失败，请检查 journalctl -u smartcar"
    echo "私有站点已就绪。仅通过 SSH 本地端口转发访问 $origin/，不要放行 8090。"
    echo "在私有终端用 sudo cat /etc/smartcar/admin-once 查看临时密码，24 小时内修改并删除该文件。"
    exit 0
fi
systemctl enable --now caddy
echo "正在验证本机 HTTPS 证书和数据库就绪状态"
for _ in {1..40}; do
    code=$(curl -s --noproxy '*' --max-time 4 --resolve "$domain:443:127.0.0.1" \
        -o /dev/null -w '%{http_code}' "https://$domain/readyz" || true)
    if [[ $code == 204 ]]; then
        echo "本机 HTTPS 已就绪，模式 $mode。请从获批网络检查 https://$domain/"
        echo "用 sudo cat /etc/smartcar/admin-once 在私有终端查看临时密码，24 小时内修改并删除该文件。"
        exit 0
    fi
    sleep 3
done
systemctl disable --now caddy
die "本机 HTTPS 检查失败，已停止入口。请检查解析、证书、443 及 journalctl -u caddy，勿重复安装。"
