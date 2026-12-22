#!/bin/bash
# Called only with a verified release extracted into a private root directory.
set -euo pipefail
umask 077
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C
die() { echo "$*" >&2; exit 1; }
[[ $EUID == 0 ]] || die "需要 root 权限"
[[ $# == 1 && $1 == /* ]] || die "用法：bash upgrade.sh /absolute/release"
cd -- "$1"
bin=/usr/local/bin/smartcar
unit=/etc/systemd/system/smartcar.service
conf=/etc/smartcar/config.env
freeze=/etc/smartcar/deploy-freeze
state=/var/lib/smartcar-release
store=/var/backups/smartcar/pre-deploy
candidate=./smartcar-linux-x64

[[ -x $bin && -f $unit && -s $conf && -d $state ]] || die "正式站安装不完整"
exec 9>"$state/upgrade.lock"
flock -n 9 || die "已有正式站升级任务"
unfrozen() {
    [[ ! -e $freeze && ! -L $freeze && ! -e $state/lock ]] || die "正式站已冻结或正在安装"
}
unfrozen
[[ $(uname -m) == x86_64 && -x $candidate && -s smartcar.service ]] || die "需要 Linux x64 发布包"
# Require the entire package.sh manifest, not just the entries supplied by a checksum file.
sha256sum smartcar-linux-x64 smartcar.service install.sh config.env.example Caddyfile README.md VERSION |
    cmp -s - SHA256SUMS || die "发布包校验失败"
old=$("$bin" version)
new=$("$candidate" version)
[[ $old =~ ^[A-Za-z0-9._-]+$ && $new =~ ^[A-Za-z0-9._-]+$ ]] || die "版本号无效"
printf '%s\n' "$new" | cmp -s - VERSION || die "版本号不匹配"

# Accept only the standard local URI. In particular no extra query parameters
# can override the host, database, user or search_path. Never source config.env.
url=
while IFS= read -r line || [[ -n $line ]]; do
    if [[ $line =~ ^[[:space:]]*DATABASE_URL= ]]; then
        [[ -z $url && $line == DATABASE_URL=?* ]] || die "DATABASE_URL 必须唯一"
        url=${line#*=}
    elif [[ $line =~ ^[[:space:]]*LISTEN= && $line != LISTEN=127.0.0.1:8090 ]]; then
        die "正式站必须监听 127.0.0.1:8090"
    fi
done < "$conf"
uri='^postgres(ql)?://smartcar:([A-Za-z0-9._~-]|%[0-9a-fA-F]{2})+@(127\.0\.0\.1|localhost):5432/smartcar\?(sslmode=disable&search_path=smartcar|search_path=smartcar&sslmode=disable)$'
[[ $url =~ $uri && $url != *%00* ]] || die "需要本机 5432 的 smartcar 数据库、用户和模式"
host=${BASH_REMATCH[3]}
password=${url#*smartcar:}
password=${password%%@*}
printf -v password '%b' "${password//%/\\x}"

app() { env -i PATH="$PATH" SMARTCAR_CONFIG="$conf" "$@"; }
systemctl is-active --quiet smartcar
pid=$(systemctl show -p MainPID --value smartcar)
[[ $pid =~ ^[1-9][0-9]*$ ]] || die "未找到正式站进程"
running=
while IFS= read -r -d '' entry; do
    if [[ $entry == DATABASE_URL=* ]]; then running=${entry#*=}; fi
done < "/proc/$pid/environ"
[[ $running == "$url" ]] || die "正式站运行中的数据库配置不一致"
app "$bin" probe
if cmp -s "$candidate" "$bin" && cmp -s smartcar.service "$unit"; then
    echo "已安装相同版本，保留原备份和回退点"
    exit 0
fi

# Match the application's TCP connection, including the role. Neither the URI
# nor its password is exposed in argv, log files or the backup metadata.
for var in "${!PG@}"; do unset "$var"; done
db() {
    PGHOST="$host" PGPORT=5432 PGDATABASE=smartcar PGUSER=smartcar \
        PGSSLMODE=disable PGCONNECT_TIMEOUT=5 PGPASSWORD="$password" \
        PGOPTIONS='-c search_path=smartcar' "$@"
}
command -v pg_dump >/dev/null
command -v pg_restore >/dev/null
schema=$(db psql -XwAt -c 'SELECT current_schema()')
[[ $schema == smartcar ]] || die "正式站数据库模式不存在或不可访问"
app "$candidate" check
previous=$(sha256sum "$bin" "$unit")
install -d -m 0700 "$store"
pending=$(mktemp -d "$store/.partial.XXXXXXXXXX")
paused=no
maintenance=/usr/local/sbin/smartcar-maintenance
backup=
prune() {
    local dir i
    local -a copies=()
    for dir in "$store"/smartcar-*; do
        [[ ${dir##*/} =~ ^smartcar-[0-9]{8}T[0-9]{15}Z$ && -d $dir && ! -L $dir &&
           -f $dir/database.dump && -f $dir/SHA256SUMS && -f $dir/metadata ]] || continue
        copies+=("$dir")
    done
    for ((i=0; i<${#copies[@]}-10; i++)); do
        dir=${copies[i]}
        rm -- "$dir/database.dump" "$dir/SHA256SUMS" "$dir/metadata"
        rmdir -- "$dir"
    done
}
cleanup() {
    local rc=$?
    trap - EXIT
    trap '' HUP INT TERM
    # install.sh handles rollback after replacement. If it failed earlier,
    # only start the service when both original files are still in place.
    if [[ $paused == yes ]]; then
        if sha256sum --check --status <<< "$previous"; then
            systemctl start smartcar || echo "正式站启动失败，请检查 journalctl -u smartcar" >&2
            for ((i=0; i<15; i++)); do
                if app "$bin" probe >/dev/null 2>&1; then
                    "$maintenance" end main
                    break
                fi
                sleep 1
            done
        else
            echo "原程序或服务文件未恢复，请人工检查 $state/last-good" >&2
        fi
    fi
    if [[ -d $pending ]]; then
        rm -f -- "$pending/database.dump" "$pending/SHA256SUMS" "$pending/metadata"
        rmdir -- "$pending"
    fi
    if [[ -n $backup ]]; then prune; fi
    exit "$rc"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
trap '' PIPE
unfrozen
"$maintenance" begin main
paused=yes
# Let in-flight writes finish before stopping the workers for the snapshot.
sleep 3
systemctl stop smartcar
stamp=$(date -u +%Y%m%dT%H%M%S%NZ)
db pg_dump -w -Fc > "$pending/database.dump"
pg_restore --list "$pending/database.dump" >/dev/null
printf 'timestamp=%s\nold_version=%s\nnew_version=%s\n' "$stamp" "$old" "$new" > "$pending/metadata"
(cd "$pending" && sha256sum database.dump metadata > SHA256SUMS)
mv -T -- "$pending" "$store/smartcar-$stamp"
backup=$store/smartcar-$stamp
echo "正式站数据库备份：$backup"
unfrozen
# Let the installer finish replacement, readiness checks and any rollback even
# if the SSH session is closed. Never roll back the database automatically.
trap '' HUP INT TERM
app sh ./install.sh update
paused=no
"$maintenance" end main
