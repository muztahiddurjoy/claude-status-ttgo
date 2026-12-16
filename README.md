# Claude Status TTGO

A desk gadget that shows how much of your Claude usage limit is left, on a LilyGO
TTGO T-Display (ESP32).

![Eight faces: rings, fuel gauges, liquid, LCD watch, battery, terminal, buddy, horizon](docs/screens/faces.png)

- **Session limit** (5-hour window) with a live countdown, and the **weekly limit**
- **Eight faces**, from car fuel gauges to a creature whose mood follows your limit,
  in landscape and portrait
- **Several Claude accounts**, found automatically, with a button to switch between them
- Optional **API credit** for the Claude API and OpenRouter
- Works over **USB**, or over **Wi-Fi** with the board on any other power source
- **`limitd`**, a small program for **Linux, macOS and Windows** with a btop-like terminal app

`limitd` runs in the background on the computer where you use Claude Code. It takes about
8 MB of memory, opens no network port beyond localhost, and never reads your Claude login
token.

![The terminal app: limits with bars, a usage graph, the board and an event log](docs/screens/terminal-app.png)

> Unofficial project, not affiliated with or endorsed by Anthropic.

## How it works

```text
 claude -p "/usage" --+
 status line JSON ----+--> limitd (systemd user service) --+-- USB serial --> T-Display
 spend/credit APIs ---+                                    +-- Wi-Fi HTTP --> T-Display
```

Every 10 seconds `limitd` asks the Claude Code CLI for `/usage`. Several accounts take turns,
so with three of them each is read every 30 seconds. That is a local command:
it makes no model call and uses none of your limit. The result is pushed to the board, which
counts down by itself and shows a warning when updates stop. The reasoning is in
[docs/PLAN.md](docs/PLAN.md).

Each check starts the CLI for a second or more. At every 10 seconds that is roughly 5 to 10% of
one CPU core, whatever the number of accounts, so on battery you may prefer 30 or 60 seconds.

## Set up

You need a LilyGO TTGO T-Display (the original ESP32 one, 240x135), a USB **data** cable, and
[Claude Code](https://code.claude.com) signed in with a subscription.

### 1. Install limitd

Linux and macOS:

```bash
curl -fsSL https://raw.githubusercontent.com/muztahiddurjoy/claude-status-ttgo/main/install.sh | sh
```

Windows, in PowerShell:

```powershell
irm https://raw.githubusercontent.com/muztahiddurjoy/claude-status-ttgo/main/install.ps1 | iex
```

Both check the download and install for your user only. Or build it with Go 1.18 or later:
`./web_server/install.sh`.

### 2. Flash the board

With [PlatformIO](https://platformio.org):

```bash
cd firmware && pio run -t upload
```

Or download `claude-status-firmware.bin` from the
[latest release](https://github.com/muztahiddurjoy/claude-status-ttgo/releases/latest) and run
`esptool write_flash 0x0 claude-status-firmware.bin`. This file replaces everything on the
board, so pair it again afterwards.

### 3. Open the terminal app

```bash
limitd
```

Press `s` to start the background service, now and at every login. Press `p` to pair the
board and give it Wi-Fi, if you like.

## The board

| Button | Press | Hold |
| --- | --- | --- |
| Left (GPIO 0) | Next Claude account | More: all limits of this account, credit |
| Right (GPIO 35) | Rotate by 90° | Brightness |

![One account, and the next one just after pressing the left button](docs/screens/accounts.png)

The face is changed in the terminal app, with `f`. The board remembers the account, the face
and the rotation when it loses power.

Boards with firmware 0.2 also work with this version of `limitd`, but there the left button
still changes the face. [Flash the board](#2-flash-the-board) to get the new buttons.

![The same faces in portrait](docs/screens/faces-tall.png)

On the limit bars, the white notch marks an even pace: if the bar ends to the right of it, you
have used less than the time that has passed.

## The terminal app

| Key | Action |
| --- | --- |
| `s` | Start or stop the background service |
| `p` | Pair a board |
| `c` | Settings: check interval, accounts, API credit |
| `f` / `F` | Next or previous face |
| `r` | Rotate the board |
| `[` `]` | Brightness |
| `space` | Check the limits now |
| `q` | Quit. The service keeps running |

Everything also works without it: `limitd start`, `stop`, `pair` and `status`.

### Several Claude accounts

Claude Code keeps each login in its own folder when you give it one, for example with an alias
in `~/.bashrc`:

```bash
alias claude-work='CLAUDE_CONFIG_DIR=~/.claude-work claude'
```

`limitd` finds `~/.claude` and every folder named like `~/.claude-work` by itself. An account
appears on the board within seconds of signing in, and goes when you sign out. Up to 8 fit.

Press `c` for the list of folders. There you can

- press `enter` to change the name on the board, which is the folder's name at first
- press `i` to sign in
- press `d` to hide an account, or to show it again
- choose "Add a Claude account" for a folder with another name or in another place

![The terminal app with three accounts in a table](docs/screens/terminal-app-accounts.png)

### API credit

| Platform | Shows | Key needed |
| --- | --- | --- |
| `anthropic` | This month's Claude API spend, against the budget you set | [Admin API key](https://platform.claude.com/docs/en/manage-claude/admin-api-keys), which individual Console accounts cannot create |
| `openrouter` | Remaining credit | [Management key](https://openrouter.ai/docs/guides/overview/auth/management-api-keys) |

Anthropic has no API for the prepaid balance, so "left" there means budget minus spend, and
the figures can lag by several hours.

### Instant updates

Claude Code can also hand over the limits after every response. Add this to
`~/.claude/settings.json`, if you have no status line yet. Every account has its own
`settings.json`, in its own folder:

```json
{ "statusLine": { "type": "command", "command": "~/.local/bin/limitd statusline" } }
```

### Configuration file

The terminal app writes `config.json` in `~/.config/limitd` (Linux),
`~/Library/Application Support/limitd` (macOS) or `%AppData%\limitd` (Windows). You can edit it
by hand too, and changes apply within seconds. See
[config.example.json](web_server/config.example.json).

| Option | Meaning |
| --- | --- |
| `poll_seconds` | Seconds between checks, default 10, at least 5 |
| `listen` | Local address, default `127.0.0.1:8787`. `GET /api/status` there returns the limits as JSON |
| `claude_path` | Path of the `claude` program, when it is not found automatically |
| `accounts` | Only for what is not found automatically, or should differ: `name`, `config_dir` (that account's `CLAUDE_CONFIG_DIR`), `hidden`. These come first on the board, in this order |
| `credits` | Up to 3: `type`, `name`, `key_file`, `budget` |

## Privacy and security

- The daemon runs the `claude` CLI and lets it authenticate. It checks that
  `.credentials.json` exists in a Claude folder, but does not open it. On macOS, where there is
  no such file, it looks in `.claude.json` for an account.
- The board receives account labels, plan names, percentages, reset times and dollar
  amounts. It never receives keys.
- `limitd pair` sends the Wi-Fi password over the USB cable. The board stores it
  unencrypted in flash, as most ESP32 devices do.
- Wi-Fi updates are plain HTTP on your own network, and the board accepts them only with
  the random token from pairing.
- API keys are kept in files that only you can read (on Windows, in your user profile).
- Actions on the local address need a token from a file in the configuration folder, so a web
  page in your browser cannot trigger them.

## Troubleshooting

| Problem | Try |
| --- | --- |
| Board says "Waiting" | Open `limitd`: is the service running and the board paired? |
| Board says "No reading yet" | `limitd status`, then check that `claude -p "/usage"` prints limits |
| An account is missing | Press `c` in `limitd`: is it signed in, and not hidden? |
| Board says "offline" | The computer is asleep or on another network |
| "Port in use" when flashing | Stop the service first: `limitd stop` |
| "No permission" on Linux | `sudo usermod -aG dialout $USER`, then log in again |
| No serial device found | Use a data cable. Windows and macOS may need the CH9102 or CP210x driver |

The wording of `/usage` can change between Claude Code versions (tested with 2.1.346). If
it does, the daemon logs an error and the board marks the data as old. The status line
method above keeps working, because its format is documented.

## Development

```bash
cd web_server && go vet ./... && go test ./...

cd firmware
pio test -e native           # model tests, on your computer
pio run -e sim -t exec       # render every screen to docs/screens (needs libsdl2-dev)
limitd status | .pio/build/sim/program my-limits.png 1 0   # face 1, account 0
```

| Folder | Contents |
| --- | --- |
| [`firmware/`](firmware) | PlatformIO project: `lib/status` (model), `lib/ui` (screens), `src` (board), `sim` (simulator) |
| [`web_server/`](web_server) | The `limitd` program: background service and terminal app |
| [`docs/`](docs) | Plan and screenshots |

Pushing a tag such as `v0.3.0` builds and publishes a release.

## License

[MIT](LICENSE). The screens use the [Inter](https://github.com/rsms/inter) typeface under
the [SIL Open Font License](firmware/lib/ui/OFL.txt).
