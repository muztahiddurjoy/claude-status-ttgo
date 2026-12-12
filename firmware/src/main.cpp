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

constexpr char kFirmware[] = "0.1.0";
constexpr size_t kMaxMessage = 4096;
constexpr int kButtonPage = 0;         // left button, next page
constexpr int kButtonBrightness = 35;  // right button, next brightness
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
int page = 0;
size_t brightness = 0;
bool redraw = true;

char host[32];
String ssid, password, token;
bool serverRunning = false;

// Stores a message from the daemon. Returns a reason when it is not usable.
const char* receive(const char* json, size_t length, bool overUsb) {
  if (const char* error = parseStatus(json, length, status)) return error;
  haveStatus = true;
  lastOverUsb = overUsb;
  receivedAt = millis();
  if (page >= uiPageCount(status)) page = 0;
  redraw = true;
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

void handleStatus() {
  if (!authorized()) return server.send(401, "text/plain", "wrong token, run limitd pair");
  const String body = server.arg("plain");
  if (body.length() > kMaxMessage) return server.send(413, "text/plain", "too large");
  if (const char* error = receive(body.c_str(), body.length(), false)) {
    return server.send(400, "text/plain", error);
  }
  server.send(200, "application/json", "{\"ok\":true}");
}

void beginWifi() {
  WiFi.mode(WIFI_STA);
  WiFi.setHostname(host);
  WiFi.setAutoReconnect(true);
  static const char* headers[] = {"Authorization"};
  server.collectHeaders(headers, 1);
  server.on("/api/status", HTTP_POST, handleStatus);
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
  Serial.println("{\"ok\":true}");
}

void hello() {
  JsonDocument reply;
  reply["hello"] = "claude-status";
  reply["fw"] = kFirmware;
  reply["host"] = host;
  if (WiFi.status() == WL_CONNECTED) reply["ip"] = WiFi.localIP().toString();
  serializeJson(reply, Serial);
  Serial.println();
}

void handleLine(const char* line, size_t length) {
  JsonDocument message;
  if (deserializeJson(message, line, length)) return replyError("invalid JSON");
  const char* command = message["cmd"];
  if (!command) {
    if (const char* error = receive(line, length, true)) return replyError(error);
    Serial.println("{\"ok\":true}");
  } else if (!strcmp(command, "hello")) {
    hello();
  } else if (!strcmp(command, "pair")) {
    pair(message);
  } else {
    replyError("unknown command");
  }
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

// True once per press. Both buttons are active low.
bool pressed(int pin) {
  struct State { bool down; uint32_t changed; };
  static State states[2];
  State& s = states[pin == kButtonPage ? 0 : 1];
  const bool down = digitalRead(pin) == LOW;
  if (down == s.down || millis() - s.changed < 40) return false;
  s.down = down;
  s.changed = millis();
  return down;
}

void loopButtons() {
  if (pressed(kButtonPage) && haveStatus) {
    const int pages = uiPageCount(status);
    page = pages ? (page + 1) % pages : 0;
    redraw = true;
  }
  if (pressed(kButtonBrightness)) {
    brightness = (brightness + 1) % sizeof(kBrightness);
    display.setBrightness(kBrightness[brightness]);
    settings.putUChar("bright", brightness);
  }
}

void draw() {
  static uint32_t last = 0;
  if (!redraw && millis() - last < 1000) return;
  redraw = false;
  last = millis();

  const int32_t silence = (millis() - receivedAt) / 1000;
  static char hostLine[40], network[64];
  snprintf(hostLine, sizeof(hostLine), "%s.local", host);
  if (ssid.isEmpty()) {
    snprintf(network, sizeof(network), "Wi-Fi not set up");
  } else if (WiFi.status() == WL_CONNECTED) {
    snprintf(network, sizeof(network), "%s", WiFi.localIP().toString().c_str());
  } else {
    snprintf(network, sizeof(network), "Connecting to %s", ssid.c_str());
  }
  const View view{page, status.now + silence, silence, lastOverUsb, hostLine, network};
  if (haveStatus) {
    uiDraw(canvas, status, view);
  } else {
    uiDrawWaiting(canvas, view);
  }
  canvas.pushSprite(0, 0);
}

}  // namespace

void setup() {
  Serial.setRxBufferSize(kMaxMessage);
  Serial.begin(115200);
  pinMode(kButtonPage, INPUT_PULLUP);
  pinMode(kButtonBrightness, INPUT);  // GPIO 35 has an external pull-up

  settings.begin("claude-status");
  ssid = settings.getString("ssid", "");
  password = settings.getString("pass", "");
  token = settings.getString("token", "");
  brightness = settings.getUChar("bright", 0) % sizeof(kBrightness);

  uint8_t mac[6];
  esp_read_mac(mac, ESP_MAC_WIFI_STA);
  snprintf(host, sizeof(host), "claude-status-%02x%02x", mac[4], mac[5]);

  display.init();
  display.setRotation(1);
  display.setBrightness(kBrightness[brightness]);
  canvas.setColorDepth(16);
  if (!canvas.createSprite(kWidth, kHeight)) {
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
