#include <cstdio>
#include <ctime>
#include <string>
#include <string_view>

#include "services/clock/clock_format.h"

namespace {

int failures = 0;

void expect(bool condition, const char* message) {
  if (!condition) {
    std::fprintf(stderr, "FAIL: %s\n", message);
    ++failures;
  }
}

std::tm fixedTime() {
  std::tm time{};
  time.tm_year = 126;
  time.tm_mon = 0;
  time.tm_mday = 5;
  time.tm_hour = 9;
  time.tm_min = 5;
  time.tm_sec = 0;
  time.tm_wday = 1;
  time.tm_yday = 4;
  time.tm_isdst = 0;
  return time;
}

void expectFormat(std::string_view format, std::string_view expected, const char* message) {
  const std::string actual = obar::formatClock(format, fixedTime());
  const bool passed = actual == expected;
  expect(passed, message);
  if (!passed) {
    std::fprintf(stderr, "  format '%s': expected '%s', got '%s'\n", std::string(format).c_str(),
                 std::string(expected).c_str(), actual.c_str());
  }
}

void expectSeconds(std::string_view format, bool expected, const char* message) {
  const bool actual = obar::formatShowsSeconds(format);
  const bool passed = actual == expected;
  expect(passed, message);
  if (!passed) {
    std::fprintf(stderr, "  format '%s': expected %s, got %s\n", std::string(format).c_str(),
                 expected ? "seconds" : "minutes", actual ? "seconds" : "minutes");
  }
}

} // namespace

int main() {
  expectFormat("{:%H:%M}", "09:05", "field format renders fixed time");
  expectFormat("%H:%M", "09:05", "bare strftime renders fixed time");
  expectFormat("at {:%H:%M}", "at 09:05", "literal prefix is preserved");
  expectFormat("{:%H:%M} at", "09:05 at", "literal suffix is preserved");
  expectFormat("{{time}} {:%H:%M}", "{time} 09:05", "escaped braces render literally");
  expectFormat("{{}}", "{}", "escaped brace pair renders literally");

  expectFormat("", "", "empty format is safe");
  expectFormat("{", "", "unmatched opening brace is rejected");
  expectFormat("{:%H:%M", "", "unterminated field is rejected");
  expectFormat("{foo}", "", "field without colon is rejected");
  expectFormat("{:foo}", "", "field without strftime percent is rejected");
  expectFormat("}", "", "unmatched closing brace is rejected");
  expectFormat("{:%H:%M}}", "", "unescaped closing brace after a field is rejected");

  for (const char* format : {"{:%H:%M:%S}", "%T", "{:%X}", "%r", "{:%c}", "%s", "{:%OS}", "%EX",
                             "%Ec", "%-S", "%_2S", "%H:%M\\n%S"}) {
    expectSeconds(format, true, format);
  }
  for (const char* format :
       {"", "{:%H:%M}", "%R", "%-I:%M %p", "%x", "%%S", "100%% %H", "%OH:%EM", "%"}) {
    expectSeconds(format, false, format);
  }

  if (failures != 0) {
    std::fprintf(stderr, "%d clock format test(s) failed\n", failures);
    return 1;
  }
  std::printf("clock format tests passed\n");
  return 0;
}
