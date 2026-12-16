// Chooses what to draw, and draws the pages that every face shares.
#include "ui.h"

#include <math.h>
#include <stdio.h>

#include "draw.h"

namespace {

struct Face {
  const char* name;
  DrawFace draw;
  uint32_t frameTime;  // milliseconds, 1000 for a still face
  uint32_t intro;      // milliseconds of animation when the face appears
};

constexpr Face kFaces[] = {
    {"Rings", drawRings, 1000, 0},       {"Fuel", drawFuel, 1000, 1700},
    {"Liquid", drawLiquid, 60, 0},       {"LCD", drawLcd, 500, 0},
    {"Battery", drawBattery, 500, 0},    {"Terminal", drawTerminal, 500, 0},
    {"Buddy", drawBuddy, 80, 0},         {"Horizon", drawHorizon, 1000, 1200},
};
constexpr int kFaceCount = sizeof(kFaces) / sizeof(kFaces[0]);

const Face& faceOf(const View& v) { return kFaces[v.face >= 0 && v.face < kFaceCount ? v.face : 0]; }

void drawNoReading(Canvas& c, const Status& s, const Account& a, const View& v) {
  c.fillScreen(kBackground);
  header(c, s, v, a.name, a.plan, 0);
  text(c, fontMedium, kText, Datum::middle_center, c.width() / 2, c.height() / 2, "No reading yet");
  text(c, fontSmall, kMuted, Datum::middle_center, c.width() / 2, c.height() / 2 + 22, "Try: limitd status");
}

// Shown only when an account has more limits than a face can hold.
void drawAllLimits(Canvas& c, const Status& s, const Account& a, const View& v) {
  c.fillScreen(kBackground);
  header(c, s, v, a.name, "% left", a.asOf);
  const bool narrow = c.width() < kLongSide;
  const int step = (c.height() - 35) / a.limitCount;
  for (int i = 0; i < a.limitCount; i++) {
    const Reading r = read(a, i, s, v);
    const int y = 34 + i * step, right = c.width() - kMargin;
    text(c, fontSmall, kText, Datum::middle_left, kMargin, y, r.label);
    text(c, fontSmall, kText, Datum::middle_right, right, y, r.percent);
    limitBar(c, kMargin, y + 9, c.width() - 2 * kMargin, a.limits[i], v.now);
    if (narrow) {
      text(c, fontSmall, kMuted, Datum::middle_left, kMargin, y + 27, r.resets);
    } else {
      text(c, fontSmall, kMuted, Datum::middle_right, right - 38, y, r.resets);
    }
  }
}

void drawCredits(Canvas& c, const Status& s, const View& v) {
  c.fillScreen(kBackground);
  header(c, s, v, "Credit", "", 0);
  const bool narrow = c.width() < kLongSide;
  const int step = narrow ? 64 : s.creditCount < 3 ? 46 : 34;
  for (int i = 0; i < s.creditCount; i++) {
    const Credit& credit = s.credits[i];
    const int y = (s.creditCount == 1 ? c.height() / 2 - 10 : 40) + i * step;
    char value[32];
    const bool known = credit.total > 0;
    const float left = known ? fmaxf(0, credit.total - credit.used) : 0;
    snprintf(value, sizeof(value), known ? "$%.2f left" : "$%.2f spent", known ? left : credit.used);
    text(c, fontMedium, kText, Datum::middle_left, kMargin, y, credit.name);
    const int valueY = narrow ? y + 18 : y;
    text(c, fontMedium, narrow ? kMuted : kText, narrow ? Datum::middle_left : Datum::middle_right,
         narrow ? kMargin : c.width() - kMargin, valueY, value);
    if (known) {
      const float fraction = fminf(1, left / credit.total);
      bar(c, kMargin, valueY + 12, c.width() - 2 * kMargin, 8, fraction, levelColor(fraction * 100));
    }
  }
}

void drawToast(Canvas& c, const char* message) {
  char value[32];
  snprintf(value, sizeof(value), "%s", message);
  const lgfx::IFont& font = fitText(c, value, c.width() - 28);
  const int w = textWidth(c, font, value) + 24, x = (c.width() - w) / 2, y = c.height() - 32;
  c.fillSmoothRoundRect(x, y, w, 24, 12, kText);
  text(c, font, kBackground, Datum::middle_center, c.width() / 2, y + 12, value);
}

}  // namespace

void uiBegin() { loadFonts(); }
int uiFaceCount() { return kFaceCount; }
const char* uiFaceName(int face) { return kFaces[face].name; }

uint32_t uiFrameTime(const View& v) {
  const Face& face = faceOf(v);
  return v.since < face.intro ? 40 : face.frameTime;
}

int uiPageCount(const Status& s, int account) {
  if (account >= s.accountCount) return s.creditCount > 0 ? 1 : 0;
  return 1 + (s.accounts[account].limitCount > 2) + (s.creditCount > 0);
}

void uiDraw(Canvas& c, const Status& s, const View& v) {
  c.fillScreen(kBackground);
  int page = v.page;
  if (v.account < s.accountCount) {
    const Account& a = s.accounts[v.account];
    if (page-- == 0) {
      (a.limitCount ? faceOf(v).draw : drawNoReading)(c, s, a, v);
    } else if (a.limitCount > 2 && page-- == 0) {
      drawAllLimits(c, s, a, v);
    }
  }
  if (page == 0 && s.creditCount > 0) drawCredits(c, s, v);
  if (v.toast) drawToast(c, v.toast);
}

void uiDrawWaiting(Canvas& c, const View& v) {
  c.fillScreen(kBackground);
  const int x = c.width() / 2, top = c.height() / 2 - 40;
  text(c, fontMedium, kAccent, Datum::middle_center, x, top, "Claude Status");
  text(c, fontMedium, kText, Datum::middle_center, x, top + 30, "Waiting");
  text(c, fontSmall, kMuted, Datum::middle_center, x, top + 50, "Run limitd");
  text(c, fontSmall, kMuted, Datum::middle_center, x, top + 78, v.host);
  text(c, fontSmall, kMuted, Datum::middle_center, x, top + 94, v.network);
}
