#!/bin/sh
# Installs the latest limitd release for the current user on Linux or macOS.
#   curl -fsSL https://raw.githubusercontent.com/muztahiddurjoy/claude-status-ttgo/main/install.sh | sh
set -eu

base="https://github.com/muztahiddurjoy/claude-status-ttgo/releases/latest/download"
case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) echo "This script is for Linux and macOS. On Windows use install.ps1." >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) echo "No release for $(uname -m). Build it from source, see the README." >&2; exit 1 ;;
esac

name="limitd-$os-$arch"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
curl -fsSL -o "$tmp/$name" "$base/$name"
curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt"
cd "$tmp"
if command -v sha256sum >/dev/null; then
  grep " $name\$" checksums.txt | sha256sum -c - >/dev/null
else
  grep " $name\$" checksums.txt | shasum -a 256 -c - >/dev/null
fi

bin="$HOME/.local/bin"
mkdir -p "$bin"
install -m 755 "$name" "$bin/limitd"
echo "Installed $bin/limitd ($("$bin/limitd" version))"
case ":$PATH:" in
  *":$bin:"*) echo "Run: limitd" ;;
  *) echo "Add $bin to your PATH, then run: limitd" ;;
esac
