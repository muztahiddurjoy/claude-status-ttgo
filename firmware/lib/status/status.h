// What the board knows about usage limits, and how to read it from JSON.
// Plain C++ without Arduino, so it also runs in tests on a computer.
#pragma once

#include <stddef.h>
#include <stdint.h>

constexpr int kMaxAccounts = 8;
constexpr int kMaxLimits = 4;
constexpr int kMaxCredits = 3;

struct Limit {
  char label[16];
  float used;       // percent
  int64_t resets;   // Unix seconds, 0 when unknown
  int32_t window;   // length in seconds
};

struct Account {
  char name[20];
  char plan[12];
  int64_t asOf;     // 0 when the daemon has no reading yet
  int limitCount;
  Limit limits[kMaxLimits];
};

struct Credit {
  char name[20];
  float used;       // US dollars
  float total;      // 0 when unknown
};

struct Status {
  int64_t now;      // Unix time when the message was sent
  int32_t tz;       // seconds east of UTC
  int accountCount;
  Account accounts[kMaxAccounts];
  int creditCount;
  Credit credits[kMaxCredits];
};

// Reads a daemon message. On failure returns a short reason and leaves `out` unchanged.
const char* parseStatus(const char* json, size_t length, Status& out);

// Position of the account called `name`, or 0 when there is none. When several
// share the name, the one at `current` is preferred.
int findAccount(const Status& status, const char* name, int current);

// Percent left, 0 to 100. A window that has ended counts as full again.
float percentLeft(const Limit& limit, int64_t now);

// How much of the window has passed, 0 to 1, or -1 when unknown.
float windowElapsed(const Limit& limit, int64_t now);

// "5d 3h", "2h 43m", "12m" or "<1m".
void formatDuration(int64_t seconds, char* out, size_t size);

// "2:40am", with the weekday in front when `weekday` is set.
void formatClock(int64_t time, int32_t tz, bool weekday, char* out, size_t size);
