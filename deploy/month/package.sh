#!/bin/bash
# Assemble a self-contained installer from the tested binary release.
set -euo pipefail
cd "$(dirname "$0")/../.."
version=$(cat VERSION)
[[ $version =~ ^[0-9A-Za-z._-]+$ ]]
archive="dist/smartcar-linux-x64-$version.tar.gz"
out="dist/smartcar-month-$version.tar.gz"
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT
mkdir "$stage/verify"
tar --no-same-owner -xzf "$archive" -C "$stage/verify"
(cd "$stage/verify" && sha256sum -c SHA256SUMS && [[ $(cat VERSION) == "$version" ]])
for file in install.sh manage.sh; do
    bash -n "deploy/month/$file"
    install -m 0755 "deploy/month/$file" "$stage/"
done
install -m 0644 deploy/month/README.md "$stage/"
install -m 0644 deploy/month/campus.py "$stage/"
install -m 0644 "$archive" "$stage/smartcar-linux-x64.tar.gz"
files=(install.sh manage.sh campus.py README.md smartcar-linux-x64.tar.gz)
(cd "$stage" && sha256sum "${files[@]}" > SHA256SUMS)
tar --owner=0 --group=0 -czf "$stage/bundle.tar.gz" -C "$stage" "${files[@]}" SHA256SUMS
mv "$stage/bundle.tar.gz" "$out"
sha256sum "$out"
