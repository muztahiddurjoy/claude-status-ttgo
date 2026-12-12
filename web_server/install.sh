#!/bin/sh
# Builds limitd and installs it for the current user. No root needed.
# cgo stays on: the system resolver is what finds the board's .local name.
set -eu
cd "$(dirname "$0")"

bin="$HOME/.local/bin"
units="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"

CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o limitd .
mkdir -p "$bin" "$units"
install -m 755 limitd "$bin/limitd"
install -m 644 limitd.service "$units/limitd.service"
systemctl --user daemon-reload

cat <<MSG
Installed $bin/limitd

Next:
  1. Plug in the board and run:   limitd pair
  2. Start it now and at login:   systemctl --user enable limitd && systemctl --user restart limitd
  3. Watch it:                    journalctl --user -u limitd -f
MSG
