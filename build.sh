#!/bin/sh
set -eu
cd "$(dirname "$0")"
version=${1:-$(cat VERSION)}
case "$version" in ''|*[!A-Za-z0-9._-]*) echo "无效的版本号" >&2; exit 1;; esac
mkdir -p dist
# The scene frontend is embedded into the binary. Rebuild it when the Node
# toolchain is installed; otherwise the bundle committed under
# internal/web/static is used, so offline and vendored builds keep working.
if [ -f ui/package.json ] && [ "${SKIP_UI_BUILD:-0}" != "1" ]; then
  if [ -d ui/node_modules ]; then
    (cd ui && npm run build)
  else
    echo "跳过前端构建：未安装 ui/node_modules，使用已提交的 internal/web/static 产物" >&2
  fi
fi
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w -X main.version=$version" -o dist/smartcar-linux-x64 .
sh deploy/package.sh "$version"
