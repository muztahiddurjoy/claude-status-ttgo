#include "ui.h"

#include <math.h>
#include <stdio.h>

#include "fonts.h"

namespace {

constexpr uint32_t rgb(uint8_t r, uint8_t g, uint8_t b) { return lgfx::color888(r, g, b); }

constexpr uint32_t kBackground = rgb(18, 16, 14);
constexpr uint32_t kTrack = rgb(52, 47, 42);
constexpr uint32_t kText = rgb(245, 238, 228);
constexpr uint32_t kMuted = rgb(164, 153, 140);
constexpr uint32_t kAccent = rgb(222, 122, 88);
constexpr uint32_t kGood = rgb(112, 190, 142);
constexpr uint32_t kWarn = rgb(240, 180, 72);
constexpr uint32_t kBad = rgb(236, 88, 76);

constexpr int kMargin = 10;
constexpr int kOfflineAfter = 100;     // seconds without a message (one comes every 30 s)
constexpr int kOldAfter = 20 * 60;     // age at which a reading is called old

// Declared before the fonts, which still use it when they are destroyed.
lgfx::PointerWrapper hugeData, fullData, largeData, mediumData, smallData;
lgfx::VLWfont fontHuge, fontFull, fontLarge, fontMedium, fontSmall;

void loadFont(lgfx::VLWfont& font, lgfx::PointerWrapper& data, const uint8_t* bytes, uint32_t size) {
  data.set(bytes, size);
  font.loadFont(&data);
}

// The state is always written next to the colour, so colour is never the only cue.
uint32_t levelColor(float left) { return left < 15 ? kBad : left < 40 ? kWarn : kGood; }

void text(LGFX_Sprite& c, const lgfx::IFont& font, uint32_t color, lgfx::textdatum_t datum, int x,
          int y, const char* value) {
  c.setFont(&font);
  c.setTextColor(color);
  c.setTextDatum(datum);
  c.drawString(value, x, y);
}

int textWidth(LGFX_Sprite& c, const lgfx::IFont& font, const char* value) {
  c.setFont(&font);
  return c.textWidth(value);
}

void bar(LGFX_Sprite& c, int x, int y, int w, int h, float fraction, uint32_t color) {
  c.fillSmoothRoundRect(x, y, w, h, h / 2, kTrack);
  const int filled = int(lroundf(w * fraction));
  if (filled > 0) c.fillSmoothRoundRect(x, y, filled < h ? h : filled, h, h / 2, color);
}

// A bar of what is left. The notch shows where even use over the window would be.
void limitBar(LGFX_Sprite& c, int x, int y, int w, const Limit& limit, int64_t now) {
  const float left = percentLeft(limit, now);
  bar(c, x, y, w, 8, left / 100, levelColor(left));
  const float elapsed = windowElapsed(limit, now);
  if (elapsed >= 0) {
    const int notch = x + int(lroundf((w - 1) * (1 - elapsed)));
    c.fillRect(notch - 2, y - 2, 5, 12, kBackground);
    c.fillRect(notch - 1, y - 2, 3, 12, kText);
  }
}

uint32_t blend(uint32_t from, uint32_t to, float amount) {
  const auto mix = [&](int shift) {
    const int f = from >> shift & 255, t = to >> shift & 255;
    return uint8_t(f + (t - f) * amount + 0.5f);
  };
  return rgb(mix(16), mix(8), mix(0));
}

// How much of a pixel lies inside a shape whose edge is `distance` away.
float coverage(float distance) { return fminf(1, fmaxf(0, 0.5f - distance)); }

// A ring that starts at the top and shrinks as the limit is used. Drawn pixel by
// pixel, because the library's arcs have hard edges.
void ring(LGFX_Sprite& c, int cx, int cy, int radius, int width, float left) {
  const uint32_t color = levelColor(left);
  const float half = width / 2.0f, middle = radius - half;
  const float sweep = left / 100 * 2 * float(M_PI);
  const float endX = middle * sinf(sweep), endY = -middle * cosf(sweep);
  for (int y = -radius - 1; y <= radius + 1; y++) {
    for (int x = -radius - 1; x <= radius + 1; x++) {
      const float edge = fabsf(sqrtf(x * x + y * y) - middle) - half;
      const float track = coverage(edge);
      if (track <= 0) continue;
      float angle = atan2f(x, -y);  // clockwise from the top
      if (angle < 0) angle += 2 * float(M_PI);
      float filled = 0;
      if (left >= 100 || angle <= sweep) {
        filled = track;
      } else if (left > 0) {  // round ends
        const float start = hypotf(x, y + middle) - half, end = hypotf(x - endX, y - endY) - half;
        filled = fminf(track, coverage(fminf(start, end)));
      }
      c.drawPixel(cx + x, cy + y, blend(blend(kBackground, kTrack, track), color, filled));
    }
  }
}

// Name on the left; clock, or a warning about old data, on the right.
void header(LGFX_Sprite& c, const Status& s, const View& v, const char* title, const char* tag,
            int64_t asOf) {
  char right[24], age[12];
  uint32_t color = kMuted;
  if (v.silence > kOfflineAfter) {
    formatDuration(v.silence, age, sizeof(age));
    snprintf(right, sizeof(right), "offline %s", age);
    color = kWarn;
  } else if (asOf && v.now - asOf > kOldAfter) {
    formatDuration(v.now - asOf, age, sizeof(age));
    snprintf(right, sizeof(right), "old data %s", age);
    color = kWarn;
  } else {
    formatClock(v.now, s.tz, false, age, sizeof(age));
    snprintf(right, sizeof(right), "%s  %s", v.overUsb ? "USB" : "Wi-Fi", age);
  }
  text(c, fontSmall, color, textdatum_t::middle_right, kWidth - kMargin, 13, right);

  text(c, fontMedium, kText, textdatum_t::middle_left, kMargin, 13, title);
  const int after = kMargin + textWidth(c, fontMedium, title) + 7;
  const int room = kWidth - kMargin - textWidth(c, fontSmall, right) - 8;
  if (tag[0] && after + textWidth(c, fontSmall, tag) <= room) {
    text(c, fontSmall, kAccent, textdatum_t::middle_left, after, 13, tag);
  }
}

// "resets Fri 3:00am", or without the first word when that is wider than `room`.
void resetText(LGFX_Sprite& c, const Limit& l, const Status& s, int64_t now, int room, char* out,
               size_t size) {
  if (!l.resets) {
    snprintf(out, size, "no reset time");
  } else if (now >= l.resets) {
    snprintf(out, size, "has reset");
  } else {
    char clock[16];
    formatClock(l.resets, s.tz, l.window > 86400, clock, sizeof(clock));
    snprintf(out, size, "resets %s", clock);
    if (textWidth(c, fontSmall, out) > room) snprintf(out, size, "%s", clock);
  }
}

// Main page: the first limit as a ring, the second as a bar.
void drawAccount(LGFX_Sprite& c, const Status& s, const Account& a, const View& v) {
  header(c, s, v, a.name, a.plan, a.asOf);
  if (a.limitCount == 0) {
    text(c, fontMedium, kText, textdatum_t::middle_center, kWidth / 2, 66, "No reading yet");
    text(c, fontSmall, kMuted, textdatum_t::middle_center, kWidth / 2, 88, "Check: limitd status");
    return;
  }
  char value[24];
  const Limit& first = a.limits[0];
  const float left = percentLeft(first, v.now);
  constexpr int cx = 58, cy = 78;
  ring(c, cx, cy, 48, 9, left);
  snprintf(value, sizeof(value), "%d", int(lroundf(left)));
  text(c, value[2] ? fontFull : fontHuge, kText, textdatum_t::middle_center, cx, cy - 5, value);
  text(c, fontSmall, kMuted, textdatum_t::middle_center, cx, cy + 22, "% left");

  constexpr int x = 122, w = kWidth - kMargin - x;
  const bool running = first.resets && v.now < first.resets;
  snprintf(value, sizeof(value), running ? "%s resets in" : "%s", first.label);
  text(c, fontSmall, kMuted, textdatum_t::top_left, x, 29, value);
  if (running) {
    formatDuration(first.resets - v.now, value, sizeof(value));
    text(c, fontLarge, kText, textdatum_t::top_left, x, 43, value);
  } else {
    resetText(c, first, s, v.now, w, value, sizeof(value));
    text(c, fontMedium, kText, textdatum_t::top_left, x, 46, value);
  }

  if (a.limitCount < 2) return;
  const Limit& second = a.limits[1];
  const float secondLeft = percentLeft(second, v.now);
  snprintf(value, sizeof(value), "%s left", second.label);
  text(c, fontSmall, kMuted, textdatum_t::middle_left, x, 87, value);
  snprintf(value, sizeof(value), "%d%%", int(lroundf(secondLeft)));
  text(c, fontMedium, kText, textdatum_t::middle_right, kWidth - kMargin, 87, value);
  limitBar(c, x, 99, w, second, v.now);
  resetText(c, second, s, v.now, w, value, sizeof(value));
  text(c, fontSmall, kMuted, textdatum_t::middle_left, x, 119, value);
}

// Shown only when an account has more limits than the main page can hold.
void drawAllLimits(LGFX_Sprite& c, const Status& s, const Account& a, const View& v) {
  header(c, s, v, a.name, "% left", a.asOf);
  char value[24];
  const int step = 100 / a.limitCount;
  for (int i = 0; i < a.limitCount; i++) {
    const Limit& l = a.limits[i];
    const int y = 34 + i * step;
    text(c, fontSmall, kText, textdatum_t::middle_left, kMargin, y, l.label);
    resetText(c, l, s, v.now, 100, value, sizeof(value));
    text(c, fontSmall, kMuted, textdatum_t::middle_right, kWidth - kMargin - 38, y, value);
    snprintf(value, sizeof(value), "%d%%", int(lroundf(percentLeft(l, v.now))));
    text(c, fontSmall, kText, textdatum_t::middle_right, kWidth - kMargin, y, value);
    limitBar(c, kMargin, y + 9, kWidth - 2 * kMargin, l, v.now);
  }
}

void drawCredits(LGFX_Sprite& c, const Status& s, const View& v) {
  header(c, s, v, "API credit", "", 0);
  char value[32];
  const int step = s.creditCount < 3 ? 46 : 34;
  for (int i = 0; i < s.creditCount; i++) {
    const Credit& credit = s.credits[i];
    const int y = (s.creditCount == 1 ? 58 : 40) + i * step;
    text(c, fontMedium, kText, textdatum_t::middle_left, kMargin, y, credit.name);
    if (credit.total > 0) {
      const float left = fmaxf(0, credit.total - credit.used);
      snprintf(value, sizeof(value), "$%.2f left", left);
      const float fraction = fminf(1, left / credit.total);
      bar(c, kMargin, y + 12, kWidth - 2 * kMargin, 8, fraction, levelColor(fraction * 100));
    } else {
      snprintf(value, sizeof(value), "$%.2f spent", credit.used);
    }
    text(c, fontMedium, kText, textdatum_t::middle_right, kWidth - kMargin, y, value);
  }
}

void pageDots(LGFX_Sprite& c, int page, int count) {
  if (count < 2) return;
  for (int i = 0; i < count; i++) {
    c.fillSmoothCircle(kWidth / 2 + i * 9 - (count - 1) * 9 / 2, kHeight - 5, 2, i == page ? kText : kTrack);
  }
}

}  // namespace

void uiBegin() {
  loadFont(fontHuge, hugeData, kFontHuge, sizeof(kFontHuge));
  loadFont(fontFull, fullData, kFontFull, sizeof(kFontFull));
  loadFont(fontLarge, largeData, kFontLarge, sizeof(kFontLarge));
  loadFont(fontMedium, mediumData, kFontMedium, sizeof(kFontMedium));
  loadFont(fontSmall, smallData, kFontSmall, sizeof(kFontSmall));
}

int uiPageCount(const Status& s) {
  int pages = s.creditCount > 0 ? 1 : 0;
  for (int i = 0; i < s.accountCount; i++) pages += s.accounts[i].limitCount > 2 ? 2 : 1;
  return pages;
}

void uiDraw(LGFX_Sprite& c, const Status& s, const View& v) {
  c.fillScreen(kBackground);
  int page = v.page;
  for (int i = 0; i < s.accountCount && page >= 0; i++) {
    const Account& a = s.accounts[i];
    if (page-- == 0) drawAccount(c, s, a, v);
    if (a.limitCount > 2 && page-- == 0) drawAllLimits(c, s, a, v);
  }
  if (page == 0 && s.creditCount > 0) drawCredits(c, s, v);
  pageDots(c, v.page, uiPageCount(s));
}

void uiDrawWaiting(LGFX_Sprite& c, const View& v) {
  c.fillScreen(kBackground);
  text(c, fontMedium, kAccent, textdatum_t::middle_center, kWidth / 2, 28, "Claude Status");
  text(c, fontMedium, kText, textdatum_t::middle_center, kWidth / 2, 60, "Waiting for limitd");
  text(c, fontSmall, kMuted, textdatum_t::middle_center, kWidth / 2, 82, "New board? Run: limitd pair");
  text(c, fontSmall, kMuted, textdatum_t::middle_center, kWidth / 2, 107, v.host);
  text(c, fontSmall, kMuted, textdatum_t::middle_center, kWidth / 2, 122, v.network);
}
