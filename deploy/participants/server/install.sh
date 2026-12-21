#!/bin/bash
# Install once on a host prepared by deploy/month/install.sh --private.
set -euo pipefail
export LC_ALL=C
cd "$(dirname "$0")"
(( EUID == 0 ))
base=/etc/smartcar-guests
units=/etc/systemd/system
unit=smartcar-guest-gateway
manage=/usr/local/sbin/smartcar-guests
gate=/usr/local/bin/$unit
cfg=/etc/ssh/sshd_config
exec 9>/run/smartcar-guests.install.lock
flock -n 9
for path in "$base" "$manage" "$gate" "$units/$unit.service" "$units"/smartcar-guests-expire.*; do
    [[ ! -e "$path" && ! -L "$path" ]] || { echo "Installation already present: $path" >&2; exit 1; }
done
if getent group sc-entrants >/dev/null || grep -Eq '^scg[0-9a-f]{12}:' /etc/passwd; then
    echo 'Existing participant group or accounts' >&2
    exit 1
fi
if grep -Eiq '^[[:space:]]*Match[[:space:]]|smartcar-guests' "$cfg"; then
    echo 'Review existing SSH Match blocks before installing' >&2
    exit 1
fi
grep -qx 'ORIGIN=http://127.0.0.1:8090' /etc/smartcar/config.env
grep -qx 'LISTEN=127.0.0.1:8090' /etc/smartcar/config.env
/usr/local/bin/smartcar probe
/usr/sbin/sshd -t
systemctl is-active --quiet ssh.service
systemctl is-active --quiet smartcar-month.timer
deadline=$(sed -n 's/^OnCalendar=@\([0-9]*\)$/\1/p' "$units/smartcar-month.timer")
[[ "$deadline" =~ ^[0-9]+$ ]] && (( deadline > $(date +%s) )) || exit 1
python3 -IB -c 'import ast; ast.parse(open("guests.py").read())'
ssh-keygen -l -f owner.pub >/dev/null
[[ $(wc -l < owner.pub) -eq 1 ]]
grep -Eq '^ssh-ed25519 [A-Za-z0-9+/]{68}$' owner.pub
grep -qF "$(cat owner.pub)" /home/ubuntu/.ssh/authorized_keys
test -s "$unit"
grep -q ' -until 1800288000' "$unit.service"
install -d -m0755 "$base" "$base/active" "$base/keys"
install -d -m0700 "$base/ledger"
install -m0600 owner.pub "$base/"
install -m0644 guest-sshd.conf "$base/"
printf '%s\n' "$deadline" > "$base/expires"
install -m0700 guests.py "$manage"
install -m0755 "$unit" "$gate"
sed "s/ -until 1800288000/ -until $deadline/" "$unit.service" > "$units/$unit.service"
cat >"$units/smartcar-guests-expire.service" <<EOF
[Unit]
Description=End smartcar participant access
[Service]
Type=oneshot
ExecStart=$manage expire
ExecStart=/usr/bin/systemctl stop $unit.service
EOF
cat >"$units/smartcar-guests-expire.timer" <<EOF
[Unit]
Description=End competition guest access at the private site deadline
[Timer]
OnCalendar=@$deadline
Persistent=true
AccuracySec=1s
[Install]
WantedBy=timers.target
EOF
groupadd --system sc-entrants
# Validate an exact candidate and compare effective owner policy before reload.
tmp=$(mktemp -d)
trap 'rm -f "$tmp"/{candidate,current.owner,next.owner}; rmdir "$tmp"' EXIT
cp -p "$cfg" "$base/sshd_config.before"
cp -p "$cfg" "$tmp/candidate"
printf '\n# Smartcar private participant accounts\nInclude %s/guest-sshd.conf\n' "$base" >> "$tmp/candidate"
/usr/sbin/sshd -t -f "$tmp/candidate"
context=user=ubuntu,host=localhost,addr=127.0.0.1
/usr/sbin/sshd -T -C "$context" > "$tmp/current.owner"
/usr/sbin/sshd -T -f "$tmp/candidate" -C "$context" > "$tmp/next.owner"
cmp "$tmp/current.owner" "$tmp/next.owner"
systemctl daemon-reload
systemctl enable --now smartcar-guests-expire.timer "$unit.service"
systemctl is-active --quiet "$unit.service"
cmp "$cfg" "$base/sshd_config.before"
replace_config() {
    install -m0644 "$1" "$cfg.smartcar-new"
    mv -f "$cfg.smartcar-new" "$cfg"
}
replace_config "$tmp/candidate"
if ! /usr/sbin/sshd -t || ! systemctl reload ssh.service; then
    replace_config "$base/sshd_config.before"
    /usr/sbin/sshd -t && systemctl reload ssh.service
    exit 1
fi
echo "Guest gateway active. Deadline $deadline. No devices enrolled."
