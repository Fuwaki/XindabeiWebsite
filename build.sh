#!/bin/sh
set -eu
cd "$(dirname "$0")"
mkdir -p dist
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/smartcar-linux-x64 .
stage=$(mktemp -d)
trap 'rm -f "$stage"/smartcar-linux-x64 "$stage"/install.sh "$stage"/smartcar.service "$stage"/config.env.example "$stage"/Caddyfile "$stage"/README.md; rmdir "$stage"' EXIT
install -m 0755 dist/smartcar-linux-x64 deploy/install.sh "$stage/"
install -m 0644 deploy/smartcar.service deploy/config.env.example deploy/Caddyfile README.md "$stage/"
tar --owner=0 --group=0 -czf dist/smartcar-linux-x64.tar.gz -C "$stage" smartcar-linux-x64 install.sh smartcar.service config.env.example Caddyfile README.md
