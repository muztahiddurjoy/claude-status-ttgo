#include "draw.h"

#include <math.h>
#include <stdio.h>
#include <string.h>

#include "fonts.h"

constexpr int kOldAfter = 20 * 60;  // age at which a reading is called old

// Declared before the fonts, which still use it when they are destroyed.
static lgfx::PointerWrapper hugeData, fullData, largeData, mediumData, smallData;
lgfx::VLWfont fontHuge, fontFull, fontLarge, fontMedium, fontSmall;

void loadFonts() {
  const auto load = [](lgfx::VLWfont& font, lgfx::PointerWrapper& data, const uint8_t* bytes, uint32_t size) {
    data.set(bytes, size);
    font.loadFont(&data);
  };
  load(fontHuge, hugeData, kFontHuge, sizeof(kFontHuge));
  load(fontFull, fullData, kFontFull, sizeof(kFontFull));
  load(fontLarge, largeData, kFontLarge, sizeof(kFontLarge));
  load(fontMedium, mediumData, kFontMedium, sizeof(kFontMedium));
  load(fontSmall, smallData, kFontSmall, sizeof(kFontSmall));
}

// The number is always written too, so colour is never the only cue.
uint32_t levelColor(float left) { return left < kLow ? kBad : left < kMedium ? kWarn : kGood; }

uint32_t blend(uint32_t from, uint32_t to, float amount) {
  const auto mix = [&](int shift) {
    const int f = from >> shift & 255, t = to >> shift & 255;
    return uint8_t(f + (t - f) * amount + 0.5f);
  };
  return rgb(mix(16), mix(8), mix(0));
}

void text(Canvas& c, const lgfx::IFont& font, uint32_t color, Datum datum, int x, int y, const char* value) {
  c.setFont(&font);
  c.setTextSize(1);
  c.setTextColor(color);
  c.setTextDatum(datum);
  c.drawString(value, x, y);
}

int textWidth(Canvas& c, const lgfx::IFont& font, const char* value) {
  c.setFont(&font);
  c.setTextSize(1);
  return c.textWidth(value);
}

const lgfx::IFont& fitText(Canvas& c, char* value, int room) {
  const lgfx::IFont& font = textWidth(c, fontMedium, value) > room ? fontSmall : fontMedium;
  while (value[0] && textWidth(c, font, value) > room) value[strlen(value) - 1] = 0;
  return font;
}

// Drawn pixel by pixel, because the library's arcs have hard edges.
void arc(Canvas& c, float cx, float cy, float radius, float width, float from, float to, uint32_t color) {
  if (to <= from) return;
  constexpr float kRad = float(M_PI) / 180;
  const float half = width / 2, middle = radius - half, sweep = to - from;
  const float ax = middle * sinf(from * kRad), ay = -middle * cosf(from * kRad);
  const float bx = middle * sinf(to * kRad), by = -middle * cosf(to * kRad);
  const int reach = int(ceilf(radius)) + 1;
  for (int y = int(cy) - reach; y <= int(cy) + reach; y++) {
    for (int x = int(cx) - reach; x <= int(cx) + reach; x++) {
      const float dx = x - cx, dy = y - cy;
      const float distance = sqrtf(dx * dx + dy * dy);
      float edge = fabsf(distance - middle) - half;
      if (edge >= 0.5f) continue;
      if (sweep < 360) {
        float angle = atan2f(dx, -dy) / kRad - from;
        while (angle < 0) angle += 360;
        while (angle >= 360) angle -= 360;
        if (angle > sweep) edge = fminf(hypotf(dx - ax, dy - ay), hypotf(dx - bx, dy - by)) - half;
      }
      const float cover = fminf(1, 0.5f - edge);
      if (cover <= 0) continue;
      c.drawPixel(x, y, cover >= 1 ? color : blend(c.readPixelRGB(x, y).RGB888(), color, cover));
    }
  }
}

void bar(Canvas& c, int x, int y, int w, int h, float fraction, uint32_t color) {
  c.fillSmoothRoundRect(x, y, w, h, h / 2, kTrack);
  const int filled = int(lroundf(w * fraction));
  if (filled > 0) c.fillSmoothRoundRect(x, y, filled < h ? h : filled, h, h / 2, color);
}

void limitBar(Canvas& c, int x, int y, int w, const Limit& limit, int64_t now) {
  const float left = percentLeft(limit, now);
  bar(c, x, y, w, 8, left / 100, levelColor(left));
  const float elapsed = windowElapsed(limit, now);
  if (elapsed >= 0) {
    const int notch = x + int(lroundf((w - 1) * (1 - elapsed)));
    c.fillRect(notch - 2, y - 2, 5, 12, kBackground);
    c.fillRect(notch - 1, y - 2, 3, 12, kText);
  }
}

Reading read(const Account& account, int index, const Status& s, const View& v) {
  Reading r{};
  r.label = r.lead = "";
  if (index >= account.limitCount) return r;
  const Limit& l = account.limits[index];
  r.present = true;
  r.label = l.label;
  r.left = percentLeft(l, v.now);
  snprintf(r.number, sizeof(r.number), "%d", int(lroundf(r.left)));
  snprintf(r.percent, sizeof(r.percent), "%s%%", r.number);
  if (!l.resets) {
    r.lead = "resets in";
    snprintf(r.countdown, sizeof(r.countdown), "--");
  } else if (v.now >= l.resets) {
    r.lead = "has";
    snprintf(r.countdown, sizeof(r.countdown), "reset");
  } else {
    r.lead = "resets in";
    formatDuration(l.resets - v.now, r.countdown, sizeof(r.countdown));
    formatClock(l.resets, s.tz, l.window > 86400, r.resets, sizeof(r.resets));
  }
  return r;
}

void header(Canvas& c, const Status& s, const View& v, const char* title, const char* tag, int64_t asOf,
            uint32_t strong, uint32_t soft, uint32_t accent, uint32_t warning) {
  const bool narrow = c.width() < kLongSide;
  char right[28], part[16];
  uint32_t color = soft;
  if (v.silence > kOfflineAfter) {
    formatDuration(v.silence, part, sizeof(part));
    snprintf(right, sizeof(right), narrow ? "offline" : "offline %s", part);
    color = warning;
  } else if (asOf && v.now - asOf > kOldAfter) {
    formatDuration(v.now - asOf, part, sizeof(part));
    snprintf(right, sizeof(right), narrow ? "old data" : "old data %s", part);
    color = warning;
  } else {
    formatClock(v.now, s.tz, false, part, sizeof(part));
    snprintf(right, sizeof(right), "%s%s", narrow ? "" : v.overUsb ? "USB  " : "Wi-Fi  ", part);
  }
  text(c, fontSmall, color, Datum::middle_right, c.width() - kMargin, 13, right);

  const int room = c.width() - 2 * kMargin - textWidth(c, fontSmall, right) - 6;
  char name[24];
  snprintf(name, sizeof(name), "%s", title);
  const lgfx::IFont& font = fitText(c, name, room);
  text(c, font, strong, Datum::middle_left, kMargin, 13, name);
  const int after = textWidth(c, font, name) + 7;
  if (tag[0] && after + textWidth(c, fontSmall, tag) <= room) {
    text(c, fontSmall, accent, Datum::middle_left, kMargin + after, 13, tag);
  }
}
