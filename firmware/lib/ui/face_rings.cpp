// Rings: the session as a ring, the week as a bar.
#include <stdio.h>

#include "draw.h"

void drawRings(Canvas& c, const Status& s, const Account& a, const View& v) {
  const bool tall = c.height() > c.width();
  const Reading session = read(a, 0, s, v), week = read(a, 1, s, v);
  header(c, s, v, a.name, a.plan, a.asOf);

  const int cx = tall ? c.width() / 2 : 58, cy = 78;
  arc(c, cx, cy, 48, 9, 0, 360, kTrack);
  arc(c, cx, cy, 48, 9, 0, session.left * 3.6f, levelColor(session.left));
  text(c, session.left >= 99.5f ? fontFull : fontHuge, kText, Datum::middle_center, cx, cy - 5, session.number);
  text(c, fontSmall, kMuted, Datum::middle_center, cx, cy + 22, "% left");

  const int x = tall ? kMargin : 122, w = c.width() - kMargin - x, y = tall ? 136 : 29;
  char line[32];
  snprintf(line, sizeof(line), "%s %s", session.label, session.lead);
  text(c, fontSmall, kMuted, Datum::top_left, x, y, line);
  const bool digits = session.resets[0];
  text(c, digits ? fontLarge : fontMedium, kText, Datum::top_left, x, y + 14, session.countdown);
  if (!week.present) return;

  const int wy = tall ? 192 : 87;
  snprintf(line, sizeof(line), "%s left", week.label);
  text(c, fontSmall, kMuted, Datum::middle_left, x, wy, line);
  text(c, fontMedium, kText, Datum::middle_right, x + w, wy, week.percent);
  limitBar(c, x, wy + 12, w, a.limits[1], v.now);
  snprintf(line, sizeof(line), "resets %s", week.resets);
  const char* reset = textWidth(c, fontSmall, line) > w ? week.resets : line;
  text(c, fontSmall, kMuted, Datum::middle_left, x, wy + 32, week.resets[0] ? reset : "has reset");
}
