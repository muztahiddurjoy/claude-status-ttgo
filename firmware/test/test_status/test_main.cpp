#include <string.h>
#include <string>
#include <unity.h>

#include "status.h"

void setUp() {}
void tearDown() {}

namespace {

// Produced by `limitd status`, with credits added.
const char kMessage[] = R"({"v":1,"now":1797097350,"tz":21600,"accounts":[{"name":"Claude",
"plan":"Pro","as_of":1797097343,"limits":[{"label":"Session","used":17,"resets":1797108000,
"window":18000},{"label":"Week","used":26.5,"resets":1797541200,"window":604800}]}],
"credits":[{"name":"Claude API","used":12.5,"total":50}]})";

void testParse() {
  Status s{};
  TEST_ASSERT_NULL(parseStatus(kMessage, strlen(kMessage), s));
  TEST_ASSERT_EQUAL_INT64(1797097350, s.now);
  TEST_ASSERT_EQUAL(1, s.accountCount);
  TEST_ASSERT_EQUAL_STRING("Pro", s.accounts[0].plan);
  TEST_ASSERT_EQUAL(2, s.accounts[0].limitCount);
  TEST_ASSERT_EQUAL_FLOAT(26.5, s.accounts[0].limits[1].used);
  TEST_ASSERT_EQUAL_INT64(1797541200, s.accounts[0].limits[1].resets);
  TEST_ASSERT_EQUAL_FLOAT(50, s.credits[0].total);
}

void testParseRejectsBadInput() {
  Status s{};
  s.now = 7;
  for (const char* bad : {"", "{", "[]", R"({"v":2,"now":1,"accounts":[]})", R"({"v":1})"}) {
    TEST_ASSERT_NOT_NULL_MESSAGE(parseStatus(bad, strlen(bad), s), bad);
  }
  TEST_ASSERT_EQUAL_INT64(7, s.now);  // untouched
}

void testParseCapsSizes() {
  std::string json = R"({"v":1,"now":1,"accounts":[)";
  for (int i = 0; i < 12; i++) {
    json += i ? "," : "";
    json += R"({"name":"a name that is far too long for the screen","limits":[{},{},{},{},{},{}]})";
  }
  json += R"(],"credits":[{},{},{},{},{}]})";
  Status s{};
  TEST_ASSERT_NULL(parseStatus(json.c_str(), json.size(), s));
  TEST_ASSERT_EQUAL(8, kMaxAccounts);  // maxAccounts in limitd
  TEST_ASSERT_EQUAL(kMaxAccounts, s.accountCount);
  TEST_ASSERT_EQUAL(kMaxLimits, s.accounts[0].limitCount);
  TEST_ASSERT_EQUAL(kMaxCredits, s.creditCount);
  TEST_ASSERT_EQUAL(sizeof(s.accounts[0].name) - 1, strlen(s.accounts[0].name));
}

// The board keeps showing the same account when others appear, go or move.
void testFindAccount() {
  Status s{};
  s.accountCount = 4;
  const char* names[] = {"Claude", "Faisal", "Kidneymate", "Faisal"};
  for (int i = 0; i < 4; i++) strcpy(s.accounts[i].name, names[i]);
  TEST_ASSERT_EQUAL(2, findAccount(s, "Kidneymate", 0));
  TEST_ASSERT_EQUAL(1, findAccount(s, "Faisal", 0));
  TEST_ASSERT_EQUAL(3, findAccount(s, "Faisal", 3));  // of two with one name, the one on screen
  TEST_ASSERT_EQUAL(0, findAccount(s, "gone", 2));
  TEST_ASSERT_EQUAL(0, findAccount(s, "", 0));
  s.accountCount = 2;
  TEST_ASSERT_EQUAL(0, findAccount(s, "Kidneymate", 2));  // left over from the last message
  s.accountCount = 0;
  TEST_ASSERT_EQUAL(0, findAccount(s, "Claude", 0));
}

void testPercentLeft() {
  Limit l{"Session", 17, 1000, 500};
  TEST_ASSERT_EQUAL_FLOAT(83, percentLeft(l, 900));
  TEST_ASSERT_EQUAL_FLOAT(100, percentLeft(l, 1000));  // the window has ended
  l.used = 104;
  TEST_ASSERT_EQUAL_FLOAT(0, percentLeft(l, 900));
}

void testWindowElapsed() {
  Limit l{"Session", 17, 1000, 500};
  TEST_ASSERT_EQUAL_FLOAT(0.8, windowElapsed(l, 900));
  TEST_ASSERT_EQUAL_FLOAT(0, windowElapsed(l, 100));
  TEST_ASSERT_EQUAL_FLOAT(-1, windowElapsed(l, 1000));
  l.resets = 0;
  TEST_ASSERT_EQUAL_FLOAT(-1, windowElapsed(l, 900));
}

void testFormat() {
  char text[24];
  const struct { int64_t seconds; const char* want; } durations[] = {
      {-5, "<1m"}, {59, "<1m"}, {60, "1m"}, {9780, "2h 43m"}, {443850, "5d 3h"}};
  for (const auto& d : durations) {
    formatDuration(d.seconds, text, sizeof(text));
    TEST_ASSERT_EQUAL_STRING(d.want, text);
  }
  // `date` agrees: Sun Dec 13 02:40 and Fri Dec 18 03:00 in Asia/Dhaka.
  formatClock(1797108000, 21600, false, text, sizeof(text));
  TEST_ASSERT_EQUAL_STRING("2:40am", text);
  formatClock(1797541200, 21600, true, text, sizeof(text));
  TEST_ASSERT_EQUAL_STRING("Fri 3:00am", text);
  formatClock(43200, 0, false, text, sizeof(text));
  TEST_ASSERT_EQUAL_STRING("12:00pm", text);
}

}  // namespace

int main() {
  UNITY_BEGIN();
  RUN_TEST(testParse);
  RUN_TEST(testParseRejectsBadInput);
  RUN_TEST(testParseCapsSizes);
  RUN_TEST(testFindAccount);
  RUN_TEST(testPercentLeft);
  RUN_TEST(testWindowElapsed);
  RUN_TEST(testFormat);
  return UNITY_END();
}
