#include "status.h"

#include <ArduinoJson.h>
#include <stdio.h>
#include <string.h>

namespace {

void copyText(char* out, size_t size, const char* text) {
  snprintf(out, size, "%s", text ? text : "");
}

}  // namespace

const char* parseStatus(const char* json, size_t length, Status& out) {
  JsonDocument doc;
  if (deserializeJson(doc, json, length)) return "invalid JSON";
  if (doc["v"] != 1) return "unsupported version";
  if (!doc["now"].is<int64_t>() || !doc["accounts"].is<JsonArray>()) return "missing fields";

  Status s{};
  s.now = doc["now"];
  s.tz = doc["tz"] | 0;
  for (JsonObject a : doc["accounts"].as<JsonArray>()) {
    if (s.accountCount == kMaxAccounts) break;
    Account& account = s.accounts[s.accountCount++];
    copyText(account.name, sizeof(account.name), a["name"]);
    copyText(account.plan, sizeof(account.plan), a["plan"]);
    account.asOf = a["as_of"] | int64_t{0};
    for (JsonObject l : a["limits"].as<JsonArray>()) {
      if (account.limitCount == kMaxLimits) break;
      Limit& limit = account.limits[account.limitCount++];
      copyText(limit.label, sizeof(limit.label), l["label"]);
      limit.used = l["used"] | 0.0f;
      limit.resets = l["resets"] | int64_t{0};
      limit.window = l["window"] | 0;
    }
  }
  for (JsonObject c : doc["credits"].as<JsonArray>()) {
    if (s.creditCount == kMaxCredits) break;
    Credit& credit = s.credits[s.creditCount++];
    copyText(credit.name, sizeof(credit.name), c["name"]);
    credit.used = c["used"] | 0.0f;
    credit.total = c["total"] | 0.0f;
  }
  out = s;
  return nullptr;
}

int findAccount(const Status& status, const char* name, int current) {
  const auto matches = [&](int i) { return i < status.accountCount && !strcmp(status.accounts[i].name, name); };
  if (matches(current)) return current;
  for (int i = 0; i < status.accountCount; i++) {
    if (matches(i)) return i;
  }
  return 0;
}

float percentLeft(const Limit& limit, int64_t now) {
  if (limit.resets && now >= limit.resets) return 100;
  const float left = 100 - limit.used;
  return left < 0 ? 0 : left > 100 ? 100 : left;
}

float windowElapsed(const Limit& limit, int64_t now) {
  if (!limit.resets || limit.window <= 0 || now >= limit.resets) return -1;
  const float left = float(limit.resets - now) / limit.window;
  return left > 1 ? 0 : 1 - left;
}

void formatDuration(int64_t seconds, char* out, size_t size) {
  const int minutes = seconds > 0 ? int(seconds / 60) : 0;
  const int hours = minutes / 60;
  if (hours >= 24) {
    snprintf(out, size, "%dd %dh", hours / 24, hours % 24);
  } else if (hours > 0) {
    snprintf(out, size, "%dh %dm", hours, minutes % 60);
  } else if (minutes > 0) {
    snprintf(out, size, "%dm", minutes);
  } else {
    snprintf(out, size, "<1m");
  }
}

void formatClock(int64_t time, int32_t tz, bool weekday, char* out, size_t size) {
  static const char* const kDays[] = {"Thu", "Fri", "Sat", "Sun", "Mon", "Tue", "Wed"};
  const int64_t local = time + tz;
  const int minutes = int(local % 86400 / 60);
  const int hour = minutes / 60;
  const int hour12 = hour % 12 ? hour % 12 : 12;
  snprintf(out, size, "%s%s%d:%02d%s", weekday ? kDays[local / 86400 % 7] : "",
           weekday ? " " : "", hour12, minutes % 60, hour < 12 ? "am" : "pm");
}
