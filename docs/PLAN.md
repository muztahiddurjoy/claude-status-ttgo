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
