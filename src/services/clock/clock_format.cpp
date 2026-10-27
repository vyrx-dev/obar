#include "services/clock/clock_format.h"

#include <algorithm>
#include <cstddef>

namespace obar {

namespace {

std::string formatStrftimeRaw(std::string_view format, const std::tm& time) {
  const std::string spec(format);
  std::size_t size = std::max<std::size_t>(64, spec.size() * 4 + 16);
  for (int attempt = 0; attempt < 6; ++attempt) {
    std::string buffer(size, '\0');
    const std::size_t written = std::strftime(buffer.data(), buffer.size(), spec.c_str(), &time);
    if (written > 0) {
      buffer.resize(written);
      return buffer;
    }
    size *= 2;
  }
  return {};
}

} // namespace

std::string formatClock(std::string_view format, const std::tm& time) {
  if (format.empty()) {
    return {};
  }
  if (format.find_first_of("{}") == std::string_view::npos) {
    return formatStrftimeRaw(format, time);
  }

  std::string output;
  output.reserve(format.size());
  for (std::size_t position = 0; position < format.size();) {
    if (format[position] == '{' && position + 1 < format.size() && format[position + 1] == '{') {
      output.push_back('{');
      position += 2;
      continue;
    }
    if (format[position] == '}' && position + 1 < format.size() && format[position + 1] == '}') {
      output.push_back('}');
      position += 2;
      continue;
    }
    if (format[position] == '}') {
      return {};
    }
    if (format[position] != '{') {
      output.push_back(format[position]);
      ++position;
      continue;
    }

    const std::size_t end = format.find('}', position + 1);
    if (end == std::string_view::npos) {
      return {};
    }
    const std::string_view field = format.substr(position + 1, end - position - 1);
    const std::size_t colon = field.find(':');
    if (colon == std::string_view::npos) {
      return {};
    }
    std::string_view spec = field.substr(colon + 1);
    const std::size_t first_percent = spec.find('%');
    if (first_percent == std::string_view::npos) {
      return {};
    }
    spec.remove_prefix(first_percent);
    output += formatStrftimeRaw(spec, time);
    position = end + 1;
  }
  return output;
}

bool formatShowsSeconds(std::string_view format) noexcept {
  for (std::size_t position = 0; position < format.size(); ++position) {
    if (format[position] != '%') {
      continue;
    }
    std::size_t next = position + 1;
    if (next < format.size() && format[next] == '%') {
      position = next;
      continue;
    }
    while (next < format.size() && (std::string_view{"-_0^#"}.contains(format[next]) ||
                                    (format[next] >= '0' && format[next] <= '9'))) {
      ++next;
    }
    if (next < format.size() && (format[next] == 'E' || format[next] == 'O')) {
      ++next;
    }
    if (next < format.size() && std::string_view{"STXrcs"}.contains(format[next])) {
      return true;
    }
    position = next - 1;
  }
  return false;
}

} // namespace obar
