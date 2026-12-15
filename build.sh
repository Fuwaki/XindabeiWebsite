#!/bin/sh
set -eu
cd "$(dirname "$0")"
version=${1:-$(cat VERSION)}
case "$version" in ''|*[!A-Za-z0-9._-]*) echo "无效的版本号" >&2; exit 1;; esac
mkdir -p dist
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w -X main.version=$version" -o dist/smartcar-linux-x64 .
sh deploy/package.sh "$version"
