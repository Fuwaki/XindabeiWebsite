#!/usr/bin/env bash
# One-time bootstrap from a trusted administrator checkout, never a CI payload.
set -euo pipefail
umask 077
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
die() { echo "$*" >&2; exit 1; }
[[ $EUID == 0 && $(uname -sm) == 'Linux x86_64' ]] || die '请在 Linux x64 上使用 sudo'
label='[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?'
[[ $# == 1 && $1 =~ ^https://($label\.)+$label$ ]] ||
    die '用法：sudo bash deploy/dual/init-dev.sh https://dev.example.com'
origin=$1
src=$(cd -- "$(dirname -- "$0")" && pwd -P)
cd /
prod=/usr/local/bin/smartcar
bin=/usr/local/bin/smartcar-dev
dir=/etc/smartcar-dev
unit=/etc/systemd/system/smartcar-dev.service
for cmd in runuser psql systemctl openssl ss curl; do
    command -v "$cmd" >/dev/null || die "请先安装 $cmd"
done
[[ -x $prod && -f $prod && ! -L $prod && $(stat -c %u "$prod") == 0 &&
   $(stat -c %a "$prod") =~ ^[57][0154][0154]$ ]] || die '需要 root 管理的正式版 smartcar'
[[ -s $src/smartcar-dev.service && -s $src/seed-dev.sql ]] || die '缺少开发环境服务或示例数据'
prod_origin=$(sed -n 's/^ORIGIN=//p' /etc/smartcar/config.env)
[[ -n $prod_origin && ${prod_origin,,} != "$origin" && ${prod_origin,,} != "$origin/" ]] ||
    die '请检查正式站 ORIGIN，开发站必须使用不同的域名'
for path in "$dir" "$bin" "$unit" "$unit.d" /var/lib/{,private/}smartcar-dev; do
    [[ ! -e $path && ! -L $path ]] || die "$path 已存在，不覆盖"
done
[[ $(systemctl show smartcar-dev.service -p LoadState --value) == not-found ]] ||
    die '已存在 smartcar-dev 服务'
listeners=$(ss -H -ltn 'sport = :8091')
[[ -z $listeners ]] || die '端口 8091 已被占用'

# Use the local cluster's peer-authenticated DBA only for provisioning.
dba() {
    env -i PATH="$PATH" runuser -u postgres -- psql -X -w -p 5432 -d postgres -v ON_ERROR_STOP=1 "$@"
}
dba <<'SQL'
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_database WHERE datname='smartcar_dev')
       OR EXISTS (SELECT FROM pg_roles WHERE rolname='smartcar_dev') THEN
        RAISE EXCEPTION '开发库或角色已存在，不覆盖';
    END IF;
    IF NOT has_database_privilege('smartcar','smartcar','CONNECT') THEN
        RAISE EXCEPTION '请检查正式库及其角色';
    END IF;
    IF EXISTS (
        SELECT FROM pg_database d, aclexplode(coalesce(d.datacl,acldefault('d',d.datdba))) a
        WHERE d.datname='smartcar' AND a.grantee=0 AND a.privilege_type='CONNECT'
    ) THEN
        RAISE EXCEPTION '请 DBA 先向正式库所有合法用户显式授予 CONNECT，再撤销 PUBLIC 的 CONNECT';
    END IF;
END $$;
SQL

# Reserve the configuration path exclusively. Never drop data on failure.
mkdir -m 0700 "$dir"
password=$(openssl rand -hex 32)
secret=$(openssl rand -hex 32)
cat >"$dir/config.env" <<EOF
DATABASE_URL=postgres://smartcar_dev:$password@127.0.0.1:5432/smartcar_dev?sslmode=disable&search_path=smartcar_dev
ORIGIN=$origin
LISTEN=127.0.0.1:8091
APP_SECRET=$secret
FORUM_ENABLED=false
VIDEO_DIR=/var/lib/smartcar-dev/videos
VIDEO_QUOTA_MIB=1024
EOF
dba <<'SQL'
CREATE ROLE smartcar_dev NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT
    NOREPLICATION NOBYPASSRLS CONNECTION LIMIT 12;
CREATE DATABASE smartcar_dev TEMPLATE template0 ENCODING 'UTF8';
REVOKE ALL ON DATABASE smartcar_dev FROM PUBLIC;
GRANT CONNECT ON DATABASE smartcar_dev TO smartcar_dev;
\connect smartcar_dev
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
CREATE SCHEMA smartcar_dev AUTHORIZATION smartcar_dev;
ALTER ROLE smartcar_dev IN DATABASE smartcar_dev SET search_path = smartcar_dev;
DO $$
BEGIN
    IF has_database_privilege('smartcar_dev','smartcar','CONNECT')
       OR has_database_privilege('smartcar','smartcar_dev','CONNECT') THEN
        RAISE EXCEPTION '开发库和正式库 CONNECT 权限未隔离';
    END IF;
END $$;
SQL
dba <<SQL
SET password_encryption = 'scram-sha-256';
ALTER ROLE smartcar_dev LOGIN PASSWORD '$password';
SQL

# Only the trusted installed production executable is invoked by root.
install -m 0755 "$prod" "$bin"
env -i PATH="$PATH" SMARTCAR_CONFIG="$dir/config.env" "$prod" admin init >"$dir/admin-once"
PGPASSWORD=$password runuser -u nobody -- psql -X -w -h 127.0.0.1 -p 5432 \
    -U smartcar_dev -d smartcar_dev -v ON_ERROR_STOP=1 <"$src/seed-dev.sql"
unset password secret
install -m 0644 "$src/smartcar-dev.service" "$unit"
systemctl daemon-reload
systemctl enable --now smartcar-dev.service
for ((i=0; i<30; i++)); do
    if [[ $(curl -q --noproxy '*' -s --max-time 2 -o /dev/null -w '%{http_code}' \
        http://127.0.0.1:8091/readyz) == 204 ]]; then
        echo "开发站已就绪：$origin；临时密码见 $dir/admin-once，请在 24 小时内修改并删除该文件。"
        exit 0
    fi
    sleep 1
done
die '开发站未就绪，请检查 journalctl -u smartcar-dev，已有数据保留'
