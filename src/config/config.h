#pragma once

#include <cstdint>
#include <map>
#include <optional>
#include <string>
#include <string_view>
#include <vector>

#include "ui/color.h"
#include "ui/theme.h"

namespace obar {

enum class BarPosition { Top, Bottom };
enum class BarLayer { Top, Bottom, Overlay };

struct BarConfig {
  BarPosition position = BarPosition::Bottom;
  BarLayer layer = BarLayer::Top;
  std::uint32_t height = 28;
  bool exclusive = true;
  std::uint32_t spacing = 0;
  std::uint32_t edge_padding = 0;
  std::string font = "Inter";
  std::uint32_t font_size = 11;
  int font_weight = 600;
  std::vector<std::string> modules_left;
  std::vector<std::string> modules_center;
  std::vector<std::string> modules_right;
  Color background = theme::background;
  Color foreground = theme::foreground;
  Color warning = theme::warning;
  Color danger = theme::danger;
  Color charging = theme::charging;
  Color workspace_active_bg = theme::workspace_active_bg;
  Color workspace_active = theme::workspace_occupied;
  Color workspace_occupied = theme::workspace_occupied;
  Color workspace_empty = theme::workspace_empty;
  Color workspace_urgent = theme::danger;
  Color network_disconnected = theme::danger;
};

enum class WidgetType {
  Workspaces,
  Network,
  Clock,
  Cpu,
  Temperature,
  Memory,
  Disk,
  Volume,
  Battery,
  Media,
  Tray
};
enum class WorkspaceBackendType { Auto, Niri, Sway };
enum class WorkspaceScrollAction { None, FocusPrev, FocusNext };

struct WidgetConfig {
  std::string name;
  WidgetType type = WidgetType::Workspaces;
  std::uint32_t padding_left = 6;
  std::uint32_t padding_right = 6;
  std::uint32_t margin_right = 2;
  WorkspaceBackendType workspace_backend = WorkspaceBackendType::Auto;
  std::string workspace_format = "{name}";
  bool show_all_outputs = false;
  WorkspaceScrollAction workspace_scroll_up = WorkspaceScrollAction::None;
  WorkspaceScrollAction workspace_scroll_down = WorkspaceScrollAction::None;
  std::string format_wifi = "wifi {essid}";
  std::string format_ethernet = "eth {ifname}";
  std::string format_disconnected = "wifi --";
  std::uint32_t network_interval = 3;
  std::string clock_format = "{:%H:%M}";
  std::string clock_format_alt = "{:%a, %d %b %Y}";
  bool clock_tooltip = false;
  std::string cpu_format = "cpu {usage}%";
  std::uint32_t cpu_interval = 2;
  int cpu_critical_threshold = 92;
  std::string temperature_format = "{temperatureC}°C";
  std::uint32_t temperature_interval = 5;
  int temperature_thermal_zone = -1;
  int temperature_critical_threshold = 85;
  std::string memory_format = "mem {used:0.1f}gb";
  std::uint32_t memory_interval = 2;
  std::string disk_format = "disk {percentage_used}%";
  std::string disk_path = "/";
  std::uint32_t disk_interval = 30;
  std::string volume_format = "vol {volume}%";
  std::string volume_format_muted = "vol muted";
  int volume_scroll_step = 5;
  std::string battery_format = "bat {capacity}%";
  std::string battery_format_charging = "bat {capacity}%";
  std::string battery_format_discharging = "bat {capacity}%";
  std::string battery_format_plugged = "bat {capacity}%";
  std::uint32_t battery_interval = 5;
  int battery_warning_threshold = 20;
  int battery_critical_threshold = 10;
  std::string media_format = "{artist} • {title}";
  std::string media_format_paused = "{artist} • {title}";
  std::string media_format_stopped;
  std::uint32_t media_max_length = 0;
  std::uint32_t tray_icon_size = 12;
  std::uint32_t tray_spacing = 4;
  bool tray_drawer = false;
};

struct Config {
  BarConfig bar;
  std::map<std::string, WidgetConfig> widgets;
};

struct ConfigResult {
  std::optional<Config> config;
  std::string error;
  bool used_defaults = false;

  [[nodiscard]] bool ok() const {
    return config.has_value();
  }
};

[[nodiscard]] std::optional<std::string> defaultConfigPath();
[[nodiscard]] Config defaultConfig();
[[nodiscard]] ConfigResult loadConfig(std::optional<std::string> explicit_path = std::nullopt);
[[nodiscard]] ConfigResult parseConfig(std::string_view text, std::string_view source);

} // namespace obar
