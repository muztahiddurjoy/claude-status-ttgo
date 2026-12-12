# Claude Status TTGO

A desk gadget that shows how much of your Claude usage limit is left, on a
LilyGO TTGO T-Display (ESP32).

- **Session limit** (5-hour window) with a live reset countdown
- **Weekly limit** with its reset time
- **Several Claude accounts**, one page each
- **API spend and credit** for the Claude API and OpenRouter (optional)

A small Go daemon runs on the Linux machine where you use Claude Code, reads the
limits and sends them to the board over USB or Wi-Fi.

| Folder | Contents |
| --- | --- |
| [`firmware/`](firmware) | PlatformIO project for the T-Display |
| [`web_server/`](web_server) | `limitd`, the background daemon |
| [`docs/PLAN.md`](docs/PLAN.md) | Design and implementation plan |

> **Status:** in development.

Unofficial project, not affiliated with or endorsed by Anthropic.

## License

[MIT](LICENSE)
