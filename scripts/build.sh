#!/bin/sh
# Cross-compile release binaries into dist/, plus a SHA-256 checksum file.
set -eu

cd "$(dirname "$0")/.."
VERSION="${VERSION:-$(git describe --tags --always 2>/dev/null || echo dev)}"
TARGETS="darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64 windows/arm64"
NAME=claude-plugin-cache-prune

rm -rf dist
mkdir -p dist
for target in $TARGETS; do
  os="${target%/*}"
  arch="${target#*/}"
  ext=""
  [ "$os" = windows ] && ext=".exe"
  out="dist/$NAME-$os-$arch$ext"
  echo "building $out"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$out" .
done

cd dist
if command -v sha256sum >/dev/null 2>&1; then
  sha256sum "$NAME"-* > checksums.txt
else
  shasum -a 256 "$NAME"-* > checksums.txt
fi
