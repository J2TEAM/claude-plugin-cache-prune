#!/bin/sh
# Installs claude-plugin-cache-prune on macOS or Linux:
#   curl -fsSL https://raw.githubusercontent.com/J2TEAM/claude-plugin-cache-prune/main/install.sh | sh
# Set INSTALL_DIR to choose where the binary goes (default ~/.local/bin).
# If that dir is not on PATH, it asks before editing your shell startup file;
# set ADD_TO_PATH=yes or ADD_TO_PATH=no to answer in advance.
set -eu

REPO="${CLAUDE_PLUGIN_CACHE_PRUNE_REPO:-J2TEAM/claude-plugin-cache-prune}"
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
# Absolute, no trailing slash: needed for the PATH check and the rc line.
INSTALL_DIR="$(cd "$INSTALL_DIR" && pwd)"
mv "$tmp/$asset" "$INSTALL_DIR/$NAME"
chmod +x "$INSTALL_DIR/$NAME"
echo "Installed $INSTALL_DIR/$NAME"

case ":$PATH:" in
  *":$INSTALL_DIR:"*)
    echo "Run: $NAME"
    exit 0
    ;;
esac

# Not on PATH yet: offer to add it to the user's shell startup file.
case "$INSTALL_DIR" in
  "$HOME"/*) dir_expr="\$HOME${INSTALL_DIR#"$HOME"}" ;;
  *) dir_expr="$INSTALL_DIR" ;;
esac
line="export PATH=\"$dir_expr:\$PATH\""
case "$(basename "${SHELL:-sh}")" in
  zsh) rc="${ZDOTDIR:-$HOME}/.zshrc" ;;
  bash)
    if [ "$os" = darwin ]; then
      # macOS Terminal opens login shells, which read only the first of these
      # that exists, so creating .bash_profile would hide an existing .profile.
      rc="$HOME/.bash_profile"
      for f in "$HOME/.bash_profile" "$HOME/.bash_login" "$HOME/.profile"; do
        if [ -f "$f" ]; then
          rc="$f"
          break
        fi
      done
    else
      rc="$HOME/.bashrc"
    fi
    ;;
  fish)
    rc="$HOME/.config/fish/config.fish"
    # Works on every fish version (fish_add_path needs 3.2+).
    line="contains -- \"$dir_expr\" \$PATH; or set -gx PATH \"$dir_expr\" \$PATH"
    ;;
  *) rc="$HOME/.profile" ;;
esac

# ADD_TO_PATH=yes|no answers without asking. Otherwise ask on the terminal,
# which still works under `curl | sh` because the answer is read from /dev/tty.
answer="${ADD_TO_PATH:-}"
case "$INSTALL_DIR" in
  *'"'* | *'$'* | *'`'* | *'\'*)
    # These would be expanded inside the quoted rc line.
    echo "Not editing $rc automatically: $INSTALL_DIR contains shell special characters."
    answer=n
    ;;
esac
if [ -z "$answer" ]; then
  if (: </dev/tty) 2>/dev/null; then
    printf '%s is not on your PATH. Add it to %s? [Y/n] ' "$INSTALL_DIR" "$rc" >/dev/tty
    read -r answer </dev/tty || answer=n
    answer="${answer:-y}"
  else
    answer=n
  fi
fi

case "$answer" in
  [yY]*)
    mkdir -p "$(dirname "$rc")"
    if grep -qsF "$line" "$rc"; then
      echo "$rc already adds $INSTALL_DIR to PATH."
    else
      printf '\n# Added by the %s installer\n%s\n' "$NAME" "$line" >>"$rc"
      echo "Added to $rc."
    fi
    echo "Open a new terminal, then run: $NAME"
    ;;
  *)
    echo "PATH not changed. Run it with: $INSTALL_DIR/$NAME"
    echo "To add it later, put this line in $rc:"
    echo "  $line"
    ;;
esac
