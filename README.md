# Claude Status TTGO

A desk gadget that shows how much of your Claude usage limit is left, on a LilyGO
TTGO T-Display (ESP32).

<p>
  <img src="docs/screens/account.png" width="400" alt="Main screen: 83% of the session left, resets in 2h 57m, 74% of the week left">
  <img src="docs/screens/credits.png" width="400" alt="API credit screen: $37.50 left on Claude API, $11.80 left on OpenRouter">
</p>

- **Session limit** (5-hour window) with a live countdown to the reset
- **Weekly limit** with its reset time, and a notch that shows whether you are ahead
  of an even pace
- **Several Claude accounts**, one page each
- **API spend and credit** for the Claude API and OpenRouter (optional)
- Works over **USB**, or over **Wi-Fi** with the board on any other power source

A small Go daemon, `limitd`, runs on the Linux machine where you use Claude Code. It
uses about 8 MB of memory, opens no network port beyond localhost, and never reads
your Claude login token.

> Unofficial project, not affiliated with or endorsed by Anthropic.
>
> **Status:** the daemon and the USB protocol are tested end to end against an emulated
> board, and the screens are rendered by the same code in a simulator. Version 0.1.0
> has not been confirmed on a physical board yet.

## How it works

```text
 claude -p "/usage" --+
 status line JSON ----+--> limitd (systemd user service) --+-- USB serial --> T-Display
 spend/credit APIs ---+                                    +-- Wi-Fi HTTP --> T-Display
```

Every 5 minutes the daemon asks the Claude Code CLI for `/usage`. That is a local
command: it makes no model call and uses none of your limit. The result is pushed to the
board, which counts down by itself and shows a warning when updates stop.
The reasoning is in [docs/PLAN.md](docs/PLAN.md).

## Set up

You need a TTGO T-Display (the original ESP32 one, 240x135), a USB data cable, Linux
with systemd, [Claude Code](https://code.claude.com) signed in with a subscription,
[PlatformIO](https://platformio.org), Go 1.18 or later, and gcc.

```bash
git clone https://github.com/muztahiddurjoy/claude-status-ttgo
cd claude-status-ttgo

# 1. Flash the board
(cd firmware && pio run -t upload)

# 2. Build and install the daemon for your user (no root)
./web_server/install.sh

# 3. Link the board, and give it Wi-Fi if you like
limitd pair

# 4. Start now and at every login
systemctl --user enable --now limitd
```

If your serial port is refused, add yourself to the `dialout` group and log in again.
If `limitd` is not found, add `~/.local/bin` to your `PATH`.

The daemon keeps the board's serial port open. Stop it before flashing again:
`systemctl --user stop limitd`.

### Buttons

| Button | Action |
| --- | --- |
| Left (GPIO 0) | Next page |
| Right (GPIO 35) | Brightness |

## Configuration

Everything is optional. Create `~/.config/limitd/config.json`, starting from
[config.example.json](web_server/config.example.json), then run
`systemctl --user restart limitd`.

| Option | Meaning |
| --- | --- |
| `poll_minutes` | How often to read the limits, default 5. The board calls readings older than 20 minutes old |
| `listen` | Local JSON endpoint, default `127.0.0.1:8787`, or `"off"` |
| `claude_path` | Path of the `claude` binary, when it is not found automatically |
| `accounts` | Up to 4. `config_dir` is that account's `CLAUDE_CONFIG_DIR` |
| `credits` | Up to 3 pay-as-you-go platforms |

### A second Claude account

```bash
CLAUDE_CONFIG_DIR=~/.claude-work claude    # sign in with the other account
```

Then list both under `accounts`, as in the example file.

### API credit

| Type | Shows | Key needed |
| --- | --- | --- |
| `anthropic` | This month's Claude API spend, against the `budget` you set | [Admin API key](https://platform.claude.com/docs/en/manage-claude/admin-api-keys), which individual Console accounts cannot create |
| `openrouter` | Remaining credit | [Management key](https://openrouter.ai/docs/guides/overview/auth/management-api-keys) |

Anthropic has no API for the prepaid balance, so "left" there means budget minus spend,
and the figures can lag by several hours. Put each key in its own file and protect it
with `chmod 600`; the daemon refuses files that others can read.

### Live updates

Claude Code can hand over the limits after every response, instead of every 5 minutes.
Add this to `~/.claude/settings.json`, if you have no status line yet:

```json
{ "statusLine": { "type": "command", "command": "~/.local/bin/limitd statusline" } }
```

## Privacy and security

- The daemon runs the `claude` CLI and lets it authenticate. It does not open
  `~/.claude/.credentials.json`.
- The board receives account labels, plan names, percentages, reset times and dollar
  amounts. It never receives keys.
- `limitd pair` sends the Wi-Fi password over the USB cable. The board stores it
  unencrypted in flash, as most ESP32 devices do.
- Wi-Fi updates are plain HTTP on your own network, and the board accepts them only with
  the random token from pairing.

## Troubleshooting

| Problem | Try |
| --- | --- |
| Board says "Waiting for limitd" | `journalctl --user -u limitd -n 20` |
| Board says "No reading yet" | `limitd status`, then check that `claude -p "/usage"` prints limits |
| Board says "offline" | The computer is asleep or on another network. `avahi-resolve -n <name>.local` should find the board |
| No serial device found | Use a data cable, and look in `/dev/serial/by-id` |

The wording of `/usage` can change between Claude Code versions (tested with 2.1.346). If
it does, the daemon logs an error and the board marks the data as old. The status line
method above keeps working, because its format is documented.

## Development

```bash
cd web_server && go vet ./... && go test -race ./...

cd firmware
pio test -e native           # model tests, on your computer
pio run -e sim -t exec       # render every screen to docs/screens (needs libsdl2-dev)
limitd status | .pio/build/sim/program my-limits.png
```

| Folder | Contents |
| --- | --- |
| [`firmware/`](firmware) | PlatformIO project: `lib/status` (model), `lib/ui` (screens), `src` (board), `sim` (simulator) |
| [`web_server/`](web_server) | The `limitd` daemon, Go standard library only |
| [`docs/`](docs) | Plan and screenshots |

## License

[MIT](LICENSE). The screens use the [Inter](https://github.com/rsms/inter) typeface under
the [SIL Open Font License](firmware/lib/ui/OFL.txt).
