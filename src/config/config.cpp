#include "config/config.h"

#include <toml++/toml.hpp>

#include <cstdint>
#include <cstdlib>
#include <filesystem>
#include <fstream>
#include <initializer_list>
#include <iterator>
#include <optional>
#include <regex>
#include <span>
#include <string>
#include <string_view>
#include <utility>
#include <vector>

#include "services/system/format_template.h"

namespace obar {

namespace {

namespace fs = std::filesystem;

std::string formatLocation(std::string_view source, const toml::source_region& region) {
  std::string location(source);
  if (region.begin.line > 0 && region.begin.column > 0) {
    location += ':' + std::to_string(region.begin.line) + ':' + std::to_string(region.begin.column);
  }
  return location;
}

class Validator {
public:
  explicit Validator(std::string_view source) : source_(source) {}

  bool fail(const toml::node& node, std::string message) {
    if (error_.empty()) {
      error_ = formatLocation(source_, node.source()) + ": " + std::move(message);
    }
    return false;
  }

  bool fail(std::string message) {
    if (error_.empty()) {
      error_ = std::string(source_) + ": " + std::move(message);
    }
    return false;
  }

  [[nodiscard]] bool ok() const {
    return error_.empty();
  }

  [[nodiscard]] const std::string& error() const {
    return error_;
  }

private:
  std::string source_;
  std::string error_;
};

std::string contextKey(std::string_view context, std::string_view key) {
  return std::string(context) + ": key '" + std::string(key) + "'";
}

bool rejectUnknownKeys(const toml::table& table, std::string_view context,
                       std::initializer_list<std::string_view> allowed, Validator& validator) {
  bool valid = true;
  for (const auto& [key, node] : table) {
    const std::string name(key.str());
    bool known = false;
    for (std::string_view candidate : allowed) {
      if (name == candidate) {
        known = true;
        break;
      }
    }
    if (!known) {
      validator.fail(node, std::string(context) + ": unknown key '" + name + "'");
      valid = false;
      break;
    }
  }
  return valid;
}

const toml::node* keyNode(const toml::table& table, std::string_view key) {
  return table.get(key);
}

std::optional<std::string> readString(const toml::node& node, std::string_view context,
                                      std::string_view key, Validator& validator) {
  const std::optional<std::string> value = node.value<std::string>();
  if (!value) {
    validator.fail(node, contextKey(context, key) + " must be a string");
  }
  return value;
}

std::optional<std::int64_t> readInteger(const toml::node& node, std::string_view context,
                                        std::string_view key, Validator& validator) {
  const std::optional<std::int64_t> value = node.value<std::int64_t>();
  if (!value) {
    validator.fail(node, contextKey(context, key) + " must be an integer");
  }
  return value;
}

std::optional<bool> readBool(const toml::node& node, std::string_view context, std::string_view key,
                             Validator& validator) {
  const std::optional<bool> value = node.value<bool>();
  if (!value) {
    validator.fail(node, contextKey(context, key) + " must be a boolean");
  }
  return value;
}

bool readStringArray(const toml::node& node, std::string_view context, std::string_view key,
                     std::vector<std::string>& output, Validator& validator) {
  const toml::array* array = node.as_array();
  if (array == nullptr) {
    return validator.fail(node, contextKey(context, key) + " must be an array of strings");
  }
  for (const toml::node& item : *array) {
    const std::optional<std::string> value = item.value<std::string>();
    if (!value) {
      return validator.fail(item, contextKey(context, key) + " must be an array of strings");
    }
    output.push_back(*value);
  }
  return true;
}

int hexValue(char character) {
  if (character >= '0' && character <= '9') {
    return character - '0';
  }
  if (character >= 'a' && character <= 'f') {
    return character - 'a' + 10;
  }
  if (character >= 'A' && character <= 'F') {
    return character - 'A' + 10;
  }
  return -1;
}

std::optional<Color> parseColor(std::string_view value) {
  if (value.size() != 7 && value.size() != 9) {
    return std::nullopt;
  }
  if (value.front() != '#') {
    return std::nullopt;
  }

  std::uint8_t channels[4] = {0, 0, 0, 0xff};
  const std::size_t count = (value.size() - 1) / 2;
  for (std::size_t index = 0; index < count; ++index) {
    const int high = hexValue(value[1 + index * 2]);
    const int low = hexValue(value[2 + index * 2]);
    if (high < 0 || low < 0) {
      return std::nullopt;
    }
    channels[index] = static_cast<std::uint8_t>((high << 4) | low);
  }
  return Color{channels[0], channels[1], channels[2], channels[3]};
}

bool parseColors(const toml::node& colors_node, BarConfig& bar, Validator& validator) {
  const toml::table* colors = colors_node.as_table();
  if (colors == nullptr) {
    return validator.fail(colors_node, "[colors] must be a table");
  }
  if (!rejectUnknownKeys(*colors, "[colors]",
                         {"background", "foreground", "warning", "danger", "charging",
                          "workspace_active_bg", "workspace_occupied", "workspace_empty"},
                         validator)) {
    return false;
  }

  struct ColorField {
    std::string_view key;
    Color* target;
  };
  const ColorField fields[] = {
      {"background", &bar.background},
      {"foreground", &bar.foreground},
      {"warning", &bar.warning},
      {"danger", &bar.danger},
      {"charging", &bar.charging},
      {"workspace_active_bg", &bar.workspace_active_bg},
      {"workspace_occupied", &bar.workspace_occupied},
      {"workspace_empty", &bar.workspace_empty},
  };

  for (const ColorField& field : fields) {
    const toml::node* node = keyNode(*colors, field.key);
    if (node == nullptr) {
      continue;
    }
    const std::optional<std::string> text = readString(*node, "[colors]", field.key, validator);
    if (!text) {
      return false;
    }
    const std::optional<Color> color = parseColor(*text);
    if (!color) {
      return validator.fail(*node, contextKey("[colors]", field.key) +
                                       " must be #rrggbb or #rrggbbaa, got '" + *text + "'");
    }
    *field.target = *color;
  }
  return true;
}

bool validateFormat(std::string_view format, std::string_view widget_name, std::string_view key,
                    std::optional<std::string_view> allowed_token, const toml::node& node,
                    Validator& validator) {
  std::size_t position = 0;
  while (position < format.size()) {
    if (format[position] == '}') {
      return validator.fail(node, "widget '" + std::string(widget_name) + "' key '" +
                                      std::string(key) + "': unmatched '}' in format");
    }
    if (format[position] != '{') {
      ++position;
      continue;
    }
    const std::size_t end = format.find('}', position + 1);
    if (end == std::string_view::npos) {
      return validator.fail(node, "widget '" + std::string(widget_name) + "' key '" +
                                      std::string(key) + "': unmatched '{' in format");
    }
    const std::string_view token = format.substr(position, end - position + 1);
    if (!allowed_token || token != *allowed_token) {
      std::string supported = allowed_token ? "supported token is " + std::string(*allowed_token)
                                            : std::string("this format supports no tokens");
      return validator.fail(node, "widget '" + std::string(widget_name) + "' key '" +
                                      std::string(key) + "': unknown token '" + std::string(token) +
                                      "'; " + supported);
    }
    position = end + 1;
  }
  return true;
}

bool validateTokenFormat(std::string_view format, std::string_view widget_name,
                         std::string_view key,
                         std::initializer_list<std::string_view> allowed_tokens,
                         const toml::node& node, Validator& validator) {
  const std::string prefix =
      "widget '" + std::string(widget_name) + "' key '" + std::string(key) + "': ";
  std::size_t position = 0;
  while (position < format.size()) {
    if (format[position] == '}') {
      return validator.fail(node, prefix + "unmatched '}' in format");
    }
    if (format[position] != '{') {
      ++position;
      continue;
    }
    const std::size_t end = format.find('}', position + 1);
    if (end == std::string_view::npos) {
      return validator.fail(node, prefix + "unmatched '{' in format");
    }
    const std::string_view token = format.substr(position, end - position + 1);
    bool allowed = false;
    for (const std::string_view candidate : allowed_tokens) {
      if (token == candidate) {
        allowed = true;
        break;
      }
    }
    if (!allowed) {
      std::string supported;
      for (const std::string_view candidate : allowed_tokens) {
        if (!supported.empty()) {
          supported += ", ";
        }
        supported += std::string(candidate);
      }
      return validator.fail(node, prefix + "unknown token '" + std::string(token) +
                                      "'; supported tokens are " + supported);
    }
    position = end + 1;
  }
  return true;
}

bool validateClockFormat(std::string_view format, std::string_view widget_name,
                         std::string_view key, const toml::node& node, Validator& validator) {
  const std::string prefix =
      "widget '" + std::string(widget_name) + "' key '" + std::string(key) + "': ";
  if (format.empty()) {
    return validator.fail(node, prefix + "must not be empty");
  }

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
      return validator.fail(node, prefix + "unmatched '}' in format");
    }
    if (format[position] != '{') {
      ++position;
      continue;
    }

    const std::size_t end = format.find('}', position + 1);
    if (end == std::string_view::npos) {
      return validator.fail(node, prefix + "unmatched '{' in format");
    }
    const std::string_view field = format.substr(position + 1, end - position - 1);
    const std::size_t colon = field.find(':');
    if (colon == std::string_view::npos) {
      return validator.fail(node,
                            prefix + "clock field '{" + std::string(field) + "}' must contain ':'");
    }
    const std::string_view spec = field.substr(colon + 1);
    if (spec.find('%') == std::string_view::npos) {
      return validator.fail(node, prefix + "clock field '{" + std::string(field) +
                                      "}' must contain a strftime '%'");
    }
    position = end + 1;
  }
  return true;
}

bool readFormat(const toml::table& table, std::string_view context, std::string_view key,
                std::string& target, std::initializer_list<std::string_view> allowed,
                Validator& validator) {
  const toml::node* node = keyNode(table, key);
  if (node == nullptr) {
    return true;
  }
  const std::optional<std::string> text = readString(*node, context, key, validator);
  if (!text) {
    return false;
  }
  const std::span<const std::string_view> keys(allowed.begin(), allowed.size());
  if (const std::optional<std::string> error = validateTemplate(*text, keys); error.has_value()) {
    return validator.fail(*node,
                          std::string(context) + ": key '" + std::string(key) + "': " + *error);
  }
  target = *text;
  return true;
}

bool readInterval(const toml::table& table, std::string_view context, std::uint32_t& target,
                  Validator& validator) {
  const toml::node* node = keyNode(table, "interval");
  if (node == nullptr) {
    return true;
  }
  const std::optional<std::int64_t> value = readInteger(*node, context, "interval", validator);
  if (!value) {
    return false;
  }
  if (*value < 1 || *value > 3600) {
    return validator.fail(*node, std::string(context) +
                                     ": key 'interval' must be between 1 and 3600 seconds");
  }
  target = static_cast<std::uint32_t>(*value);
  return true;
}

bool readWidgetSpacing(const toml::table& table, std::string_view context, WidgetConfig& widget,
                       Validator& validator) {
  auto readKey = [&](std::string_view key, std::uint32_t& target) {
    const toml::node* node = keyNode(table, key);
    if (node == nullptr) {
      return true;
    }
    const std::optional<std::int64_t> value = readInteger(*node, context, key, validator);
    if (!value) {
      return false;
    }
    if (*value < 0 || *value > 64) {
      return validator.fail(*node, std::string(context) + ": key '" + std::string(key) +
                                       "' must be between 0 and 64");
    }
    target = static_cast<std::uint32_t>(*value);
    return true;
  };

  if (const toml::node* padding_node = keyNode(table, "padding")) {
    const std::optional<std::int64_t> value =
        readInteger(*padding_node, context, "padding", validator);
    if (!value) {
      return false;
    }
    if (*value < 0 || *value > 64) {
      return validator.fail(*padding_node,
                            std::string(context) + ": key 'padding' must be between 0 and 64");
    }
    widget.padding_left = static_cast<std::uint32_t>(*value);
    widget.padding_right = widget.padding_left;
  }
  if (!readKey("padding_left", widget.padding_left)) {
    return false;
  }
  if (!readKey("padding_right", widget.padding_right)) {
    return false;
  }
  return readKey("margin", widget.margin_right);
}

bool readCriticalThreshold(const toml::table& table, std::string_view context, int& target,
                           Validator& validator) {
  const toml::node* node = keyNode(table, "critical_threshold");
  if (node == nullptr) {
    return true;
  }
  const std::optional<std::int64_t> value =
      readInteger(*node, context, "critical_threshold", validator);
  if (!value) {
    return false;
  }
  if (*value < 0 || *value > 100) {
    return validator.fail(*node, std::string(context) +
                                     ": key 'critical_threshold' must be between 0 and 100");
  }
  target = static_cast<int>(*value);
  return true;
}

bool readThermalZone(const toml::table& table, std::string_view context, int& target,
                     Validator& validator) {
  const toml::node* node = keyNode(table, "thermal_zone");
  if (node == nullptr) {
    return true;
  }
  const std::optional<std::int64_t> value = readInteger(*node, context, "thermal_zone", validator);
  if (!value) {
    return false;
  }
  if (*value < -1 || *value > 64) {
    return validator.fail(*node,
                          std::string(context) + ": key 'thermal_zone' must be between -1 and 64");
  }
  target = static_cast<int>(*value);
  return true;
}

std::optional<WidgetConfig> parseWidget(std::string_view name, const toml::table& table,
                                        Validator& validator) {
  const std::string context = "widget '" + std::string(name) + "'";
  const toml::node* type_node = keyNode(table, "type");
  if (type_node == nullptr) {
    validator.fail(table, context + ": missing required key 'type'");
    return std::nullopt;
  }
  const std::optional<std::string> type = readString(*type_node, context, "type", validator);
  if (!type) {
    return std::nullopt;
  }

  WidgetConfig widget;
  widget.name = std::string(name);

  if (*type == "workspaces") {
    if (!rejectUnknownKeys(table, context,
                           {"type", "backend", "format", "show_all_outputs", "click", "scroll_up",
                            "scroll_down", "padding", "padding_left", "padding_right", "margin"},
                           validator)) {
      return std::nullopt;
    }
    widget.type = WidgetType::Workspaces;
    widget.padding_left = 0;
    widget.padding_right = 0;
    widget.margin_right = 0;
    if (!readWidgetSpacing(table, context, widget, validator)) {
      return std::nullopt;
    }

    if (const toml::node* backend_node = keyNode(table, "backend")) {
      const std::optional<std::string> backend =
          readString(*backend_node, context, "backend", validator);
      if (!backend) {
        return std::nullopt;
      }
      if (*backend == "auto") {
        widget.workspace_backend = WorkspaceBackendType::Auto;
      } else if (*backend == "niri") {
        widget.workspace_backend = WorkspaceBackendType::Niri;
      } else if (*backend == "sway") {
        widget.workspace_backend = WorkspaceBackendType::Sway;
      } else {
        validator.fail(*backend_node,
                       context + ": key 'backend' must be 'auto', 'niri', or 'sway'; got '" +
                           *backend + "'");
        return std::nullopt;
      }
    }

    if (const toml::node* format_node = keyNode(table, "format")) {
      const std::optional<std::string> format =
          readString(*format_node, context, "format", validator);
      if (!format) {
        return std::nullopt;
      }
      if (*format != "{name}") {
        validator.fail(*format_node, context + ": key 'format' only supports the value \"{name}\"");
        return std::nullopt;
      }
      widget.workspace_format = *format;
    }

    if (const toml::node* show_node = keyNode(table, "show_all_outputs")) {
      const std::optional<bool> show_all =
          readBool(*show_node, context, "show_all_outputs", validator);
      if (!show_all) {
        return std::nullopt;
      }
      if (*show_all) {
        validator.fail(*show_node, context + ": show_all_outputs = true is not implemented yet");
        return std::nullopt;
      }
      widget.show_all_outputs = false;
    }

    if (const toml::node* click_node = keyNode(table, "click")) {
      const std::optional<std::string> click = readString(*click_node, context, "click", validator);
      if (!click) {
        return std::nullopt;
      }
      if (*click != "activate") {
        validator.fail(*click_node,
                       context + ": key 'click' only supports the value \"activate\", got '" +
                           *click + "'");
        return std::nullopt;
      }
    }

    struct ScrollField {
      std::string_view key;
      std::string_view action;
      WorkspaceScrollAction action_value;
      WorkspaceScrollAction* target;
    };
    const ScrollField scrolls[] = {
        {"scroll_up", "focus-prev", WorkspaceScrollAction::FocusPrev, &widget.workspace_scroll_up},
        {"scroll_down", "focus-next", WorkspaceScrollAction::FocusNext,
         &widget.workspace_scroll_down},
    };
    for (const ScrollField& field : scrolls) {
      const toml::node* node = keyNode(table, field.key);
      if (node == nullptr) {
        continue;
      }
      const std::optional<std::string> value = readString(*node, context, field.key, validator);
      if (!value) {
        return std::nullopt;
      }
      if (value->empty()) {
        *field.target = WorkspaceScrollAction::None;
      } else if (*value == field.action) {
        *field.target = field.action_value;
      } else {
        validator.fail(*node, context + ": key '" + std::string(field.key) + "' only supports \"" +
                                  std::string(field.action) + "\" or an empty string, got '" +
                                  *value + "'");
        return std::nullopt;
      }
    }
    return widget;
  }

  if (*type == "network") {
    if (!rejectUnknownKeys(table, context,
                           {"type", "format_wifi", "format_ethernet", "format_disconnected",
                            "interval", "padding", "padding_left", "padding_right", "margin"},
                           validator)) {
      return std::nullopt;
    }
    widget.type = WidgetType::Network;
    if (!readWidgetSpacing(table, context, widget, validator)) {
      return std::nullopt;
    }

    struct FormatField {
      std::string_view key;
      std::string* target;
      std::optional<std::string_view> token;
    };
    const FormatField formats[] = {
        {"format_wifi", &widget.format_wifi, std::string_view("{essid}")},
        {"format_ethernet", &widget.format_ethernet, std::string_view("{ifname}")},
        {"format_disconnected", &widget.format_disconnected, std::nullopt},
    };
    for (const FormatField& field : formats) {
      const toml::node* node = keyNode(table, field.key);
      if (node == nullptr) {
        continue;
      }
      const std::optional<std::string> text = readString(*node, context, field.key, validator);
      if (!text) {
        return std::nullopt;
      }
      if (!validateFormat(*text, name, field.key, field.token, *node, validator)) {
        return std::nullopt;
      }
      *field.target = *text;
    }

    if (const toml::node* interval_node = keyNode(table, "interval")) {
      const std::optional<std::int64_t> interval =
          readInteger(*interval_node, context, "interval", validator);
      if (!interval) {
        return std::nullopt;
      }
      if (*interval < 1 || *interval > 3600) {
        validator.fail(*interval_node,
                       context + ": key 'interval' must be between 1 and 3600 seconds");
        return std::nullopt;
      }
      widget.network_interval = static_cast<std::uint32_t>(*interval);
    }
    return widget;
  }

  if (*type == "clock") {
    if (!rejectUnknownKeys(table, context,
                           {"type", "format", "format_alt", "tooltip", "padding", "padding_left",
                            "padding_right", "margin"},
                           validator)) {
      return std::nullopt;
    }
    widget.type = WidgetType::Clock;
    if (!readWidgetSpacing(table, context, widget, validator)) {
      return std::nullopt;
    }

    struct ClockFormatField {
      std::string_view key;
      std::string* target;
    };
    const ClockFormatField formats[] = {
        {"format", &widget.clock_format},
        {"format_alt", &widget.clock_format_alt},
    };
    for (const ClockFormatField& field : formats) {
      const toml::node* node = keyNode(table, field.key);
      if (node == nullptr) {
        continue;
      }
      const std::optional<std::string> text = readString(*node, context, field.key, validator);
      if (!text) {
        return std::nullopt;
      }
      if (!validateClockFormat(*text, name, field.key, *node, validator)) {
        return std::nullopt;
      }
      *field.target = *text;
    }

    if (const toml::node* tooltip_node = keyNode(table, "tooltip")) {
      const std::optional<bool> tooltip = readBool(*tooltip_node, context, "tooltip", validator);
      if (!tooltip) {
        return std::nullopt;
      }
      if (*tooltip) {
        validator.fail(*tooltip_node, context + ": tooltip = true is not implemented yet");
        return std::nullopt;
      }
      widget.clock_tooltip = false;
    }
    return widget;
  }

  if (*type == "cpu") {
    if (!rejectUnknownKeys(table, context,
                           {"type", "format", "interval", "critical_threshold", "padding",
                            "padding_left", "padding_right", "margin"},
                           validator)) {
      return std::nullopt;
    }
    widget.type = WidgetType::Cpu;
    if (!readWidgetSpacing(table, context, widget, validator)) {
      return std::nullopt;
    }
    if (!readFormat(table, context, "format", widget.cpu_format, {"usage"}, validator)) {
      return std::nullopt;
    }
    if (!readInterval(table, context, widget.cpu_interval, validator)) {
      return std::nullopt;
    }
    if (!readCriticalThreshold(table, context, widget.cpu_critical_threshold, validator)) {
      return std::nullopt;
    }
    return widget;
  }

  if (*type == "temperature") {
    if (!rejectUnknownKeys(table, context,
                           {"type", "format", "interval", "thermal_zone", "critical_threshold",
                            "padding", "padding_left", "padding_right", "margin"},
                           validator)) {
      return std::nullopt;
    }
    widget.type = WidgetType::Temperature;
    if (!readWidgetSpacing(table, context, widget, validator)) {
      return std::nullopt;
    }
    if (!readFormat(table, context, "format", widget.temperature_format, {"temperatureC"},
                    validator)) {
      return std::nullopt;
    }
    if (!readInterval(table, context, widget.temperature_interval, validator)) {
      return std::nullopt;
    }
    if (!readThermalZone(table, context, widget.temperature_thermal_zone, validator)) {
      return std::nullopt;
    }
    if (!readCriticalThreshold(table, context, widget.temperature_critical_threshold, validator)) {
      return std::nullopt;
    }
    return widget;
  }

  if (*type == "memory") {
    if (!rejectUnknownKeys(
            table, context,
            {"type", "format", "interval", "padding", "padding_left", "padding_right", "margin"},
            validator)) {
      return std::nullopt;
    }
    widget.type = WidgetType::Memory;
    if (!readWidgetSpacing(table, context, widget, validator)) {
      return std::nullopt;
    }
    if (!readFormat(table, context, "format", widget.memory_format,
                    {"used", "total", "percentage_used", "percentage_free"}, validator)) {
      return std::nullopt;
    }
    if (!readInterval(table, context, widget.memory_interval, validator)) {
      return std::nullopt;
    }
    return widget;
  }

  if (*type == "disk") {
    if (!rejectUnknownKeys(table, context,
                           {"type", "format", "path", "interval", "padding", "padding_left",
                            "padding_right", "margin"},
                           validator)) {
      return std::nullopt;
    }
    widget.type = WidgetType::Disk;
    if (!readWidgetSpacing(table, context, widget, validator)) {
      return std::nullopt;
    }
    if (!readFormat(table, context, "format", widget.disk_format,
                    {"percentage_used", "percentage_free", "used", "total"}, validator)) {
      return std::nullopt;
    }
    if (const toml::node* path_node = keyNode(table, "path")) {
      const std::optional<std::string> path = readString(*path_node, context, "path", validator);
      if (!path) {
        return std::nullopt;
      }
      if (path->empty()) {
        validator.fail(*path_node, context + ": key 'path' must not be empty");
        return std::nullopt;
      }
      widget.disk_path = *path;
    }
    if (!readInterval(table, context, widget.disk_interval, validator)) {
      return std::nullopt;
    }
    return widget;
  }

  if (*type == "volume") {
    if (!rejectUnknownKeys(table, context,
                           {"type", "format", "format_muted", "scroll_step", "padding",
                            "padding_left", "padding_right", "margin"},
                           validator)) {
      return std::nullopt;
    }
    widget.type = WidgetType::Volume;
    if (!readWidgetSpacing(table, context, widget, validator)) {
      return std::nullopt;
    }

    struct VolumeFormatField {
      std::string_view key;
      std::string* target;
    };
    const VolumeFormatField formats[] = {
        {"format", &widget.volume_format},
        {"format_muted", &widget.volume_format_muted},
    };
    for (const VolumeFormatField& field : formats) {
      const toml::node* node = keyNode(table, field.key);
      if (node == nullptr) {
        continue;
      }
      const std::optional<std::string> text = readString(*node, context, field.key, validator);
      if (!text) {
        return std::nullopt;
      }
      if (!validateTokenFormat(*text, name, field.key, {"{volume}", "{muted}"}, *node, validator)) {
        return std::nullopt;
      }
      *field.target = *text;
    }

    if (const toml::node* scroll_node = keyNode(table, "scroll_step")) {
      const std::optional<std::int64_t> scroll =
          readInteger(*scroll_node, context, "scroll_step", validator);
      if (!scroll) {
        return std::nullopt;
      }
      if (*scroll < 1 || *scroll > 100) {
        validator.fail(*scroll_node, context + ": key 'scroll_step' must be between 1 and 100");
        return std::nullopt;
      }
      widget.volume_scroll_step = static_cast<int>(*scroll);
    }
    return widget;
  }

  if (*type == "battery") {
    if (!rejectUnknownKeys(table, context,
                           {"type", "format", "format_charging", "format_discharging",
                            "format_plugged", "interval", "warning_threshold", "critical_threshold",
                            "padding", "padding_left", "padding_right", "margin"},
                           validator)) {
      return std::nullopt;
    }
    widget.type = WidgetType::Battery;
    if (!readWidgetSpacing(table, context, widget, validator)) {
      return std::nullopt;
    }

    struct BatteryFormatField {
      std::string_view key;
      std::string* target;
    };
    const BatteryFormatField formats[] = {
        {"format", &widget.battery_format},
        {"format_charging", &widget.battery_format_charging},
        {"format_discharging", &widget.battery_format_discharging},
        {"format_plugged", &widget.battery_format_plugged},
    };
    for (const BatteryFormatField& field : formats) {
      if (!readFormat(table, context, field.key, *field.target, {"capacity", "power", "state"},
                      validator)) {
        return std::nullopt;
      }
    }

    if (!readInterval(table, context, widget.battery_interval, validator)) {
      return std::nullopt;
    }

    int warning_threshold = widget.battery_warning_threshold;
    int critical_threshold = widget.battery_critical_threshold;
    const toml::node* warning_node = keyNode(table, "warning_threshold");
    const toml::node* critical_node = keyNode(table, "critical_threshold");

    if (warning_node != nullptr) {
      const std::optional<std::int64_t> value =
          readInteger(*warning_node, context, "warning_threshold", validator);
      if (!value) {
        return std::nullopt;
      }
      if (*value < 0 || *value > 100) {
        validator.fail(*warning_node,
                       context + ": key 'warning_threshold' must be between 0 and 100");
        return std::nullopt;
      }
      warning_threshold = static_cast<int>(*value);
    }

    if (critical_node != nullptr) {
      const std::optional<std::int64_t> value =
          readInteger(*critical_node, context, "critical_threshold", validator);
      if (!value) {
        return std::nullopt;
      }
      if (*value < 0 || *value > 100) {
        validator.fail(*critical_node,
                       context + ": key 'critical_threshold' must be between 0 and 100");
        return std::nullopt;
      }
      critical_threshold = static_cast<int>(*value);
    }

    if (critical_threshold > warning_threshold) {
      const toml::node& node = critical_node != nullptr
                                   ? *critical_node
                                   : (warning_node != nullptr ? *warning_node : table);
      validator.fail(node, context + ": critical_threshold must be less than or equal to "
                                     "warning_threshold");
      return std::nullopt;
    }

    widget.battery_warning_threshold = warning_threshold;
    widget.battery_critical_threshold = critical_threshold;
    return widget;
  }

  if (*type == "media") {
    if (!rejectUnknownKeys(table, context,
                           {"type", "format", "format_paused", "format_stopped", "max_length",
                            "padding", "padding_left", "padding_right", "margin"},
                           validator)) {
      return std::nullopt;
    }
    widget.type = WidgetType::Media;
    if (!readWidgetSpacing(table, context, widget, validator)) {
      return std::nullopt;
    }

    struct MediaFormatField {
      std::string_view key;
      std::string* target;
    };
    const MediaFormatField formats[] = {
        {"format", &widget.media_format},
        {"format_paused", &widget.media_format_paused},
        {"format_stopped", &widget.media_format_stopped},
    };
    for (const MediaFormatField& field : formats) {
      const toml::node* node = keyNode(table, field.key);
      if (node == nullptr) {
        continue;
      }
      const std::optional<std::string> text = readString(*node, context, field.key, validator);
      if (!text) {
        return std::nullopt;
      }
      if (!validateTokenFormat(*text, name, field.key,
                               {"{artist}", "{title}", "{album}", "{player}", "{status}"}, *node,
                               validator)) {
        return std::nullopt;
      }
      *field.target = *text;
    }

    if (const toml::node* length_node = keyNode(table, "max_length")) {
      const std::optional<std::int64_t> length =
          readInteger(*length_node, context, "max_length", validator);
      if (!length) {
        return std::nullopt;
      }
      if (*length < 0 || *length > 256) {
        validator.fail(*length_node, context + ": key 'max_length' must be between 0 and 256");
        return std::nullopt;
      }
      widget.media_max_length = static_cast<std::uint32_t>(*length);
    }
    return widget;
  }

  if (*type == "tray") {
    if (!rejectUnknownKeys(table, context,
                           {"type", "icon_size", "spacing", "drawer", "padding", "padding_left",
                            "padding_right", "margin"},
                           validator)) {
      return std::nullopt;
    }
    widget.type = WidgetType::Tray;
    if (!readWidgetSpacing(table, context, widget, validator)) {
      return std::nullopt;
    }

    if (const toml::node* icon_node = keyNode(table, "icon_size")) {
      const std::optional<std::int64_t> icon =
          readInteger(*icon_node, context, "icon_size", validator);
      if (!icon) {
        return std::nullopt;
      }
      if (*icon < 4 || *icon > 64) {
        validator.fail(*icon_node, context + ": key 'icon_size' must be between 4 and 64");
        return std::nullopt;
      }
      widget.tray_icon_size = static_cast<std::uint32_t>(*icon);
    }

    if (const toml::node* spacing_node = keyNode(table, "spacing")) {
      const std::optional<std::int64_t> spacing =
          readInteger(*spacing_node, context, "spacing", validator);
      if (!spacing) {
        return std::nullopt;
      }
      if (*spacing < 0 || *spacing > 64) {
        validator.fail(*spacing_node, context + ": key 'spacing' must be between 0 and 64");
        return std::nullopt;
      }
      widget.tray_spacing = static_cast<std::uint32_t>(*spacing);
    }

    if (const toml::node* drawer_node = keyNode(table, "drawer")) {
      const std::optional<bool> drawer = readBool(*drawer_node, context, "drawer", validator);
      if (!drawer) {
        return std::nullopt;
      }
      if (*drawer) {
        validator.fail(*drawer_node,
                       context + ": drawer = true is not implemented yet; set drawer = false");
        return std::nullopt;
      }
      widget.tray_drawer = false;
    }
    return widget;
  }

  validator.fail(*type_node,
                 context + ": unsupported widget type '" + *type +
                     "'; supported types are 'workspaces', 'network', 'clock', 'cpu', "
                     "'temperature', 'memory', 'disk', 'volume', 'battery', 'media', and "
                     "'tray' (other widget types are not implemented yet)");
  return std::nullopt;
}

bool parseWidgets(const toml::node& widgets_node, Config& config, Validator& validator) {
  const toml::table* widgets = widgets_node.as_table();
  if (widgets == nullptr) {
    return validator.fail(widgets_node, "[widget] must be a table");
  }

  static const std::regex kNamePattern(R"(^[a-z0-9][a-z0-9_-]*$)");
  for (const auto& [key, node] : *widgets) {
    const std::string name(key.str());
    if (!std::regex_match(name, kNamePattern)) {
      return validator.fail(node, "widget name '" + name + "' is invalid; use [a-z0-9][a-z0-9_-]*");
    }
    const toml::table* table = node.as_table();
    if (table == nullptr) {
      return validator.fail(node, "widget '" + name + "' must be a table");
    }
    std::optional<WidgetConfig> widget = parseWidget(name, *table, validator);
    if (!widget) {
      return false;
    }
    config.widgets.emplace(name, std::move(*widget));
  }
  return true;
}

bool parseBarMain(const toml::node& main_node, BarConfig& bar, Validator& validator) {
  const toml::table* main = main_node.as_table();
  if (main == nullptr) {
    return validator.fail(main_node, "[bar.main] must be a table");
  }
  if (!rejectUnknownKeys(*main, "[bar.main]",
                         {"position", "layer", "height", "exclusive", "spacing", "edge_padding",
                          "font", "font_size", "font_weight", "modules_left", "modules_center",
                          "modules_right"},
                         validator)) {
    return false;
  }

  if (const toml::node* node = keyNode(*main, "position")) {
    const std::optional<std::string> value = readString(*node, "[bar.main]", "position", validator);
    if (!value) {
      return false;
    }
    if (*value == "top") {
      bar.position = BarPosition::Top;
    } else if (*value == "bottom") {
      bar.position = BarPosition::Bottom;
    } else {
      return validator.fail(*node, "[bar.main]: key 'position' must be 'top' or 'bottom'");
    }
  }

  if (const toml::node* node = keyNode(*main, "layer")) {
    const std::optional<std::string> value = readString(*node, "[bar.main]", "layer", validator);
    if (!value) {
      return false;
    }
    if (*value == "top") {
      bar.layer = BarLayer::Top;
    } else if (*value == "bottom") {
      bar.layer = BarLayer::Bottom;
    } else if (*value == "overlay") {
      bar.layer = BarLayer::Overlay;
    } else {
      return validator.fail(*node, "[bar.main]: key 'layer' must be 'top', 'bottom', or 'overlay'");
    }
  }

  if (const toml::node* node = keyNode(*main, "height")) {
    const std::optional<std::int64_t> value = readInteger(*node, "[bar.main]", "height", validator);
    if (!value) {
      return false;
    }
    if (*value < 1 || *value > 1024) {
      return validator.fail(*node, "[bar.main]: key 'height' must be between 1 and 1024");
    }
    bar.height = static_cast<std::uint32_t>(*value);
  }

  if (const toml::node* node = keyNode(*main, "exclusive")) {
    const std::optional<bool> value = readBool(*node, "[bar.main]", "exclusive", validator);
    if (!value) {
      return false;
    }
    bar.exclusive = *value;
  }

  if (const toml::node* node = keyNode(*main, "spacing")) {
    const std::optional<std::int64_t> value =
        readInteger(*node, "[bar.main]", "spacing", validator);
    if (!value) {
      return false;
    }
    if (*value < 0 || *value > 256) {
      return validator.fail(*node, "[bar.main]: key 'spacing' must be between 0 and 256");
    }
    bar.spacing = static_cast<std::uint32_t>(*value);
  }

  if (const toml::node* node = keyNode(*main, "edge_padding")) {
    const std::optional<std::int64_t> value =
        readInteger(*node, "[bar.main]", "edge_padding", validator);
    if (!value) {
      return false;
    }
    if (*value < 0 || *value > 64) {
      return validator.fail(*node, "[bar.main]: key 'edge_padding' must be between 0 and 64");
    }
    bar.edge_padding = static_cast<std::uint32_t>(*value);
  }

  if (const toml::node* node = keyNode(*main, "font")) {
    const std::optional<std::string> value = readString(*node, "[bar.main]", "font", validator);
    if (!value) {
      return false;
    }
    if (value->empty()) {
      return validator.fail(*node, "[bar.main]: key 'font' must not be empty");
    }
    bar.font = *value;
  }

  if (const toml::node* node = keyNode(*main, "font_size")) {
    const std::optional<std::int64_t> value =
        readInteger(*node, "[bar.main]", "font_size", validator);
    if (!value) {
      return false;
    }
    if (*value < 6 || *value > 96) {
      return validator.fail(*node, "[bar.main]: key 'font_size' must be between 6 and 96");
    }
    bar.font_size = static_cast<std::uint32_t>(*value);
  }

  if (const toml::node* node = keyNode(*main, "font_weight")) {
    const std::optional<std::int64_t> value =
        readInteger(*node, "[bar.main]", "font_weight", validator);
    if (!value) {
      return false;
    }
    if (*value < 100 || *value > 900) {
      return validator.fail(*node, "[bar.main]: key 'font_weight' must be between 100 and 900");
    }
    bar.font_weight = static_cast<int>(*value);
  }

  struct ModuleField {
    std::string_view key;
    std::vector<std::string>* target;
  };
  const ModuleField modules[] = {
      {"modules_left", &bar.modules_left},
      {"modules_center", &bar.modules_center},
      {"modules_right", &bar.modules_right},
  };
  for (const ModuleField& field : modules) {
    const toml::node* node = keyNode(*main, field.key);
    if (node == nullptr) {
      continue;
    }
    field.target->clear();
    if (!readStringArray(*node, "[bar.main]", field.key, *field.target, validator)) {
      return false;
    }
  }
  return true;
}

bool validateModules(const Config& config, const toml::node& main_node, Validator& validator) {
  struct Section {
    std::string_view name;
    const std::vector<std::string>* modules;
  };
  const Section sections[] = {
      {"modules_left", &config.bar.modules_left},
      {"modules_center", &config.bar.modules_center},
      {"modules_right", &config.bar.modules_right},
  };

  std::map<std::string, std::string_view> seen;
  for (const Section& section : sections) {
    for (const std::string& name : *section.modules) {
      if (!config.widgets.contains(name)) {
        return validator.fail(main_node, "[bar.main]." + std::string(section.name) +
                                             ": references unknown widget '" + name + "'");
      }
      const auto [iterator, inserted] = seen.emplace(name, section.name);
      if (!inserted) {
        return validator.fail(main_node, "[bar.main]: widget '" + name +
                                             "' is referenced more than once (in " +
                                             std::string(iterator->second) + " and " +
                                             std::string(section.name) + ")");
      }
    }
  }
  return true;
}

Config parseDocument(const toml::table& root, Validator& validator) {
  Config config;

  if (!rejectUnknownKeys(root, "top level", {"bar", "colors", "widget"}, validator)) {
    return config;
  }

  const toml::node* bar_node = keyNode(root, "bar");
  if (bar_node == nullptr) {
    validator.fail("missing required [bar] table");
    return config;
  }
  const toml::table* bar = bar_node->as_table();
  if (bar == nullptr) {
    validator.fail(*bar_node, "[bar] must be a table");
    return config;
  }
  if (!rejectUnknownKeys(*bar, "[bar]", {"main"}, validator)) {
    return config;
  }

  const toml::node* main_node = keyNode(*bar, "main");
  if (main_node == nullptr) {
    validator.fail(*bar_node, "missing required [bar.main] table");
    return config;
  }
  if (!parseBarMain(*main_node, config.bar, validator)) {
    return config;
  }

  if (const toml::node* colors_node = keyNode(root, "colors")) {
    if (!parseColors(*colors_node, config.bar, validator)) {
      return config;
    }
  }

  config.bar.workspace_active = config.bar.workspace_occupied;
  config.bar.workspace_urgent = config.bar.danger;
  config.bar.network_disconnected = config.bar.danger;

  if (const toml::node* widgets_node = keyNode(root, "widget")) {
    if (!parseWidgets(*widgets_node, config, validator)) {
      return config;
    }
  }

  if (!validateModules(config, *main_node, validator)) {
    return config;
  }
  return config;
}

std::optional<std::string> readFile(const std::string& path, std::string& error) {
  std::ifstream file(path, std::ios::binary);
  if (!file) {
    error = "cannot read config file '" + path + "'";
    return std::nullopt;
  }
  std::string text((std::istreambuf_iterator<char>(file)), std::istreambuf_iterator<char>());
  if (file.bad()) {
    error = "cannot read config file '" + path + "'";
    return std::nullopt;
  }
  return text;
}

} // namespace

std::optional<std::string> defaultConfigPath() {
  if (const char* xdg_config_home = std::getenv("XDG_CONFIG_HOME");
      xdg_config_home != nullptr && *xdg_config_home != '\0') {
    return std::string(xdg_config_home) + "/obar/obar.toml";
  }
  if (const char* home = std::getenv("HOME"); home != nullptr && *home != '\0') {
    return std::string(home) + "/.config/obar/obar.toml";
  }
  return std::nullopt;
}

Config defaultConfig() {
  Config config;
  config.bar.modules_left = {"workspaces"};
  config.bar.modules_right = {"network"};

  WidgetConfig workspaces;
  workspaces.name = "workspaces";
  workspaces.type = WidgetType::Workspaces;
  workspaces.padding_left = 0;
  workspaces.padding_right = 0;
  workspaces.margin_right = 0;
  config.widgets.emplace(workspaces.name, workspaces);

  WidgetConfig network;
  network.name = "network";
  network.type = WidgetType::Network;
  config.widgets.emplace(network.name, network);

  return config;
}

ConfigResult parseConfig(std::string_view text, std::string_view source) {
  ConfigResult result;
  try {
    const toml::table root = toml::parse(text, std::string(source));
    Validator validator(source);
    Config config = parseDocument(root, validator);
    if (!validator.ok()) {
      result.error = validator.error();
      return result;
    }
    result.config = std::move(config);
  } catch (const toml::parse_error& error) {
    result.error = formatLocation(source, error.source()) + ": " + std::string(error.description());
  } catch (const std::exception& error) {
    result.error = std::string(source) + ": " + error.what();
  }
  return result;
}

ConfigResult loadConfig(std::optional<std::string> explicit_path) {
  ConfigResult result;

  if (explicit_path) {
    std::error_code error_code;
    const bool exists = fs::exists(*explicit_path, error_code);
    if (error_code) {
      result.error = "cannot access config file '" + *explicit_path + "': " + error_code.message();
      return result;
    }
    if (!exists) {
      result.error = "config file not found: '" + *explicit_path + "'";
      return result;
    }
    std::string read_error;
    std::optional<std::string> text = readFile(*explicit_path, read_error);
    if (!text) {
      result.error = std::move(read_error);
      return result;
    }
    return parseConfig(*text, *explicit_path);
  }

  const std::optional<std::string> path = defaultConfigPath();
  if (!path) {
    result.config = defaultConfig();
    result.used_defaults = true;
    return result;
  }

  std::error_code error_code;
  const bool exists = fs::exists(*path, error_code);
  if (error_code) {
    result.error = "cannot access config file '" + *path + "': " + error_code.message();
    return result;
  }
  if (!exists) {
    result.config = defaultConfig();
    result.used_defaults = true;
    return result;
  }

  std::string read_error;
  std::optional<std::string> text = readFile(*path, read_error);
  if (!text) {
    result.error = std::move(read_error);
    return result;
  }
  return parseConfig(*text, *path);
}

} // namespace obar
