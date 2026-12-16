// Colours, fonts and shapes shared by the faces.
#pragma once

#include "ui.h"

using Canvas = LGFX_Sprite;
using Datum = lgfx::textdatum_t;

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
constexpr float kLow = 15;       // percent left that counts as nearly empty
constexpr float kMedium = 40;
constexpr int kOfflineAfter = 100;  // seconds without a message (one comes every 30 s)

extern lgfx::VLWfont fontHuge, fontFull, fontLarge, fontMedium, fontSmall;

void loadFonts();
uint32_t levelColor(float left);
uint32_t blend(uint32_t from, uint32_t to, float amount);
void text(Canvas& c, const lgfx::IFont& font, uint32_t color, Datum datum, int x, int y, const char* value);
int textWidth(Canvas& c, const lgfx::IFont& font, const char* value);
// Returns the medium or the small font, whichever fits. Shortens `value` if neither does.
const lgfx::IFont& fitText(Canvas& c, char* value, int room);

// Smooth arc with round ends. Angles are degrees clockwise from the top.
void arc(Canvas& c, float cx, float cy, float radius, float width, float from, float to, uint32_t color);
void bar(Canvas& c, int x, int y, int w, int h, float fraction, uint32_t color);
// A bar of what is left. The notch shows where even use over the window would be.
void limitBar(Canvas& c, int x, int y, int w, const Limit& limit, int64_t now);

// One limit, ready to print.
struct Reading {
  bool present;
  float left;         // percent
  char percent[8];    // "78%"
  char number[6];     // "78"
  const char* lead;   // "resets in", or "has" once the window has ended
  char countdown[16]; // "2h 51m", "reset" after "has", or "--" when unknown
  char resets[24];    // "2:40am" or "Fri 3:00am"
  const char* label;
};
Reading read(const Account& account, int index, const Status& s, const View& v);

// Name on the left; clock, or a warning about old data, on the right.
void header(Canvas& c, const Status& s, const View& v, const char* title, const char* tag, int64_t asOf,
            uint32_t strong = kText, uint32_t soft = kMuted, uint32_t accent = kAccent,
            uint32_t warning = kWarn);

// The faces. Each draws one account on the whole canvas.
using DrawFace = void (*)(Canvas&, const Status&, const Account&, const View&);
void drawRings(Canvas&, const Status&, const Account&, const View&);
void drawFuel(Canvas&, const Status&, const Account&, const View&);
void drawLiquid(Canvas&, const Status&, const Account&, const View&);
void drawLcd(Canvas&, const Status&, const Account&, const View&);
void drawBattery(Canvas&, const Status&, const Account&, const View&);
void drawTerminal(Canvas&, const Status&, const Account&, const View&);
void drawBuddy(Canvas&, const Status&, const Account&, const View&);
void drawHorizon(Canvas&, const Status&, const Account&, const View&);
