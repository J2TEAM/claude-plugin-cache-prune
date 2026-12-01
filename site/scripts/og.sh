#!/bin/sh
# Renders og/og.html to public/og-<lang>.png (1200x630) with headless Chrome.
# Set CHROME to the browser binary if it is not in the default macOS location.
set -eu
cd "$(dirname "$0")/.."
CHROME="${CHROME:-/Applications/Google Chrome.app/Contents/MacOS/Google Chrome}"
for lang in en vi; do
  "$CHROME" --headless --disable-gpu --hide-scrollbars --force-device-scale-factor=1 \
    --allow-file-access-from-files --virtual-time-budget=2000 \
    --window-size=1200,630 --screenshot="public/og-$lang.png" \
    "file://$PWD/og/og.html?lang=$lang" 2>/dev/null
  echo "public/og-$lang.png"
done
