#include "services/system/format_template.h"

#include <algorithm>
#include <format>

namespace obar {

namespace {

bool isFixedPointSpec(std::string_view spec) {
  if (spec.size() < 4 || spec[0] != '0' || spec[1] != '.') {
    return false;
  }
  if (spec.back() != 'f') {
    return false;
  }
  const std::string_view digits = spec.substr(2, spec.size() - 3);
  if (digits.empty()) {
    return false;
  }
  for (const char digit : digits) {
    if (digit < '0' || digit > '9') {
      return false;
    }
  }
  return true;
}

struct Field {
  std::string_view key;
  std::string_view spec;
};

Field splitField(std::string_view field) {
  const std::size_t colon = field.find(':');
  if (colon == std::string_view::npos) {
    return {.key = field, .spec = {}};
  }
  return {.key = field.substr(0, colon), .spec = field.substr(colon + 1)};
}

} // namespace

std::string formatTemplate(std::string_view format, const TemplateResolver& resolve) {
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

    const Field field = splitField(format.substr(position + 1, end - position - 1));
    if (field.key.empty()) {
      return {};
    }

    const auto value = resolve ? resolve(field.key, field.spec) : std::nullopt;
    output += value.value_or("--");
    position = end + 1;
  }

  return output;
}

std::optional<std::string> validateTemplate(std::string_view format,
                                            std::span<const std::string_view> allowed_keys) {
  for (std::size_t position = 0; position < format.size();) {
    if (format[position] == '{' && position + 1 < format.size() && format[position + 1] == '{') {
      position += 2;
      continue;
    }
    if (format[position] == '}' && position + 1 < format.size() && format[position + 1] == '}') {
      position += 2;
      continue;
    }
    if (format[position] == '}') {
      return "unmatched '}'";
    }
    if (format[position] != '{') {
      ++position;
      continue;
    }

    const std::size_t end = format.find('}', position + 1);
    if (end == std::string_view::npos) {
      return "unmatched '{'";
    }

    const Field field = splitField(format.substr(position + 1, end - position - 1));
    if (field.key.empty()) {
      return "empty template key";
    }

    bool allowed = false;
    for (const std::string_view key : allowed_keys) {
      if (key == field.key) {
        allowed = true;
        break;
      }
    }
    if (!allowed) {
      return "unknown template key '" + std::string(field.key) + "'";
    }

    if (!field.spec.empty() && !isFixedPointSpec(field.spec)) {
      return "invalid format spec '" + std::string(field.spec) + "'";
    }

    position = end + 1;
  }

  return std::nullopt;
}

int formatPrecision(std::string_view spec, int fallback) {
  if (!isFixedPointSpec(spec)) {
    return std::clamp(fallback, 0, 20);
  }

  const std::string_view digits = spec.substr(2, spec.size() - 3);
  int precision = 0;
  for (const char digit : digits) {
    if (precision > 100) {
      break;
    }
    precision = precision * 10 + (digit - '0');
  }
  return std::min(precision, 20);
}

std::string formatFixed(double value, int precision) {
  if (precision < 0) {
    precision = 0;
  }
  if (precision > 20) {
    precision = 20;
  }
  return std::format("{:.{}f}", value, precision);
}

} // namespace obar
