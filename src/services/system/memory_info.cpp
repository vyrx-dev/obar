#include "services/system/memory_info.h"

#include <charconv>
#include <fstream>
#include <sstream>
#include <string>

namespace obar {

namespace {

bool parseValue(std::string_view text, std::uint64_t& value) {
  std::size_t position = 0;
  while (position < text.size() &&
         (text[position] == ' ' || text[position] == '\t' || text[position] == '\r')) {
    ++position;
  }
  if (position >= text.size()) {
    return false;
  }

  const char* begin = text.data() + position;
  const char* end = text.data() + text.size();
  const auto result = std::from_chars(begin, end, value);
  return result.ec == std::errc{} && result.ptr != begin;
}

} // namespace

std::optional<MemoryInfo> parseMeminfo(std::string_view text) {
  std::istringstream stream{std::string(text)};
  std::string line;
  bool has_total = false;
  bool has_available = false;
  MemoryInfo info{};

  while (std::getline(stream, line)) {
    const std::size_t colon = line.find(':');
    if (colon == std::string::npos) {
      continue;
    }

    const std::string_view key{line.data(), colon};
    const std::string_view rest{line.data() + colon + 1, line.size() - colon - 1};
    std::uint64_t value = 0;
    if (!parseValue(rest, value)) {
      continue;
    }

    if (key == "MemTotal") {
      info.total_kb = value;
      has_total = true;
    } else if (key == "MemAvailable") {
      info.available_kb = value;
      has_available = true;
    } else if (key == "SwapTotal") {
      info.swap_total_kb = value;
    } else if (key == "SwapFree") {
      info.swap_free_kb = value;
    }
  }

  if (!has_total || !has_available || info.total_kb == 0 || info.available_kb > info.total_kb) {
    return std::nullopt;
  }
  return info;
}

std::optional<MemoryInfo> readMeminfo(const std::filesystem::path& path) {
  std::ifstream file{path};
  if (!file.is_open()) {
    return std::nullopt;
  }

  std::ostringstream contents;
  contents << file.rdbuf();
  return parseMeminfo(contents.str());
}

} // namespace obar
