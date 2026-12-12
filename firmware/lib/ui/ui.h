// Draws the screens. Has no hardware access, so the simulator runs the same code.
#pragma once

#include <LovyanGFX.hpp>

#include "status.h"

constexpr int kWidth = 240;
constexpr int kHeight = 135;

// Everything the screens need besides the limits themselves.
struct View {
  int page;
  int64_t now;          // Unix time now, counted on from Status::now
  int32_t silence;      // seconds since the last message
  bool overUsb;         // how that message arrived
  const char* host;     // network name of this board
  const char* network;  // Wi-Fi state, shown until data arrives
};

void uiBegin();
int uiPageCount(const Status& status);
void uiDraw(LGFX_Sprite& canvas, const Status& status, const View& view);
void uiDrawWaiting(LGFX_Sprite& canvas, const View& view);
