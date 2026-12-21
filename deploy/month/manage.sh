#!/bin/bash
# Installed as /usr/local/sbin/smartcar-month on the dedicated VPS.
set -euo pipefail
export LC_ALL=C TZ=CST-8
timer=/etc/systemd/system/smartcar-month.timer
die() { echo "$*" >&2; exit 1; }

# Use the same local wall time next month and clamp January 31 to February 28/29.
next_month() {
    local anchor day time last
    read -r anchor day time <<<"$(date -d "$1" '+%Y-%m-01 %d %T')"
    last=$(date -d "$anchor +2 months -1 day" +%d)
    if [[ $day > $last ]]; then day=$last; fi
    date -d "$(date -d "$anchor +1 month" +%Y-%m)-$day $time" +%s
}

deadline() {
    local end
    if [[ -z $1 ]]; then
        end=$(next_month now)
    else
        [[ $1 =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]] || die "请用 YYYY-MM-DD 指定北京时间停站日期"
        end=$(date -d "$1 00:00:00" +%s) || die "停站日期无效"
    fi
    (( end > $(date +%s) )) || die "停站时间必须在未来"
    echo "$end"
}

# ExecCondition for both services. Refuse to start if the schedule is missing.
valid() {
    local end
    end=$(sed -n 's/^OnCalendar=@\([0-9]*\)$/\1/p' "$timer") || return 1
    [[ $end =~ ^[0-9]+$ ]] && (( end > $(date +%s) ))
}

schedule() {
    local end
    end=$(deadline "$1")
    systemd-analyze calendar "@$end" >/dev/null
    cat > "$timer.new" <<EOF
[Unit]
Description=Stop the competition site at the approved deadline
[Timer]
OnCalendar=@$end
Persistent=yes
AccuracySec=1s
[Install]
WantedBy=timers.target
EOF
    chmod 0644 "$timer.new"
    mv -f "$timer.new" "$timer"
    systemctl daemon-reload
    systemctl enable smartcar-month.timer
    systemctl restart smartcar-month.timer
    systemctl is-active --quiet smartcar-month.timer
    date -d "@$end" '+北京时间 %F %T 自动停站。云资源及计费仍须另行处理。'
}

# Keep one complete database dump per weekday without interrupting uploads.
daily() {
    local dir=/var/backups/smartcar/daily needed free file
    cd /
    install -d -m 0700 /var/backups/smartcar "$dir"
    needed=$(runuser -u postgres -- psql -XAt -d smartcar -c "SELECT pg_database_size('smartcar')/1048576")
    free=$(df -Pm "$dir" | awk 'END {print $4}')
    (( free > needed + 2048 )) || die "每日数据库备份空间不足"
    file="$dir/weekday-$(date +%u).dump"
    # The temporary file is private and lives on the same filesystem as the result.
    pending=$(mktemp "$dir/.pending.XXXXXXXX")
    trap 'rm -f -- "$pending"' EXIT
    runuser -u postgres -- pg_dump -Fc -d smartcar > "$pending"
    pg_restore --list "$pending" >/dev/null
    mv -f -- "$pending" "$file"
    trap - EXIT
    echo "已备份数据库至 $file，比赛视频请另做完整备份。"
}

# Pause writes for a consistent snapshot of the local files and the database.
backup() {
    local out state needed free
    cd /
    install -d -m 0700 /var/backups/smartcar
    out=$(mktemp -d "/var/backups/smartcar/$(date +%Y%m%d-%H%M%S).XXXXXX")
    needed=$(runuser -u postgres -- psql -XAt -d smartcar -c "SELECT pg_database_size('smartcar')/1048576")
    free=$(df -Pm "$out" | awk 'END {print $4}')
    (( free > needed + $(du -sm /var/lib/smartcar/. | cut -f1) + 512 )) || die "备份空间不足"
    state=$(systemctl is-active smartcar || true)
    case "$state" in
        active)
            trap 'if valid; then systemctl start smartcar; fi' EXIT
            systemctl stop smartcar ;;
        inactive) ;;
        *) die "请先检查服务状态，待服务正常运行或完全停止时再备份" ;;
    esac
    runuser -u postgres -- pg_dump -Fc -d smartcar > "$out/database.dump"
    tar -C /var/lib/smartcar -cf "$out/state.tar" .
    if [[ $state == active ]] && valid; then systemctl start smartcar; fi
    trap - EXIT
    cd "$out"
    pg_restore --list database.dump >/dev/null
    tar -tf state.tar >/dev/null
    sha256sum database.dump state.tar > SHA256SUMS
    echo "本机备份 $out。请下载到受保护的设备，另行保存 /etc/smartcar/config.env"
}

case "${1:-}" in
    valid) valid; exit ;;
    plan) deadline "${2:-}"; exit ;;
esac
(( EUID == 0 )) || die "请使用 sudo"
umask 077
exec 9>/run/smartcar-month.lock
flock -n 9 || die "其他管理任务正在进行"
case "${1:-}" in
    until) schedule "${2:?请指定 YYYY-MM-DD 日期}" ;;
    init) [[ ! -e $timer ]] || die "已有停站计划"; schedule "${2:-}" ;;
    daily) valid || die "已到停站时间或停站计划无效"; daily ;;
    backup) backup ;;
    *) die "用法 sudo smartcar-month daily、backup 或 until YYYY-MM-DD" ;;
esac
