// Claude Status: receives usage limits from limitd over USB or Wi-Fi and shows them.
#include <Arduino.h>
#include <ArduinoJson.h>
#include <ESPmDNS.h>
#include <Preferences.h>
#include <WebServer.h>
#include <WiFi.h>

#include "display.h"
#include "status.h"
#include "ui.h"

namespace {

constexpr char kFirmware[] = "0.3.0";
constexpr size_t kMaxMessage = 4096;
constexpr int kLeftButton = 0;    // press: next account, hold: more about this one
constexpr int kRightButton = 35;  // press: rotate, hold: brightness
constexpr uint32_t kHoldMs = 600;
constexpr uint32_t kToastMs = 1200;
constexpr uint8_t kBrightness[] = {255, 120, 40, 8};
constexpr uint32_t kWifiRetryMs = 30000;

Display display;
LGFX_Sprite canvas(&display);
Preferences settings;
WebServer server(80);

Status status{};
bool haveStatus = false;
bool lastOverUsb = false;
uint32_t receivedAt = 0;  // millis() of the last message
int account = 0;                    // position in status.accounts
char chosen[sizeof(Account::name)];  // its name, because the position can change
int page = 0;
bool redraw = true;

int face = 0;
int rotation = 1;  // quarter turns, 1 is landscape with the USB port on the right
uint8_t brightness = 255;
uint32_t shownAt = 0;  // when the current face, account or page appeared
uint32_t drawMs = 0;   // how long the last frame took
char toast[48] = "";
uint32_t toastAt = 0;

char host[32];
String ssid, password, token;
bool serverRunning = false;

// Stores a message from the daemon. Returns a reason when it is not usable.
const char* receive(const char* json, size_t length, bool overUsb) {
  if (const char* error = parseStatus(json, length, status)) return error;
  haveStatus = true;
  lastOverUsb = overUsb;
  receivedAt = millis();
  account = findAccount(status, chosen, account);
  if (page >= uiPageCount(status, account)) page = 0;
  redraw = true;
  return nullptr;
}

// ---- Settings ----

void showToast(const char* message) {
  snprintf(toast, sizeof(toast), "%s", message);
  toastAt = millis();
  redraw = true;
}

void setFace(int value) {
  face = value;
  shownAt = millis();
  settings.putUChar("face", face);
  showToast(uiFaceName(face));
}

bool applyRotation() {
  display.setRotation(rotation);
  canvas.deleteSprite();
  redraw = true;
  return canvas.createSprite(display.width(), display.height()) != nullptr;
}

void setRotation(int value) {
  rotation = value;
  settings.putUChar("rotation", rotation);
  applyRotation();
}

void setBrightness(uint8_t value) {
  brightness = value;
  display.setBrightness(brightness);
  settings.putUChar("level", brightness);
}

// Everything the daemon may want to show about this board.
String describe() {
  JsonDocument reply;
  reply["ok"] = true;
  reply["hello"] = "claude-status";
  reply["fw"] = kFirmware;
  reply["host"] = host;
  if (WiFi.status() == WL_CONNECTED) {
    reply["ip"] = WiFi.localIP().toString();
    reply["rssi"] = WiFi.RSSI();
  }
  reply["face"] = face;
  JsonArray faces = reply["faces"].to<JsonArray>();
  for (int i = 0; i < uiFaceCount(); i++) faces.add(uiFaceName(i));
  reply["rotation"] = rotation;
  reply["brightness"] = brightness;
  reply["draw_ms"] = drawMs;
  reply["heap"] = ESP.getFreeHeap();
  String out;
  serializeJson(reply, out);
  return out;
}

// Changes the fields that are present. Returns a reason when one is not valid.
const char* applySettings(JsonDocument& message) {
  const int newFace = message["face"] | face;
  const int newRotation = message["rotation"] | rotation;
  const int newBrightness = message["brightness"] | int(brightness);
  if (newFace < 0 || newFace >= uiFaceCount()) return "unknown face";
  if (newRotation < 0 || newRotation > 3) return "rotation must be 0 to 3";
  if (newBrightness < 1 || newBrightness > 255) return "brightness must be 1 to 255";
  if (newFace != face) setFace(newFace);
  if (newRotation != rotation) setRotation(newRotation);
  if (newBrightness != brightness) setBrightness(newBrightness);
  return nullptr;
}

// ---- Wi-Fi ----

void connectWifi() {
  if (ssid.isEmpty()) return;
  WiFi.begin(ssid.c_str(), password.c_str());
}

bool authorized() {
  const String given = server.header("Authorization");
  const String wanted = "Bearer " + token;
  if (token.isEmpty() || given.length() != wanted.length()) return false;
  uint8_t difference = 0;  // compare every byte, so timing reveals nothing
  for (size_t i = 0; i < wanted.length(); i++) difference |= given[i] ^ wanted[i];
  return difference == 0;
}

// Checks the token and size, then replies with the result of `handle`.
template <typename Handler>
void respond(Handler handle) {
  if (!authorized()) return server.send(401, "text/plain", "wrong token, run limitd pair");
  const String body = server.arg("plain");
  if (body.length() > kMaxMessage) return server.send(413, "text/plain", "too large");
  if (const char* error = handle(body)) return server.send(400, "text/plain", error);
  server.send(200, "application/json", describe());
}

void handleStatus() {
  respond([](const String& body) { return receive(body.c_str(), body.length(), false); });
}

void handleSettings() {
  respond([](const String& body) -> const char* {
    JsonDocument message;
    if (deserializeJson(message, body)) return "invalid JSON";
    return applySettings(message);
  });
}

void beginWifi() {
  WiFi.mode(WIFI_STA);
  WiFi.setHostname(host);
  WiFi.setAutoReconnect(true);
  static const char* headers[] = {"Authorization"};
  server.collectHeaders(headers, 1);
  server.on("/api/status", HTTP_POST, handleStatus);
  server.on("/api/settings", HTTP_POST, handleSettings);
  connectWifi();
}

void loopWifi() {
  if (ssid.isEmpty()) return;
  static uint32_t lastTry = 0;
  static bool wasConnected = false;
  const bool connected = WiFi.status() == WL_CONNECTED;
  if (connected != wasConnected) {
    wasConnected = connected;
    redraw = true;
    lastTry = millis();
    if (connected) {
      MDNS.end();  // announce again, the address may have changed
      if (MDNS.begin(host)) MDNS.addService("http", "tcp", 80);
      if (!serverRunning) server.begin();
      serverRunning = true;
    }
  }
  if (connected) {
    server.handleClient();
  } else if (millis() - lastTry > kWifiRetryMs) {
    lastTry = millis();
    WiFi.disconnect();
    connectWifi();
  }
}

// ---- USB ----

void replyError(const char* reason) {
  JsonDocument reply;
  reply["error"] = reason;
  serializeJson(reply, Serial);
  Serial.println();
}

void pair(JsonDocument& message) {
  ssid = message["ssid"] | "";
  password = message["pass"] | "";
  token = message["token"] | "";
  settings.putString("ssid", ssid);
  settings.putString("pass", password);
  settings.putString("token", token);
  WiFi.disconnect();
  connectWifi();
  redraw = true;
}

void handleLine(const char* line, size_t length) {
  JsonDocument message;
  if (deserializeJson(message, line, length)) return replyError("invalid JSON");
  const char* command = message["cmd"];
  const char* error = nullptr;
  if (!command) {
    error = receive(line, length, true);
  } else if (!strcmp(command, "pair")) {
    pair(message);
  } else if (!strcmp(command, "set")) {
    error = applySettings(message);
  } else if (strcmp(command, "hello")) {
    error = "unknown command";
  }
  if (error) return replyError(error);
  Serial.println(describe());
}

void loopSerial() {
  static char line[kMaxMessage];
  static size_t length = 0;
  static bool overflow = false;
  while (Serial.available()) {
    const char c = Serial.read();
    if (c == '\n') {
      if (overflow) {
        replyError("message too long");
      } else if (length) {
        handleLine(line, length);
      }
      length = 0;
      overflow = false;
    } else if (length < sizeof(line)) {
      line[length++] = c;
    } else {
      overflow = true;
    }
  }
}

// ---- Buttons and screen ----

enum class Press { None, Short, Long };

// A short press is reported on release, a long one as soon as it is long enough.
Press readButton(int pin) {
  struct State { bool down; bool handled; uint32_t changed; };
  static State states[2];
  State& s = states[pin == kLeftButton ? 0 : 1];
  const bool down = digitalRead(pin) == LOW;  // both are active low
  const uint32_t held = millis() - s.changed;
  if (down != s.down) {
    if (held < 40) return Press::None;  // contact bounce
    s.down = down;
    s.changed = millis();
    if (down) {
      s.handled = false;
    } else if (!s.handled) {
      return Press::Short;
    }
  } else if (down && !s.handled && held >= kHoldMs) {
    s.handled = true;
    return Press::Long;
  }
  return Press::None;
}

void nextAccount() {
  page = 0;
  shownAt = millis();
  if (!haveStatus || status.accountCount < 2) return showToast("One account");
  account = (account + 1) % status.accountCount;
  snprintf(chosen, sizeof(chosen), "%s", status.accounts[account].name);
  settings.putString("account", chosen);
  char message[sizeof(toast)];
  snprintf(message, sizeof(message), "%d/%d %s", account + 1, status.accountCount, chosen);
  showToast(message);
}

void nextPage() {
  const int pages = haveStatus ? uiPageCount(status, account) : 0;
  if (pages < 2) return showToast("One page");
  page = (page + 1) % pages;
  shownAt = millis();
  char message[sizeof(toast)];
  snprintf(message, sizeof(message), "Page %d/%d", page + 1, pages);
  showToast(message);
}

void nextBrightness() {
  size_t i = 0;
  while (i < sizeof(kBrightness) && kBrightness[i] >= brightness) i++;
  setBrightness(kBrightness[i % sizeof(kBrightness)]);
  char message[24];
  snprintf(message, sizeof(message), "Light %d%%", (brightness * 100 + 127) / 255);
  showToast(message);
}

void loopButtons() {
  const Press left = readButton(kLeftButton), right = readButton(kRightButton);
  if (left == Press::Short) nextAccount();
  if (left == Press::Long) nextPage();
  if (right == Press::Short) setRotation((rotation + 1) % 4);
  if (right == Press::Long) nextBrightness();
}

void draw() {
  static uint32_t last = 0;
  const uint32_t now = millis();
  const bool toasting = toast[0] && now - toastAt < kToastMs;
  if (toast[0] && !toasting) {
    toast[0] = 0;
    redraw = true;
  }
  const int32_t silence = (now - receivedAt) / 1000;
  static char network[64];
  if (ssid.isEmpty()) {
    snprintf(network, sizeof(network), "Wi-Fi not set up");
  } else if (WiFi.status() == WL_CONNECTED) {
    snprintf(network, sizeof(network), "%s", WiFi.localIP().toString().c_str());
  } else {
    snprintf(network, sizeof(network), "Joining Wi-Fi");
  }
  const View view{face, account, page, status.now + silence, silence, lastOverUsb, host, network,
                  now, now - shownAt, toasting ? toast : nullptr};
  if (!redraw && now - last < (haveStatus ? uiFrameTime(view) : 1000)) return;
  redraw = false;
  last = now;
  if (haveStatus) {
    uiDraw(canvas, status, view);
  } else {
    uiDrawWaiting(canvas, view);
  }
  canvas.pushSprite(0, 0);
  drawMs = millis() - now;
}

}  // namespace

void setup() {
  Serial.setRxBufferSize(kMaxMessage);
  Serial.begin(115200);
  pinMode(kLeftButton, INPUT_PULLUP);
  pinMode(kRightButton, INPUT);  // GPIO 35 has an external pull-up

  settings.begin("claude-status");
  ssid = settings.getString("ssid", "");
  password = settings.getString("pass", "");
  token = settings.getString("token", "");
  settings.getString("account", chosen, sizeof(chosen));
  face = settings.getUChar("face", 0) % uiFaceCount();
  rotation = settings.getUChar("rotation", 1) % 4;
  brightness = settings.getUChar("level", 255);
  if (brightness == 0) brightness = 255;

  uint8_t mac[6];
  esp_read_mac(mac, ESP_MAC_WIFI_STA);
  snprintf(host, sizeof(host), "claude-status-%02x%02x", mac[4], mac[5]);

  display.init();
  display.setBrightness(brightness);
  canvas.setColorDepth(16);
  if (!applyRotation()) {
    display.drawString("Out of memory", 10, 10);
    while (true) delay(1000);
  }
  uiBegin();
  beginWifi();
}

void loop() {
  loopSerial();
  loopWifi();
  loopButtons();
  draw();
  delay(2);
}
