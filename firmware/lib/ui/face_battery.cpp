// Battery: two cells. The top block blinks while there is something left to use.
#include <math.h>
#include <stdio.h>

#include "draw.h"

namespace {

void cell(Canvas& c, int x, int y, int w, int h, const Reading& r, int blocks, uint32_t ms) {
  const uint32_t color = levelColor(r.left);
  c.fillSmoothRoundRect(x, y, w, h, 8, kMuted);
  c.fillSmoothRoundRect(x + 2, y + 2, w - 4, h - 4, 6, kBackground);
  c.fillSmoothRoundRect(x + w + 2, y + h / 2 - h / 6, 5, h / 3, 2, kMuted);
  const int inner = w - 10, gap = 3;
  const int lit = r.left <= 0 ? 0 : int(ceilf(r.left * blocks / 100));
  for (int i = 0; i < blocks; i++) {
    const int from = i * (inner + gap) / blocks, to = (i + 1) * (inner + gap) / blocks - gap;
    const bool dim = i >= lit || (i == lit - 1 && r.left < kLow && ms / 500 % 2);
    c.fillRoundRect(x + 5 + from, y + 5, to - from, h - 10, 2, dim ? kTrack : color);
  }
}

}  // namespace

void drawBattery(Canvas& c, const Status& s, const Account& a, const View& v) {
  const bool tall = c.height() > c.width();
  const Reading session = read(a, 0, s, v), week = read(a, 1, s, v);
  header(c, s, v, a.name, a.plan, a.asOf);
  const int right = c.width() - kMargin, w = c.width() - 2 * kMargin - 8;
  const int blocks = tall ? 8 : 12;

  if (tall) {
    text(c, fontLarge, kText, Datum::top_left, kMargin, 30, session.percent);
    cell(c, kMargin, 60, w, 40, session, blocks, v.ms);
    text(c, fontSmall, kMuted, Datum::top_left, kMargin, 105, session.label);
    text(c, fontSmall, kText, Datum::top_right, right, 105, session.countdown);
    if (!week.present) return;
    text(c, fontLarge, kText, Datum::top_left, kMargin, 132, week.percent);
    cell(c, kMargin, 162, w, 40, week, blocks, v.ms);
    text(c, fontSmall, kMuted, Datum::top_left, kMargin, 207, week.label);
    text(c, fontSmall, kText, Datum::top_right, right, 207, week.countdown);
    return;
  }
  const int barWidth = 138;
  char line[32];
  for (int i = 0; i < 2; i++) {
    const Reading& r = i ? week : session;
    if (!r.present) return;
    const int y = 28 + i * 53;
    cell(c, kMargin, y, barWidth, 32, r, blocks, v.ms);
    text(c, fontLarge, kText, Datum::middle_right, right, y + 17, r.percent);
    snprintf(line, sizeof(line), "%s %s", r.label, r.lead);
    text(c, fontSmall, kMuted, Datum::top_left, kMargin, y + 35, line);
    text(c, fontSmall, kText, Datum::top_right, right, y + 35, r.countdown);
  }
}
