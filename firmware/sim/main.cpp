// Renders the screens to PNG with the same code that runs on the board.
//   pio run -e sim -t exec                                  samples, into ../docs/screens
//   limitd status | .pio/build/sim/program my-limits.png [face [account]]
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <string>

#include "ui.h"

static void load(const char* json, size_t length, Status& status) {
  if (const char* error = parseStatus(json, length, status)) {
    fprintf(stderr, "%s\n", error);
    exit(1);
  }
}

static void save(LGFX_Sprite& canvas, const std::string& path) {
  size_t size = 0;
  void* png = canvas.createPng(&size, 0, 0, canvas.width(), canvas.height());
  FILE* file = png ? fopen(path.c_str(), "wb") : nullptr;
  if (!file || fwrite(png, 1, size, file) != size) {
    fprintf(stderr, "cannot write %s\n", path.c_str());
    exit(1);
  }
  fclose(file);
  free(png);
}

int main(int argc, char** argv) {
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
  LGFX_Sprite canvas;
  canvas.setColorDepth(16);
  uiBegin();
  View view{0, 0, 0, now, 4, true, "claude-status-ab12", "Wi-Fi not set up", 2300, 60000, nullptr};

  if (argc > 1) {
    static char input[8192];
    load(input, fread(input, 1, sizeof(input), stdin), status);
    canvas.createSprite(kLongSide, kShortSide);
    view.now = status.now;
    view.face = argc > 2 ? atoi(argv[2]) : 0;
    view.account = argc > 3 ? atoi(argv[3]) : 0;
    uiDraw(canvas, status, view);
    save(canvas, argv[1]);
    return 0;
  }

  load(json, strlen(json), status);
  for (const bool tall : {false, true}) {
    canvas.deleteSprite();
    if (!canvas.createSprite(tall ? kShortSide : kLongSide, tall ? kLongSide : kShortSide)) return 1;
    const std::string end = tall ? "-tall.png" : ".png", dir = "../docs/screens/";
    uiDrawWaiting(canvas, view);
    save(canvas, dir + "waiting" + end);
    for (view.face = 0; view.face < uiFaceCount(); view.face++) {
      std::string name = uiFaceName(view.face);
      for (char& ch : name) ch = tolower(ch);
      uiDraw(canvas, status, view);
      save(canvas, dir + name + end);
      // Nearly empty and offline, to check the warning states.
      const Status kept = status;
      status.accounts[0].limits[0].used = 93;
      uiDraw(canvas, status, view);
      save(canvas, dir + name + "-low" + end);
      status = kept;
      View off = view;
      off.silence = 7500;
      off.now += 3 * 3600;
      uiDraw(canvas, status, off);
      save(canvas, dir + name + "-offline" + end);
    }
    view.face = 0;
    view.account = 1;
    view.toast = "2/2 Work";
    uiDraw(canvas, status, view);
    save(canvas, dir + "account" + end);
    view.toast = "8/8 nineteen characte";  // the longest one
    uiDraw(canvas, status, view);
    save(canvas, dir + "account-low" + end);
    view.toast = nullptr;
    view.page = 1;
    uiDraw(canvas, status, view);
    save(canvas, dir + "all-limits" + end);
    view.account = 0;
    uiDraw(canvas, status, view);
    save(canvas, dir + "credits" + end);
    view.page = 0;
  }
  return 0;
}
