// Renders every screen to PNG with the same code that runs on the board.
//   pio run -e sim -t exec      (writes to ../docs/screens)
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "ui.h"

static void save(LGFX_Sprite& canvas, const char* name) {
  char path[128];
  snprintf(path, sizeof(path), "../docs/screens/%s.png", name);
  size_t size = 0;
  void* png = canvas.createPng(&size, 0, 0, kWidth, kHeight);
  FILE* file = png ? fopen(path, "wb") : nullptr;
  if (!file || fwrite(png, 1, size, file) != size) {
    fprintf(stderr, "cannot write %s\n", path);
    exit(1);
  }
  fclose(file);
  free(png);
  printf("%s\n", path);
}

int main() {
  constexpr int64_t now = 1797097350;  // Sat 12 Dec 2026, 11:42pm in Dhaka
  const char json[] = R"({"v":1,"now":1797097350,"tz":21600,"accounts":[
    {"name":"Personal","plan":"Pro","as_of":1797097340,"limits":[
      {"label":"Session","used":17,"resets":1797108000,"window":18000},
      {"label":"Week","used":26,"resets":1797541200,"window":604800}]},
    {"name":"Work","plan":"Max","as_of":1797097340,"limits":[
      {"label":"Session","used":71,"resets":1797099600,"window":18000},
      {"label":"Week","used":91,"resets":1797200000,"window":604800},
      {"label":"Opus week","used":48,"resets":1797200000,"window":604800}]}],
    "credits":[{"name":"Claude API","used":12.5,"total":50},{"name":"OpenRouter","used":88.2,"total":100}]})";

  static Status status{};
  if (const char* error = parseStatus(json, strlen(json), status)) {
    fprintf(stderr, "%s\n", error);
    return 1;
  }
  LGFX_Sprite canvas;
  canvas.setColorDepth(16);
  if (!canvas.createSprite(kWidth, kHeight)) return 1;
  uiBegin();

  View view{0, now, 4, true, "claude-status-ab12.local", "Wi-Fi not set up"};
  uiDrawWaiting(canvas, view);
  save(canvas, "waiting");
  const char* const names[] = {"account", "account-low", "all-limits", "credits"};
  for (view.page = 0; view.page < uiPageCount(status); view.page++) {
    uiDraw(canvas, status, view);
    save(canvas, names[view.page]);
  }
  view.page = 0;
  view.silence = 2 * 3600 + 300;
  view.now = now + 3 * 3600;  // past the session reset
  uiDraw(canvas, status, view);
  save(canvas, "offline");
  return 0;
}
