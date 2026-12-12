// Terminal: green phosphor text with scan lines.
#include <math.h>
#include <stdio.h>
#include <string.h>

#include "draw.h"

void drawTerminal(Canvas& c, const Status& s, const Account& a, const View& v) {
  constexpr uint32_t kScreen = rgb(4, 14, 8), kGreen = rgb(96, 240, 140), kDark = rgb(40, 128, 74);
  const bool tall = c.height() > c.width();
  const Reading session = read(a, 0, s, v), week = read(a, 1, s, v);
  const int columns = tall ? 16 : 29;
  c.fillScreen(kScreen);
  int row = 0;
  const auto print = [&](uint32_t color, const char* value) {
    text(c, lgfx::fonts::AsciiFont8x16, color, Datum::top_left, 4, 4 + row++ * 16, value);
  };
  const auto meter = [&](float left) {
    char line[32] = "[";
    const int cells = columns - 2, lit = int(lroundf(left * cells / 100));
    for (int i = 0; i < cells; i++) line[1 + i] = i < lit ? '#' : '.';
    strcpy(line + 1 + cells, "]");
    print(left < kLow ? kBad : left < kMedium ? kWarn : kGreen, line);
  };
  char line[48], clock[16];

  if (v.silence > kOfflineAfter) {
    formatDuration(v.silence, clock, sizeof(clock));
    snprintf(line, sizeof(line), tall ? "! lost %s" : "! link lost %s ago", clock);
    print(kWarn, line);
  } else {
    formatClock(v.now, s.tz, false, clock, sizeof(clock));
    snprintf(line, sizeof(line), tall ? "%.0s%s" : "limits@%s  %s", a.name, clock);
    print(kDark, line);
  }
  if (tall) print(kGreen, a.name);

  for (int i = 0; i < 2; i++) {
    const Reading& r = i ? week : session;
    if (!r.present) break;
    if (tall) {
      row++;
      snprintf(line, sizeof(line), "%-11s%4s", r.label, r.percent);
      print(kGreen, line);
      meter(r.left);
      snprintf(line, sizeof(line), "%s%s", r.resets[0] ? "in " : "", r.countdown);
      print(kDark, line);
    } else {
      snprintf(line, sizeof(line), "%-9s%4s  %s%s", r.label, r.percent, r.resets[0] ? "in " : "", r.countdown);
      print(kGreen, line);
      meter(r.left);
      if (i == 0) row++;
    }
  }
  row++;
  print(kGreen, v.ms / 500 % 2 ? "$ " : "$ _");
  for (int y = 0; y < c.height(); y += 3) {  // scan lines: darken every third row
    for (int x = 0; x < c.width(); x++) {
      c.drawPixel(x, y, blend(c.readPixelRGB(x, y).RGB888(), 0, 0.3f));
    }
  }
}
