// Fuel: two dashboard gauges from E to F, with a warning lamp when nearly empty.
// The needles sweep the whole scale when the face appears, like turning the key.
#include <math.h>
#include <stdio.h>

#include "draw.h"

namespace {

constexpr uint32_t kDash = rgb(10, 11, 14);
constexpr uint32_t kBezel = rgb(58, 62, 70);
constexpr uint32_t kDial = rgb(20, 22, 27);
constexpr uint32_t kTick = rgb(226, 230, 236);
constexpr uint32_t kDim = rgb(138, 146, 158);
constexpr uint32_t kNeedle = rgb(255, 92, 40);
constexpr float kSweep = 62;  // degrees each side of the top

void polar(float cx, float cy, float radius, float degrees, float& x, float& y) {
  const float angle = degrees * float(M_PI) / 180;
  x = cx + radius * sinf(angle);
  y = cy - radius * cosf(angle);
}

// What the needle shows during the start-up sweep: empty, full, then the value.
float sweepValue(float value, uint32_t since) {
  if (since < 700) return 50 - 50 * cosf(since / 700.0f * float(M_PI));
  if (since < 1600) return value + (100 - value) * (0.5f + 0.5f * cosf((since - 700) / 900.0f * float(M_PI)));
  return value;
}

void pump(Canvas& c, int x, int y, uint32_t color) {
  c.fillRoundRect(x, y, 8, 12, 1, color);
  c.fillRect(x + 2, y + 2, 4, 3, kDial);
  c.fillRect(x - 1, y + 11, 10, 2, color);
  c.drawLine(x + 8, y + 5, x + 10, y + 5, color);
  c.drawLine(x + 10, y + 5, x + 10, y + 9, color);
  c.drawLine(x + 11, y + 9, x + 11, y + 2, color);
  c.drawLine(x + 11, y + 2, x + 9, y, color);
}

void gauge(Canvas& c, int cx, int top, const Reading& r, uint32_t since, bool withPump) {
  constexpr int radius = 52;
  const int cy = top + radius;
  // Bezel and dial: a wide rounded window, as on an instrument cluster.
  c.fillSmoothRoundRect(cx - 56, top - 6, 112, 76, 14, kBezel);
  c.fillSmoothRoundRect(cx - 54, top - 4, 108, 72, 12, kDial);

  arc(c, cx, cy, radius, 2, -kSweep, kSweep, kDim);
  arc(c, cx, cy, radius, 5, -kSweep, -kSweep + 2 * kSweep * kLow / 100, kBad);
  for (int i = 0; i <= 8; i++) {
    float x0, y0, x1, y1;
    const float angle = -kSweep + i * kSweep / 4;
    polar(cx, cy, radius - 1, angle, x0, y0);
    polar(cx, cy, radius - (i % 4 == 0 ? 11 : i % 2 == 0 ? 8 : 5), angle, x1, y1);
    c.drawWideLine(x0, y0, x1, y1, i % 4 == 0 ? 1.4f : 0.7f, i == 0 ? kBad : kTick);
  }
  float x, y;
  polar(cx, cy, radius - 20, -kSweep, x, y);
  text(c, fontMedium, kBad, Datum::middle_center, lroundf(x), lroundf(y), "E");
  polar(cx, cy, radius - 20, kSweep, x, y);
  text(c, fontMedium, kTick, Datum::middle_center, lroundf(x), lroundf(y), "F");
  if (withPump) pump(c, cx - 5, top + 15, r.left < kLow ? kWarn : kDim);

  const float angle = -kSweep + 2 * kSweep * sweepValue(r.left, since) / 100;
  float tx, ty, bx, by;
  polar(cx, cy, radius - 5, angle, tx, ty);
  polar(cx, cy, -7, angle, bx, by);
  c.drawWedgeLine(bx, by, tx, ty, 2.6f, 0.8f, kNeedle);
  c.fillSmoothCircle(cx, cy, 6, kBezel);
  c.fillSmoothCircle(cx, cy, 3, kDash);

  text(c, r.left >= 99.5f ? fontSmall : fontMedium, r.left < kLow ? kBad : kTick, Datum::middle_left, cx - 48, cy + 8, r.percent);
  text(c, fontSmall, kDim, Datum::middle_right, cx + 49, cy + 8, withPump ? "5h" : "7d");
}

}  // namespace

void drawFuel(Canvas& c, const Status& s, const Account& a, const View& v) {
  const bool tall = c.height() > c.width();
  const Reading session = read(a, 0, s, v), week = read(a, 1, s, v);
  c.fillScreen(kDash);
  header(c, s, v, a.name, a.plan, a.asOf, kTick, kDim, kNeedle);

  const int x1 = tall ? c.width() / 2 : 60, y1 = tall ? 34 : 35;
  const int x2 = tall ? x1 : 180, y2 = tall ? 142 : 35;
  gauge(c, x1, y1, session, v.since, true);
  text(c, fontMedium, kTick, Datum::middle_center, x1, y1 + 81, session.countdown);
  if (!week.present) return;
  gauge(c, x2, y2, week, v.since, false);
  text(c, fontMedium, kTick, Datum::middle_center, x2, y2 + 81, week.countdown);
}
