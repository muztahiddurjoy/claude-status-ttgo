// Draws the screens. Has no hardware access, so the simulator runs the same code.
// The canvas may be 240x135 or 135x240; every screen adapts to both.
#pragma once

#include <LovyanGFX.hpp>

#include "status.h"

constexpr int kLongSide = 240;
constexpr int kShortSide = 135;

// Everything the screens need besides the limits themselves.
struct View {
  int face;
  int account;          // position in Status::accounts
  int page;             // 0 is the face, then what uiPageCount counts
  int64_t now;          // Unix time now, counted on from Status::now
  int32_t silence;      // seconds since the last message
  bool overUsb;         // how that message arrived
  const char* host;     // network name of this board
  const char* network;  // Wi-Fi state, shown until data arrives
  uint32_t ms;          // running clock for animation
  uint32_t since;       // milliseconds since this face or page appeared
  const char* toast;    // short message at the bottom, or nullptr
};

void uiBegin();
int uiFaceCount();
const char* uiFaceName(int face);
uint32_t uiFrameTime(const View& view);  // milliseconds until the next redraw is useful
int uiPageCount(const Status& status, int account);  // the face, all limits, credit
void uiDraw(LGFX_Sprite& canvas, const Status& status, const View& view);
void uiDrawWaiting(LGFX_Sprite& canvas, const View& view);
