#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
version=${1:?需要版本号}
case "$version" in *[!A-Za-z0-9._-]*) exit 1;; esac
stage=$(mktemp -d)
trap 'rm -f "$stage"/smartcar-linux-x64 "$stage"/install.sh "$stage"/smartcar.service "$stage"/config.env.example "$stage"/Caddyfile "$stage"/README.md "$stage"/VERSION "$stage"/SHA256SUMS; rmdir "$stage"' EXIT
install -m 0755 dist/smartcar-linux-x64 deploy/install.sh "$stage/"
install -m 0644 deploy/smartcar.service deploy/config.env.example deploy/Caddyfile README.md "$stage/"
printf '%s\n' "$version" > "$stage/VERSION"
(cd "$stage" && sha256sum smartcar-linux-x64 smartcar.service install.sh config.env.example Caddyfile README.md VERSION > SHA256SUMS)
archive=dist/smartcar-linux-x64-$version.tar.gz
tar --owner=0 --group=0 -czf "$archive.tmp" -C "$stage" smartcar-linux-x64 install.sh smartcar.service config.env.example Caddyfile README.md VERSION SHA256SUMS
mv -f "$archive.tmp" "$archive"
cp "$archive" dist/smartcar-linux-x64.tar.gz
sha256sum "$archive"
