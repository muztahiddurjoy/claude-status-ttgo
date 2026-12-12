#!/bin/sh
# Builds limitd from source and installs it for the current user. No root needed.
set -eu
cd "$(dirname "$0")"
bin="$HOME/.local/bin"
mkdir -p "$bin"
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o limitd .
install -m 755 limitd "$bin/limitd"
echo "Installed $bin/limitd. Run: limitd"
