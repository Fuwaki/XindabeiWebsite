#!/bin/sh
# Run without root. All installation paths and service management are local to
# the temporary workspace. OLD_BIN and TEST_DATABASE_URL are fixture inputs.
set -eu
: "${TEST_DATABASE_URL:?use a disposable empty database}"
: "${OLD_BIN:?path to the previous Linux x64 executable}"
[ "$(id -u)" != 0 ] || exit 1
box=$(mktemp -d)
export box
mkdir -p "$box/usr/local/bin" "$box/etc/systemd/system" "$box/etc/smartcar" "$box/current" "$box/tools"
cleanup() {
    if [ -s "$box/pid" ]; then kill "$(cat "$box/pid")" 2>/dev/null || true; fi
    case "$box" in /tmp/tmp.??????????) rm -rf -- "$box";; esac
}
trap cleanup EXIT
tar -C "$box/current" -xzf dist/smartcar-linux-x64.tar.gz
cd "$box/current"
sha256sum -c --status SHA256SUMS
# Substitute the sandbox root before running the release script.
sed -e "s|/usr/local/bin|$box/usr/local/bin|g;s|/etc/systemd|$box/etc/systemd|g;s|/etc/smartcar|$box/etc/smartcar|g;s|/var/lib/smartcar-release|$box/var/lib/smartcar-release|g" -e '/^\[ "$(id -u)"/d' install.sh > sandbox.sh
cat > "$box/tools/systemctl" <<'EOF'
#!/bin/sh
set -eu
case "$1" in
  daemon-reload) exit 0;;
  is-active) kill -0 "$(cat "$box/pid")";;
  restart)
    if [ -f "$box/pid" ]; then
      kill "$(cat "$box/pid")" || true
      sleep .3
    fi
    if [ -f "$box/fail-next" ]; then
      rm "$box/fail-next"
      exit 1
    fi
    SMARTCAR_CONFIG="$box/etc/smartcar/config.env" "$box/usr/local/bin/smartcar" >"$box/log" 2>&1 &
    echo $! > "$box/pid";;
  *) exit 1;;
esac
EOF
chmod 700 "$box/tools/systemctl"
export PATH="$box/tools:$PATH"
sh sandbox.sh
bin="$box/usr/local/bin/smartcar"
conf="$box/etc/smartcar/config.env"
[ "$(stat -c %a "$conf")" = 600 ]
printf 'DATABASE_URL=%s\nORIGIN=http://127.0.0.1:18092\nLISTEN=127.0.0.1:18092\nAPP_SECRET=%s\n' "$TEST_DATABASE_URL" "$("$bin" keygen)" > "$conf"
cp "$conf" "$box/saved"
install -m 0755 "$OLD_BIN" "$bin"
touch "$box/fail-next"
if sh sandbox.sh update; then echo "bad restart was accepted"; exit 1; fi
cmp "$bin" "$OLD_BIN"
sh sandbox.sh update
cmp "$bin" smartcar-linux-x64
sh sandbox.sh update
sh sandbox.sh rollback
cmp "$bin" "$OLD_BIN"
sh sandbox.sh update
cmp "$bin" smartcar-linux-x64
cmp "$conf" "$box/saved"
echo altered >> smartcar.service
if sh sandbox.sh update; then echo "bad checksum was accepted"; exit 1; fi
echo "update tests passed"
