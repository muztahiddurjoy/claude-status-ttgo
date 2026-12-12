// Horizon: the sun sets as the session is used up, and the stars come out.
#include <math.h>
#include <stdio.h>

#include "draw.h"

namespace {

struct Sky { float left; uint32_t top, bottom, sun; };
constexpr Sky kSkies[] = {
    {0, rgb(8, 10, 28), rgb(30, 26, 58), rgb(150, 60, 60)},
    {20, rgb(34, 24, 66), rgb(196, 78, 74), rgb(255, 110, 70)},
    {50, rgb(62, 70, 134), rgb(246, 150, 92), rgb(255, 196, 96)},
    {100, rgb(38, 110, 178), rgb(138, 196, 222), rgb(255, 238, 170)},
};

Sky skyAt(float left) {
  for (int i = 1; i < 4; i++) {
    if (left > kSkies[i].left) continue;
    const Sky &a = kSkies[i - 1], &b = kSkies[i];
    const float f = (left - a.left) / (b.left - a.left);
    return {left, blend(a.top, b.top, f), blend(a.bottom, b.bottom, f), blend(a.sun, b.sun, f)};
  }
  return kSkies[3];
}

}  // namespace

void drawHorizon(Canvas& c, const Status& s, const Account& a, const View& v) {
  constexpr uint32_t kWhite = rgb(255, 252, 244), kSoft = rgb(226, 222, 226);
  const bool tall = c.height() > c.width();
  const Reading session = read(a, 0, s, v), week = read(a, 1, s, v);
  const int w = c.width(), h = c.height(), horizon = tall ? 168 : 92;

  // The sun rises to its place when the face appears.
  const float ease = v.since < 1200 ? 1 - powf(1 - v.since / 1200.0f, 3) : 1;
  const float height = session.left * ease;
  const Sky sky = skyAt(height);
  for (int y = 0; y < horizon + 14; y++) c.drawFastHLine(0, y, w, blend(sky.top, sky.bottom, fminf(1, float(y) / horizon)));
  if (height < 35) {
    for (int i = 0; i < 26; i++) {
      c.drawPixel((i * i * 31 + i * 89 + 17) % w, 24 + (i * i * 13 + i * 47) % (horizon - 34), blend(sky.top, kWhite, (35 - height) / 35));
    }
  }
  const int sx = tall ? 100 : 186, high = tall ? 60 : 48;
  const int sy = lroundf(horizon + 12 - (horizon + 12 - high) * height / 100);
  c.fillSmoothCircle(sx, sy, 21, blend(sky.bottom, sky.sun, 0.35f));
  c.fillSmoothCircle(sx, sy, 16, sky.sun);

  const uint32_t far = blend(sky.bottom, rgb(22, 30, 48), 0.62f), near = rgb(18, 24, 36);
  for (int x = 0; x < w; x++) {
    const int y1 = lroundf(horizon - 7 - 6 * sinf(x * 0.031f + 1) - 3 * sinf(x * 0.083f));
    const int y2 = lroundf(horizon + 3 - 4 * sinf(x * 0.047f + 4));
    c.drawFastVLine(x, y1, h - y1, far);
    c.drawFastVLine(x, y2, h - y2, near);
  }

  header(c, s, v, a.name, a.plan, a.asOf, kWhite, kSoft, kWhite, rgb(255, 226, 120));
  text(c, session.left >= 99.5f ? fontFull : fontHuge, kWhite, Datum::middle_left, kMargin, tall ? 128 : 56, session.number);
  const int after = kMargin + textWidth(c, session.left >= 99.5f ? fontFull : fontHuge, session.number) + 4;
  text(c, fontMedium, kWhite, Datum::middle_left, after, tall ? 135 : 63, "%");

  if (tall) {
    text(c, fontSmall, kSoft, Datum::middle_left, kMargin, 184, session.lead);
    text(c, fontMedium, kWhite, Datum::middle_right, w - kMargin, 184, session.countdown);
    if (!week.present) return;
    text(c, fontSmall, kSoft, Datum::middle_left, kMargin, 205, week.label);
    text(c, fontMedium, kWhite, Datum::middle_right, w - kMargin, 205, week.percent);
    bar(c, kMargin, 218, w - 2 * kMargin, 6, week.left / 100, levelColor(week.left));
    return;
  }
  char line[32];
  snprintf(line, sizeof(line), "%s %s", session.resets[0] ? session.lead : "session has", session.countdown);
  text(c, fontSmall, kWhite, Datum::middle_left, kMargin, 108, line);
  if (!week.present) return;
  snprintf(line, sizeof(line), "%s %s", week.label, week.percent);
  text(c, fontSmall, kWhite, Datum::middle_right, w - kMargin, 108, line);
  bar(c, kMargin, 120, w - 2 * kMargin, 6, week.left / 100, levelColor(week.left));
}
