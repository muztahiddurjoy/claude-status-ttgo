// Buddy: Sprout, a small creature whose mood follows the session limit.
#include <math.h>
#include <stdio.h>

#include "draw.h"

namespace {

enum class Mood { Happy, Worried, Tired, Asleep };

void sprout(Canvas& c, int cx, int ground, Mood mood, uint32_t ms) {
  constexpr uint32_t kDark = rgb(34, 28, 52), kCheek = rgb(240, 140, 160), kLeaf = rgb(122, 204, 112);
  const uint32_t body = mood == Mood::Happy     ? rgb(150, 132, 236)
                        : mood == Mood::Worried ? rgb(156, 142, 206)
                                                : rgb(128, 124, 156);
  const float t = ms / 1000.0f;
  // Breathing: a happy Sprout bounces, a tired one sags.
  const float speed = mood == Mood::Happy ? 5 : mood == Mood::Worried ? 3 : 1.6f;
  const int squash = lroundf(2 * sinf(t * speed));
  const int hop = mood == Mood::Happy ? lroundf(5 * fmaxf(0, sinf(t * speed))) : 0;
  const int sag = mood == Mood::Happy ? 0 : mood == Mood::Worried ? 3 : 9;
  const int h = 54 - sag + squash, w = 62 + sag - squash, y = ground - h - hop;

  c.fillEllipse(cx, ground + 3, w / 2 - hop, 4, rgb(8, 7, 14));
  c.fillSmoothRoundRect(cx - 19, ground - 7 - hop, 13, 9, 4, body);
  c.fillSmoothRoundRect(cx + 6, ground - 7 - hop, 13, 9, 4, body);
  // The leaf droops with the mood.
  const float lean = mood == Mood::Happy ? 4 * sinf(t * 3) : mood == Mood::Worried ? 8 : 13;
  const float drop = mood == Mood::Happy ? 0 : mood == Mood::Worried ? 4 : 9;
  c.drawWideLine(cx, y + 3, cx + lean * 0.4f, y - 8 + drop / 2, 1.5f, kLeaf);
  c.drawWedgeLine(cx + lean * 0.4f, y - 8 + drop / 2, cx + lean + 9, y - 13 + drop, 3.6f, 0.8f, kLeaf);
  c.drawWedgeLine(cx + lean * 0.4f, y - 8 + drop / 2, cx + lean - 9, y - 11 + drop, 3.0f, 0.8f, kLeaf);
  c.fillSmoothRoundRect(cx - w / 2, y, w, h - 3, 25, body);
  c.fillSmoothRoundRect(cx - 17, y + h / 2 + 4, 34, h / 2 - 10, 10, blend(body, kText, 0.25f));

  const int ey = y + 21;
  const bool closed = mood == Mood::Asleep || ms % 3400 < 140;
  for (int side = -1; side <= 1; side += 2) {
    const int ex = cx + side * 13;
    if (closed) {
      c.fillRect(ex - 5, ey, 10, 2, kDark);
    } else {
      c.fillSmoothCircle(ex, ey, 6, kDark);
      c.fillSmoothCircle(ex + 2, ey - 2, 2, kText);
      if (mood == Mood::Tired) c.fillRect(ex - 7, ey - 7, 15, 7, body);  // heavy eyelids
    }
    if (mood == Mood::Happy) c.fillEllipse(cx + side * 22, ey + 9, 4, 2, kCheek);
  }
  if (mood == Mood::Happy) {
    c.fillArc(cx, ey + 7, 7, 5, 20, 160, kDark);
  } else if (mood == Mood::Worried) {
    c.fillRect(cx - 4, ey + 11, 9, 2, kDark);
    c.fillSmoothCircle(cx + w / 2 - 6, y + 8 + int(ms / 90 % 12), 2, rgb(130, 200, 240));
  } else if (mood == Mood::Tired) {
    c.fillArc(cx, ey + 17, 7, 5, 200, 340, kDark);
  } else {
    for (int i = 0; i < 3; i++) {
      const float rise = fmodf(t * 8 + i * 11, 33);
      text(c, fontSmall, blend(kText, rgb(26, 23, 40), rise / 33), Datum::middle_center, cx + 30 + int(rise / 3), y - int(rise) + 8, "z");
    }
  }
}

}  // namespace

void drawBuddy(Canvas& c, const Status& s, const Account& a, const View& v) {
  constexpr uint32_t kRoom = rgb(26, 23, 40), kFloor = rgb(40, 35, 60), kSoft = rgb(170, 162, 200);
  const bool tall = c.height() > c.width();
  const Reading session = read(a, 0, s, v), week = read(a, 1, s, v);
  const int ground = tall ? 120 : 112, cx = tall ? c.width() / 2 : 62;
  c.fillScreen(kRoom);
  c.fillRect(0, ground - 4, c.width(), c.height() - ground + 4, kFloor);
  header(c, s, v, a.name, a.plan, a.asOf, kText, kSoft, rgb(176, 160, 250));

  const Mood mood = v.silence > kOfflineAfter ? Mood::Asleep
                    : session.left < kLow     ? Mood::Tired
                    : session.left < kMedium  ? Mood::Worried
                                              : Mood::Happy;
  sprout(c, cx, ground, mood, v.ms);

  const int x = tall ? kMargin : 132, right = c.width() - kMargin, y = tall ? 138 : 38;
  text(c, fontLarge, kText, Datum::middle_left, x, y + (tall ? 6 : 4), session.percent);
  text(c, fontSmall, kSoft, Datum::middle_left, x, y + (tall ? 28 : 24), session.lead);
  text(c, fontSmall, kText, Datum::middle_right, right, y + (tall ? 28 : 24), session.countdown);
  if (!week.present) return;
  const int wy = tall ? 192 : 82;
  text(c, fontSmall, kSoft, Datum::middle_left, x, wy, week.label);
  text(c, fontMedium, kText, Datum::middle_right, right, wy, week.percent);
  bar(c, x, wy + 11, right - x, 6, week.left / 100, levelColor(week.left));
  text(c, fontSmall, kSoft, Datum::middle_left, x, wy + 28, week.resets);
}
