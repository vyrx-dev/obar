#include <array>
#include <cstdio>
#include <optional>
#include <span>
#include <string>
#include <string_view>

#include "services/system/format_template.h"

namespace {

int failures = 0;

void expect(bool condition, const char* message) {
  if (!condition) {
    std::fprintf(stderr, "FAIL: %s\n", message);
    ++failures;
  }
}

void expectText(std::string_view actual, std::string_view expected, const char* message) {
  const bool passed = actual == expected;
  expect(passed, message);
  if (!passed) {
    std::fprintf(stderr, "  expected '%s', got '%s'\n", std::string(expected).c_str(),
                 std::string(actual).c_str());
  }
}

std::optional<std::string> echoResolver(std::string_view key, std::string_view spec) {
  if (key == "missing") {
    return std::nullopt;
  }
  return std::string(key) + "|" + std::string(spec);
}

void expectValid(std::string_view format, std::span<const std::string_view> keys,
                 const char* message) {
  const auto error = obar::validateTemplate(format, keys);
  const bool passed = !error.has_value();
  expect(passed, message);
  if (!passed) {
    std::fprintf(stderr, "  format '%s': unexpected error '%s'\n", std::string(format).c_str(),
                 error->c_str());
  }
}

void expectInvalid(std::string_view format, std::span<const std::string_view> keys,
                   const char* message) {
  const auto error = obar::validateTemplate(format, keys);
  const bool passed = error.has_value();
  expect(passed, message);
  if (!passed) {
    std::fprintf(stderr, "  format '%s': expected an error\n", std::string(format).c_str());
  }
}

} // namespace

int main() {
  expectText(obar::formatTemplate("", echoResolver), "", "empty format");
  expectText(obar::formatTemplate("plain text", echoResolver), "plain text",
             "literal text is preserved");
  expectText(obar::formatTemplate("{name}", echoResolver), "name|",
             "bare token resolves with an empty spec");
  expectText(obar::formatTemplate("{usage:0.1f}", echoResolver), "usage|0.1f",
             "token spec is passed to the resolver");
  expectText(obar::formatTemplate("cpu {usage}%", echoResolver), "cpu usage|%",
             "token is embedded between literals");
  expectText(obar::formatTemplate("{{time}} {name}", echoResolver), "{time} name|",
             "escaped opening brace renders literally");
  expectText(obar::formatTemplate("{{}}", echoResolver), "{}",
             "escaped brace pair renders literally");
  expectText(obar::formatTemplate("{missing}", echoResolver), "--",
             "missing resolver value renders a placeholder");
  expectText(obar::formatTemplate("x{missing:0.1f}y", echoResolver), "x--y",
             "missing value with a spec renders a placeholder");

  expectText(obar::formatTemplate("{", echoResolver), "", "unmatched opening brace");
  expectText(obar::formatTemplate("}", echoResolver), "", "unmatched closing brace");
  expectText(obar::formatTemplate("{}", echoResolver), "", "empty field");
  expectText(obar::formatTemplate("{name", echoResolver), "", "unterminated field");

  expectText(obar::formatFixed(3.14159, 2), "3.14", "formatFixed honours precision");
  expectText(obar::formatFixed(3.14159), "3.1", "formatFixed defaults to one decimal");
  expectText(obar::formatFixed(42.0, 1), "42.0", "formatFixed keeps a decimal");

  expect(obar::formatPrecision("0.2f") == 2, "formatPrecision reads the digit count");
  expect(obar::formatPrecision("0.10f") == 10, "formatPrecision supports two digits");
  expect(obar::formatPrecision("") == 1, "formatPrecision falls back for an empty spec");
  expect(obar::formatPrecision("garbage", 3) == 3, "formatPrecision uses the fallback");
  expect(obar::formatPrecision("0.25f") == 20, "formatPrecision caps at twenty digits");

  constexpr std::array<std::string_view, 2> keys{"usage", "name"};
  const std::span<const std::string_view> allowed{keys};

  expectValid("cpu {usage}%", allowed, "valid token");
  expectValid("{name:0.1f}", allowed, "valid fixed-point spec");
  expectValid("{usage:}", allowed, "empty spec after colon is accepted");
  expectValid("{{literal}}", allowed, "escaped braces are literal");
  expectValid("plain text", allowed, "plain text is valid");
  expectValid("", allowed, "empty template is valid");

  expectInvalid("{unknown}", allowed, "unknown key is rejected");
  expectInvalid("{name} {unknown}", allowed, "unknown key amid valid tokens is rejected");
  expectInvalid("{usage:0.2d}", allowed, "non-fixed-point spec is rejected");
  expectInvalid("{usage:1.2f}", allowed, "spec must start with 0.");
  expectInvalid("{usage:0.2}", allowed, "spec must end with f");
  expectInvalid("{usage:0.1ff}", allowed, "spec digits must be numeric");
  expectInvalid("{usage", allowed, "unmatched opening brace is rejected");
  expectInvalid("usage}", allowed, "unmatched closing brace is rejected");
  expectInvalid("{}", allowed, "empty key is rejected");
  expectInvalid("{:0.1f}", allowed, "empty key with a spec is rejected");

  if (failures != 0) {
    std::fprintf(stderr, "%d format template test(s) failed\n", failures);
    return 1;
  }
  std::printf("format template tests passed\n");
  return 0;
}
