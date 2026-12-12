# Implementation plan

## Goal

A LilyGO TTGO T-Display (ESP32, 1.14" 240x135 ST7789) that sits on the desk and
shows how much Claude usage is left: the 5-hour session limit, the weekly limit,
and optionally other accounts and prepaid API credit. A small daemon on the Linux
machine that runs Claude Code supplies the data.

## Findings that shaped the design

| Question | Finding | Decision |
| --- | --- | --- |
| Where do the limits come from? | `claude -p "/usage"` prints them without a model call (0 tokens, $0) | Poll the CLI. The daemon never reads the OAuth token |
| Can it be more live? | Claude Code pipes `rate_limits` JSON to the status line command after each response | Optional `statusline` subcommand; the newest reading wins |
| Is the CLI heavy? | ~220 MB for 4 s by default; ~175 MB for 1.6 s without plugins and MCP servers | Run it lean, briefly, every 5 minutes |
| Which language idles smallest? | Node ~50 MB, Python ~15-20 MB, Go ~8 MB measured, one binary, no runtime | Go, standard library only |
| Who connects to whom? | Desktop firewalls commonly block inbound LAN connections | The daemon pushes to the board. Nothing is opened on the laptop |
| Is there an API for the Claude credit balance? | No. Only spend is available, and it needs an organization Admin key | Show spend against a budget you set |

## Architecture

```text
 claude -p "/usage" --+
 status line JSON ----+--> limitd (Go, systemd user service) --+-- USB serial --> T-Display
 spend/credit APIs ---+        |                               +-- Wi-Fi HTTP --> T-Display
                               +--> http://127.0.0.1:8787/api/status (JSON)
```

- **USB** works whenever the paired board is plugged in. `limitd pair` remembers that
  one board, so the daemon never opens other serial devices.
- **Wi-Fi** is for any other power source. `limitd pair` sends the network
  credentials and a random token over USB once; later pushes must carry the token.
- The payload carries the current time, so the board needs no NTP and no internet.
  It counts down locally and marks data as stale when pushes stop.

## Wire format

One JSON object, as a line over USB or the body of `POST /api/status`:

```json
{"v":1,"now":1765500000,"tz":21600,
 "accounts":[{"name":"Personal","plan":"Pro","as_of":1765499990,
   "limits":[{"label":"Session","used":12,"resets":1765510000,"window":18000},
             {"label":"Week","used":25,"resets":1765900000,"window":604800}]}],
 "credits":[{"name":"Claude API","used":12.5,"total":50}]}
```

## Steps

1. Repository: README, licence, plan. Publish.
2. Daemon: `/usage` parser with tests.
3. Daemon: configuration, collector, status line input.
4. Daemon: spend and credit providers.
5. Daemon: USB and Wi-Fi delivery, pairing.
6. Daemon: local HTTP endpoint, CLI, systemd unit, installer.
7. Firmware: PlatformIO project, model and JSON parsing, native tests.
8. Firmware: UI, plus a desktop simulator that renders the same code to PNG.
9. Firmware: serial, Wi-Fi, buttons.
10. End-to-end check, documentation, screenshots.

## Trade-offs

- The `/usage` text is meant for people and may change. The parser is isolated and
  tested, a failure is shown as stale data rather than a wrong number, and the
  documented status line input is an alternative.
- Wi-Fi pushes are plain HTTP on the LAN. They contain percentages and account
  labels only, never credentials.
- The simulator checks layout, not the physical panel's colours or backlight.

---

# Version 0.2: faces, terminal app, Windows and macOS

## What changes

| Area | Change |
| --- | --- |
| Buttons | Left: next face, hold for next page. Right: rotate, hold for brightness |
| Faces | Eight designs, each in landscape and portrait |
| Daemon | Reads the limits every 10 seconds, and runs on Linux, macOS and Windows |
| Terminal app | `limitd` without arguments opens a btop-like screen to watch limits, change settings and pair boards |
| Releases | GitHub Actions tests on all three systems and publishes binaries |

## Decisions

- **10-second polling** was measured first: 12 checks in a row succeeded, at about 10%
  of one CPU core. The interval is configurable, and errors back off up to 5 minutes.
- **The terminal app is a client of the daemon**, because only one program can hold the
  USB port. Reads are open on localhost; actions need a token from a file only the user
  can read, so a web page cannot trigger them.
- **The daemon reloads its configuration** when a file changes. Editing by hand and
  editing in the terminal app behave the same.
- **Dependencies:** Bubble Tea for the terminal app and go.bug.st/serial for the three
  operating systems. The versions still build with Go 1.18.
- **Background service:** systemd on Linux, launchd on macOS, the per-user Run key on
  Windows. None needs administrator rights.

## Steps

1. Firmware: shared drawing helpers, then the faces, checked in the simulator.
2. Firmware: buttons, rotation, and settings over USB and Wi-Fi.
3. Daemon: cross-platform serial, paths and services.
4. Daemon: 10-second polling, reload, history, control endpoints.
5. Terminal app.
6. CI and release workflow.
7. Flash and check on the real board. Documentation.
