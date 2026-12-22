#!/bin/bash
# One-time setup. Input directory contains public keys only.
set -euo pipefail
umask 077
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
[[ $EUID == 0 && $# == 1 ]] || { echo "sudo bash install-keys.sh 公钥目录" >&2; exit 1; }
src=$(cd "$(dirname "$0")" && pwd -P)
keys=$(cd "$1" && pwd -P)
dir=/etc/smartcar-delivery
receiver=/usr/local/sbin/smartcar-receive
rules=/etc/sudoers.d/smartcar-delivery
[[ ! -e $dir && ! -e $receiver && ! -e $rules ]] || { echo "已有部署入口，不覆盖" >&2; exit 1; }
command -v visudo >/dev/null
declare -A public
for branch in main dev; do
    if getent passwd "ship-$branch" >/dev/null || [[ -e /home/ship-$branch ]]; then
        echo "已有 ship-$branch，不修改" >&2
        exit 1
    fi
    for purpose in ssh sign; do
        file=$keys/$branch-$purpose.pub
        ssh-keygen -lf "$file"
        read -r type key _ < "$file"
        [[ $type == ssh-ed25519 && $key =~ ^[A-Za-z0-9+/]+={0,2}$ ]]
        public[$branch-$purpose]="$type $key"
    done
done
[[ $(printf '%s\n' "${public[@]}" | sort -u | wc -l) == 4 ]] || { echo "请使用四把独立密钥" >&2; exit 1; }
install -d -m 0700 "$dir" /usr/local/lib/smartcar
install -m 0755 "$src/receive.sh" "$receiver"
install -m 0700 "$src/upgrade.sh" /usr/local/lib/smartcar/upgrade.sh
for branch in main dev; do
    user=ship-$branch
    home=/home/$user
    useradd -M -d "$home" -s /bin/sh "$user"
    install -d -m 0755 "$home" "$home/.ssh"
    printf 'restrict,command="sudo -n %s %s" %s\n' "$receiver" "$branch" "${public[$branch-ssh]}" > "$home/.ssh/authorized_keys"
    chmod 0644 "$home/.ssh/authorized_keys"
    printf '%s %s\n' "$branch" "${public[$branch-sign]}" >> "$dir/signers"
    printf '%s ALL=(root) NOPASSWD: %s %s\n' "$user" "$receiver" "$branch" >> "$dir/sudoers"
done
visudo -cf "$dir/sudoers"
install -m 0440 "$dir/sudoers" "$rules"
