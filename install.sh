#!/bin/sh
# Installs claude-plugin-cache-prune on macOS or Linux:
#   curl -fsSL https://raw.githubusercontent.com/OWNER/claude-plugin-cache-prune/main/install.sh | sh
# Set INSTALL_DIR to choose where the binary goes (default ~/.local/bin).
set -eu

REPO="${CLAUDE_PLUGIN_CACHE_PRUNE_REPO:-OWNER/claude-plugin-cache-prune}"
NAME=claude-plugin-cache-prune
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) echo "Unsupported OS: $(uname -s). On Windows use install.ps1." >&2; exit 1 ;;
esac
case "$(uname -m)" in
  arm64 | aarch64) arch=arm64 ;;
  x86_64 | amd64) arch=amd64 ;;
  *) echo "Unsupported CPU: $(uname -m)" >&2; exit 1 ;;
esac

asset="$NAME-$os-$arch"
base="https://github.com/$REPO/releases/latest/download"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "Downloading $asset..."
curl -fsSL "$base/$asset" -o "$tmp/$asset"
curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt"

expected="$(grep " $asset\$" "$tmp/checksums.txt" | cut -d' ' -f1)"
if command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum "$tmp/$asset" | cut -d' ' -f1)"
else
  actual="$(shasum -a 256 "$tmp/$asset" | cut -d' ' -f1)"
fi
if [ -z "$expected" ] || [ "$expected" != "$actual" ]; then
  echo "Checksum mismatch for $asset, aborting." >&2
  exit 1
fi

mkdir -p "$INSTALL_DIR"
mv "$tmp/$asset" "$INSTALL_DIR/$NAME"
chmod +x "$INSTALL_DIR/$NAME"
echo "Installed $INSTALL_DIR/$NAME"

case ":$PATH:" in
  *":$INSTALL_DIR:"*) echo "Run: $NAME" ;;
  *) echo "Add $INSTALL_DIR to your PATH, or run: $INSTALL_DIR/$NAME" ;;
esac
