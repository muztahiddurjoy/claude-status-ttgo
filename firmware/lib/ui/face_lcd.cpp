// LCD: an eighties digital watch, with the unlit segments faintly visible.
#include <stdio.h>
#include <string.h>

#include "draw.h"

namespace {

constexpr uint32_t kCase = rgb(38, 40, 44);
constexpr uint32_t kGlass = rgb(172, 184, 156);
constexpr uint32_t kGhost = rgb(160, 172, 144);
constexpr uint32_t kInk = rgb(26, 32, 24);

// One seven-segment digit. Segments: top, upper right, lower right, bottom,
// lower left, upper left, middle.
void digit(Canvas& c, int x, int y, int w, int h, int t, int value) {
  static const uint8_t kSegments[] = {0x3F, 0x06, 0x5B, 0x4F, 0x66, 0x6D, 0x7D, 0x07, 0x7F, 0x6F};
  const uint8_t on = value >= 0 && value < 10 ? kSegments[value] : 0;
  const auto horizontal = [&](int top, uint32_t color) {
    for (int i = 0; i < t; i++) {
      const int inset = (i < t / 2 ? t / 2 - i : i - t / 2) + 2;
      c.drawFastHLine(x + inset, top + i, w - 2 * inset, color);
    }
  };
  const auto vertical = [&](int left, int top, int bottom, uint32_t color) {
    for (int i = 0; i < t; i++) {
      const int inset = (i < t / 2 ? t / 2 - i : i - t / 2) + 2;
      c.drawFastVLine(left + i, top + inset, bottom - top - 2 * inset, color);
    }
  };
  const auto color = [&](int bit) { return on >> bit & 1 ? kInk : kGhost; };
  const int middle = y + (h - t) / 2;
  horizontal(y, color(0));
  vertical(x + w - t, y, middle + t, color(1));
  vertical(x + w - t, middle, y + h, color(2));
  horizontal(y + h - t, color(3));
  vertical(x, middle, y + h, color(4));
  vertical(x, y, middle + t, color(5));
  horizontal(middle, color(6));
}

// Right-aligned number with `places` digits. Returns the width used.
int number(Canvas& c, int x, int y, int w, int h, int t, int value, int places, bool zeros) {
  const int step = w + t;
  for (int i = places - 1; i >= 0; i--) {
    const bool blank = value == 0 && i < places - 1 && !zeros;
    digit(c, x + i * step, y, w, h, t, blank ? -1 : value % 10);
    value /= 10;
  }
  return places * step - t;
}

}  // namespace

void drawLcd(Canvas& c, const Status& s, const Account& a, const View& v) {
  const bool tall = c.height() > c.width();
  const Reading session = read(a, 0, s, v), week = read(a, 1, s, v);
  c.fillScreen(kCase);
  c.fillSmoothRoundRect(4, 4, c.width() - 8, c.height() - 8, 8, kGlass);
  // Black is the only ink, so a warning is a blinking header.
  const bool blink = v.silence > kOfflineAfter && v.ms / 500 % 2;
  header(c, s, v, a.name, a.plan, a.asOf, kInk, blink ? kGlass : kInk, kInk, blink ? kGlass : kInk);
  c.drawFastHLine(10, 25, c.width() - 20, kInk);

  const int x = tall ? 14 : 12, y = tall ? 36 : 34;
  const int used = number(c, x, y, 26, 54, 6, atoi(session.number), 3, false);
  text(c, fontMedium, kInk, Datum::bottom_left, x + used + 3, y + 55, "%");
  text(c, fontSmall, kInk, Datum::top_left, x, y + 60, "SESSION LEFT");

  // Countdown as hours:minutes, with the colon blinking once a second.
  int64_t minutes = 0;
  if (a.limits[0].resets > v.now) minutes = (a.limits[0].resets - v.now) / 60;
  const int tx = tall ? 14 : 142, ty = tall ? 124 : 34;
  number(c, tx, ty, 13, 26, 3, int(minutes / 60), 2, true);
  if (v.ms / 500 % 2 == 0) {
    c.fillRect(tx + 33, ty + 7, 3, 3, kInk);
    c.fillRect(tx + 33, ty + 16, 3, 3, kInk);
  }
  number(c, tx + 40, ty, 13, 26, 3, int(minutes % 60), 2, true);
  text(c, fontSmall, kInk, Datum::top_left, tx, ty + 29, "TO RESET");
  if (!week.present) return;

  const int wx = tx, wy = tall ? 178 : 82;
  const int wide = number(c, wx, wy, 13, 26, 3, atoi(week.number), 3, false);
  text(c, fontSmall, kInk, Datum::bottom_left, wx + wide + 3, wy + 27, "% WK");
  if (tall) {
    text(c, fontSmall, kInk, Datum::top_left, wx, wy + 32, week.resets);
  } else {  // the session again as ten blocks
    const int lit = session.left <= 0 ? 0 : (int(session.left) + 9) / 10;
    for (int i = 0; i < 10; i++) c.fillRect(12 + i * 12, 114, 9, 8, i < lit ? kInk : kGhost);
    text(c, fontSmall, kInk, Datum::top_left, wx, wy + 31, week.resets);
  }
}
