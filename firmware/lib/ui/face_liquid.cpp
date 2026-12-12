// Liquid: the screen is a tank, and the water level is what is left of the session.
#include <math.h>
#include <stdio.h>

#include "draw.h"

void drawLiquid(Canvas& c, const Status& s, const Account& a, const View& v) {
  constexpr uint32_t kTank = rgb(10, 20, 30), kWhite = rgb(240, 250, 255), kSoft = rgb(176, 205, 220);
  const bool tall = c.height() > c.width();
  const Reading session = read(a, 0, s, v), week = read(a, 1, s, v);
  const uint32_t front = session.left < kLow ? rgb(186, 48, 48) : session.left < kMedium ? rgb(184, 112, 20) : rgb(14, 124, 160);
  const uint32_t back = blend(kTank, front, 0.55f);
  c.fillScreen(kTank);

  const int top = 24, w = c.width(), h = c.height();
  const float level = top + (h - top) * (1 - session.left / 100);
  const float t = v.ms / 1000.0f;
  for (int x = 0; x < w; x++) {
    const int yb = lroundf(level - 2 + 3.5f * sinf(x * 0.045f - t * 1.3f));
    const int yf = lroundf(level + 2 + 3.0f * sinf(x * 0.060f + t * 1.9f));
    c.drawFastVLine(x, yb, h - yb, back);
    c.drawFastVLine(x, yf, h - yf, front);
    c.drawPixel(x, yf, blend(front, kWhite, 0.5f));
  }
  // Bubbles rise from fixed columns and start again at the bottom.
  for (int i = 0; i < 7; i++) {
    const float depth = h - level;
    if (depth < 14) break;
    const float rise = fmodf(t * (9 + i * 2) + i * 37, depth);
    c.drawCircle((i * 53 + 21) % w, int(h - rise), 1 + i % 3, blend(front, kWhite, 0.35f));
  }

  header(c, s, v, a.name, a.plan, a.asOf, kWhite, kSoft, rgb(120, 214, 240));
  const int cx = tall ? w / 2 : 74, cy = tall ? 92 : 70;
  text(c, fontHuge, kWhite, Datum::middle_center, cx, cy, session.number);
  text(c, fontMedium, kWhite, Datum::middle_center, cx, cy + 29, "% left");

  char line[32];
  const int x = tall ? w / 2 : 186;
  const Datum datum = Datum::middle_center;
  text(c, fontSmall, kSoft, datum, x, tall ? 148 : 45, session.lead);
  text(c, fontMedium, kWhite, datum, x, tall ? 166 : 62, session.countdown);
  if (!week.present) return;
  snprintf(line, sizeof(line), "%s %s", week.label, week.percent);
  text(c, fontMedium, kWhite, datum, x, tall ? 200 : 93, line);
  text(c, fontSmall, kSoft, datum, x, tall ? 218 : 111, week.resets);
}
