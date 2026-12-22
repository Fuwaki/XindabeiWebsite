#!/bin/bash
# Run after sh build.sh "test-$(git rev-parse HEAD)" as a non-root user. Uses a private PostgreSQL
# cluster, the real release and installer, and a sandbox instead of systemd.
set -euo pipefail
[[ $EUID != 0 ]] || { echo "Run without root" >&2; exit 1; }
pgbin=$(pg_config --bindir)
export PATH="$pgbin:$PATH"
box=$(mktemp -d /tmp/smartcar-upgrade.XXXXXXXXXX)
release=$box/release
tools=$box/tools
bin=$box/usr/local/bin/smartcar
unit=$box/etc/systemd/system/smartcar.service
conf=$box/etc/smartcar/config.env
store=$box/var/backups/smartcar/pre-deploy
state=$box/var/lib/smartcar-release
mkdir -p "$release" "$tools" "${bin%/*}" "${unit%/*}" "${conf%/*}" "$state"
cleanup() {
    if [[ -s $box/dev/pid ]]; then "$box/dev/systemctl" stop smartcar-dev || true; fi
    if [[ -s $box/pid ]]; then "$tools/systemctl" stop smartcar || true; fi
    if [[ -s $box/pg/postmaster.pid ]]; then pg_ctl -D "$box/pg" -m fast -w stop; fi
    rm -rf -- "$box"
}
trap cleanup EXIT
pgport=$((30000 + RANDOM % 10000))
webport=$((40000 + RANDOM % 10000))
initdb -D "$box/pg" --auth-local=trust --auth-host=scram-sha-256 -U postgres >/dev/null
pg_ctl -D "$box/pg" -o "-k $box -h 127.0.0.1 -p $pgport" -l "$box/pg.log" -w start
pass=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
psql -X -v ON_ERROR_STOP=1 -h "$box" -p "$pgport" -U postgres postgres <<EOF
CREATE ROLE smartcar LOGIN PASSWORD ':$pass';
CREATE DATABASE smartcar OWNER smartcar;
\connect smartcar
CREATE SCHEMA smartcar AUTHORIZATION smartcar;
EOF
tar -C "$release" -xzf dist/smartcar-linux-x64.tar.gz
(cd "$release" && sha256sum --check --status SHA256SUMS)
sandbox() {
    sed -e "s|/usr/local/bin|$box/usr/local/bin|g;s|/etc/systemd|$box/etc/systemd|g;s|/etc/smartcar|$box/etc/smartcar|g" \
        -e "s|/var/lib/smartcar-release|$state|g;s|/var/backups/smartcar/pre-deploy|$store|g" \
        -e "s|5432|$pgport|g;s|8090|$webport|g;s|PATH=/usr/sbin|PATH=$tools:$pgbin:/usr/sbin|" \
        -e '/^\[ "$(id -u)"/d; /^\[\[ \$EUID == 0 /d' "$1"
}
mkdir "$box/maintenance"
sed -e "s|/var/lib/smartcar-maintenance|$box/maintenance|" -e 's/[$]EUID != 0 || //' deploy/dual/maintenance.sh > "$tools/smartcar-maintenance"
sandbox deploy/dual/upgrade.sh | sed -e "s|/usr/local/sbin/smartcar-maintenance|$tools/smartcar-maintenance|" -e '/^sleep 3$/d' > "$box/upgrade.sh"
sandbox "$release/install.sh" > "$box/installer"
mv "$box/installer" "$release/install.sh"
manifest() {
    (cd "$release" && sha256sum smartcar-linux-x64 smartcar.service install.sh config.env.example Caddyfile README.md VERSION > SHA256SUMS)
}
manifest
install -m 0755 "$release/smartcar-linux-x64" "$bin"
# A distinct working ELF and unit allow both rollback targets to be checked.
printf 'previous build\n' >> "$bin"
cp "$bin" "$box/old"
cp "$release/smartcar.service" "$unit"
echo '# previous unit' >> "$unit"
cp "$unit" "$box/old-unit"
url="postgres://smartcar:%3A$pass@127.0.0.1:$pgport/smartcar?sslmode=disable&search_path=smartcar"
printf 'DATABASE_URL=%s\nORIGIN=http://127.0.0.1:%s\nLISTEN=127.0.0.1:%s\nAPP_SECRET=%s\n' \
    "$url" "$webport" "$webport" "$("$bin" keygen)" > "$conf"
cp "$conf" "$box/saved"
service_control() {
    printf '#!/bin/bash\nset -eu\nbox=%q\nbin=%q\nconf=%q\n' "$1" "$2" "$3"
    cat <<'EOF'
case $1 in
    daemon-reload) exit 0 ;;
    is-active) [[ -s $box/pid && ! -e $box/inactive ]] ;;
    show) cat "$box/pid" ;;
    stop)
        echo stop >> "$box/events"
        kill "$(cat "$box/pid")"
        flock -w 10 "$box/running" true
        rm "$box/pid" ;;
    start|restart)
        if [[ -s $box/pid ]]; then
            if [[ $1 == start ]]; then exit 0; fi
            "$0" stop smartcar
        fi
        if [[ -e $box/fail-next ]]; then rm "$box/fail-next"; exit 1; fi
        export SMARTCAR_CONFIG=$conf DATABASE_URL="$(sed -n 's/^DATABASE_URL=//p' "$conf")"
        flock -F "$box/running" "$bin" 8>&- 9>&- >>"$box/server.log" 2>&1 &
        echo $! > "$box/pid"
        timeout 8 bash -c 'until "$1" probe >/dev/null 2>&1; do sleep .05; done' _ "$bin" ||
            { cat "$box/server.log" >&2; exit 1; } ;;
    *) exit 1 ;;
esac
EOF
}
service_control "$box" "$bin" "$conf" > "$tools/systemctl"
{
    printf '#!/bin/bash\nset -eu\nbox=%q\ndump=%q\n' "$box" "$(command -v pg_dump)"
    cat <<'EOF'
[[ ! -e $box/pid ]] || exit 2
[[ -e $box/maintenance/main.deploy ]] || exit 3
case $(cat "$box/mode") in
    fail) exit 1 ;;
    corrupt) echo broken; exit 0 ;;
    signal) kill -TERM "$PPID" ;;
    freeze) touch "$box/etc/smartcar/deploy-freeze" ;;
esac
exec "$dump" "$@"
EOF
} > "$tools/pg_dump"
chmod 700 "$tools/"*
"$tools/systemctl" start smartcar
upgrade() { bash "$box/upgrade.sh" "$release"; }
reject() {
    if upgrade; then echo "unexpected upgrade success" >&2; exit 1; fi
    cmp "$box/old" "$bin"
    cmp "$box/old-unit" "$unit"
    [[ ! -e $box/maintenance/main.deploy ]]
    SMARTCAR_CONFIG="$box/saved" "$bin" probe
}
freeze=$box/etc/smartcar/deploy-freeze
touch "$freeze"
reject
rm "$freeze"
touch "$box/inactive"
reject
rm "$box/inactive"
echo altered >> "$release/smartcar.service"
reject
sed -i '$d' "$release/smartcar.service"
cp "$release/VERSION" "$box/version"
echo mismatch > "$release/VERSION"
manifest
reject
cp "$box/version" "$release/VERSION"
manifest
for change in 's|@127.0.0.1|@remote|' 's|//smartcar:|//other:|' 's|/smartcar?|/other?|' \
              's|search_path=smartcar|search_path=other|' "s|:$pgport/|:1/|" \
              's|search_path=smartcar|search_path=smartcar\&host=remote|' '1p'; do
    sed "$change" "$box/saved" > "$conf"
    reject
done
cp "$box/saved" "$conf"
[[ ! -e $box/events ]]
for mode in fail corrupt signal; do
    echo "$mode" > "$box/mode"
    reject
    [[ -z $(find "$store" -mindepth 1 -print -quit) ]]
done
[[ $(wc -l < "$box/events") == 3 ]]
echo freeze > "$box/mode"
reject
rm "$freeze"
echo normal > "$box/mode"
touch "$box/fail-next"
reject
[[ ! -e $box/fail-next ]]
copies=("$store"/smartcar-*)
[[ ${#copies[@]} == 2 ]]
mkdir "$store/smartcar-unrelated"
touch "$store/smartcar-unrelated/keep"
for i in {0..8}; do cp -r "${copies[0]}" "$store/smartcar-20000101T00000000000000${i}Z"; done
"$tools/smartcar-maintenance" on
upgrade
[[ -e $box/maintenance/main.manual && ! -e $box/maintenance/main.deploy ]]
"$tools/smartcar-maintenance" off
cmp "$release/smartcar-linux-x64" "$bin"
cmp "$release/smartcar.service" "$unit"
cmp "$conf" "$box/saved"
SMARTCAR_CONFIG="$conf" "$bin" probe
backups=("$store"/smartcar-[0-9]*)
[[ ${#backups[@]} == 10 && -e $store/smartcar-unrelated/keep ]]
[[ ! -e $store/smartcar-20000101T000000000000001Z && -d $store/smartcar-20000101T000000000000002Z ]]
(
    cd "${backups[-1]}"
    sha256sum --check SHA256SUMS
    pg_restore --list database.dump > "$box/list"
    grep -q 'TABLE DATA smartcar smartcar_migrations' "$box/list"
    grep -Fx "old_version=$("$box/old" version)" metadata
    grep -Fx "new_version=$(cat "$release/VERSION")" metadata
    [[ $(stat -c %a database.dump) == 600 && $(stat -c %a .) == 700 ]]
)
cp "$box/events" "$box/before"
upgrade
cmp "$box/events" "$box/before"
cmp "$state/last-good/bin" "$box/old"
echo "production upgrade tests passed"

# Recover a real snapshot to another DB, without overwriting live writes.
export PGHOST=$box PGPORT=$pgport PGUSER=postgres PGDATABASE=postgres
createdb restored
pg_restore --single-transaction -d restored "${backups[-1]}/database.dump"
[[ $(psql -XAt -d restored -c 'SELECT count(*) FROM smartcar.smartcar_migrations') -gt 0 ]]

psql -X -v ON_ERROR_STOP=1 <<EOF
REVOKE CONNECT ON DATABASE smartcar FROM PUBLIC;
CREATE ROLE smartcar_dev LOGIN PASSWORD '$pass';
CREATE DATABASE smartcar_dev;
REVOKE CONNECT ON DATABASE smartcar_dev FROM PUBLIC;
GRANT CONNECT ON DATABASE smartcar_dev TO smartcar_dev;
\connect smartcar_dev
CREATE SCHEMA smartcar_dev AUTHORIZATION smartcar_dev;
EOF
if psql -Xw -U smartcar_dev -d smartcar -c 'SELECT 1'; then exit 1; fi
if psql -Xw -U smartcar -d smartcar_dev -c 'SELECT 1'; then exit 1; fi
dev=$box/dev
mkdir "$dev"
devport=$((webport+10000))
devbin=$bin-dev
printf 'DATABASE_URL=postgres://smartcar_dev:%s@127.0.0.1:%s/smartcar_dev?sslmode=disable&search_path=smartcar_dev\nORIGIN=http://127.0.0.1:%s\nLISTEN=127.0.0.1:%s\nAPP_SECRET=%s\n' \
    "$pass" "$pgport" "$devport" "$devport" "$("$bin" keygen)" > "$dev/config.env"
cp "$box/old" "$devbin"
touch "$box/etc/systemd/system/smartcar-dev.service"
service_control "$dev" "$devbin" "$dev/config.env" > "$dev/systemctl"
chmod 700 "$dev/systemctl"
SMARTCAR_CONFIG="$dev/config.env" "$devbin" admin init >/dev/null
seed() { psql -X -v ON_ERROR_STOP=1 -U smartcar_dev -d smartcar_dev -f deploy/dual/seed-dev.sql; }
seed
if seed; then exit 1; fi

# Exercise the wire format with real, distinct signing keys. Only the SSH
# transport is substituted: feed its bytes to the forced command's stdin.
signers=$box/signers
for branch in main dev; do
    ssh-keygen -q -t ed25519 -N '' -f "$box/$branch-key"
    echo "$branch $(cat "$box/$branch-key.pub")" >> "$signers"
done
for branch in main dev; do
    path=$tools
    if [[ $branch == dev ]]; then path=$dev; fi
    sed -e '/^\[\[ \$EUID == 0 /d' -e "s|PATH=/usr/sbin|PATH=$path:/usr/sbin|" \
        -e "s|/var/lib/smartcar-delivery|$box/receive|;s|/etc/smartcar-delivery/signers|$signers|" \
        -e "s|/usr/local/lib/smartcar/upgrade.sh|$box/upgrade.sh|;s|/usr/local/bin|$box/usr/local/bin|" \
        -e "s|/etc/systemd|$box/etc/systemd|;s|8091|$devport|" deploy/dual/receive.sh > "$box/$branch.sh"
done
tar -czf "$box/package" -C "$release" smartcar-linux-x64 smartcar.service install.sh config.env.example Caddyfile README.md VERSION SHA256SUMS
ssh() { cat; }
export -f ssh
send() {
    DEPLOY_USER=local DEPLOY_HOST=localhost DEPLOY_SSH_KEY=local DEPLOY_KNOWN_HOSTS=local \
        GITHUB_REF_NAME=$1 GITHUB_RUN_NUMBER=$2 RELEASE_SIGNING_KEY="$(cat "$box/$1-key")" \
        bash deploy/dual/publish.sh "$box/package" > "$box/$1.packet"
}
receive() { bash "$box/$1.sh" "$1" < "$box/$2.packet"; }
send main 1
send dev 2
if receive main dev || receive dev main; then exit 1; fi
cp "$box/dev.packet" "$box/corrupt.packet"
echo tamper >> "$box/corrupt.packet"
if receive dev corrupt; then exit 1; fi
touch "$dev/fail-next"
if receive dev dev; then exit 1; fi
cmp "$box/old" "$devbin"
receive dev dev
cmp "$release/smartcar-linux-x64" "$devbin"
send dev 1
if receive dev dev; then exit 1; fi
receive main main
cmp "$box/events" "$box/before"
SMARTCAR_CONFIG="$conf" "$bin" probe
SMARTCAR_CONFIG="$dev/config.env" "$devbin" probe
[[ $(psql -XAt -U smartcar_dev -d smartcar_dev -c 'SELECT count(*) FROM (SELECT track_id FROM race_teams GROUP BY track_id HAVING count(score)=5) t') == 3 ]]
[[ $(psql -XAt -U smartcar -d smartcar -c 'SELECT count(*) FROM race_teams') == 0 ]]
echo "signed main/dev delivery and isolation tests passed"
