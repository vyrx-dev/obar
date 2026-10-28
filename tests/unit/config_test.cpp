#include <algorithm>
#include <cstdio>
#include <cstdlib>
#include <filesystem>
#include <optional>
#include <string>
#include <string_view>
#include <vector>

#include "config/config.h"
#include "ui/theme.h"

namespace {

int failures = 0;

void expect(bool condition, const char* message) {
  if (!condition) {
    std::fprintf(stderr, "FAIL: %s\n", message);
    ++failures;
  }
}

bool contains(std::string_view text, std::string_view needle) {
  return text.find(needle) != std::string_view::npos;
}

void expectError(std::string_view text, std::string_view needle, const char* message) {
  const obar::ConfigResult result = obar::parseConfig(text, "test.toml");
  const bool passed = !result.config && contains(result.error, needle);
  expect(passed, message);
  if (!passed) {
    std::fprintf(stderr, "  error was: %s\n", result.error.c_str());
  }
}

constexpr std::string_view kValidConfig = R"TOML(
[bar.main]
position = "bottom"
layer = "top"
height = 28
exclusive = true
spacing = 0
font = "Inter"
font_size = 11
modules_left = ["workspaces"]
modules_center = []
modules_right = ["network"]

[colors]
background = "#121212"
foreground = "#d0d0d0"
warning = "#7a8b6e"
danger = "#6b3a3a"
charging = "#8fa3ad"
workspace_active_bg = "#333333"
workspace_occupied = "#a0a0a0"
workspace_empty = "#505050"

[widget.workspaces]
type = "workspaces"
backend = "auto"
format = "{name}"
show_all_outputs = false
click = "activate"
scroll_up = "focus-prev"
scroll_down = "focus-next"

[widget.network]
type = "network"
format_wifi = "wifi {essid}"
format_ethernet = "eth {ifname}"
format_disconnected = "wifi --"
interval = 3
)TOML";

} // namespace

int main() {
  {
    const obar::ConfigResult result = obar::parseConfig(kValidConfig, "test.toml");
    expect(result.ok(), "valid runnable config parses");
    expect(!result.used_defaults, "parsed config does not use defaults");
    if (result.config) {
      const obar::Config& config = *result.config;
      expect(config.bar.position == obar::BarPosition::Bottom, "valid position");
      expect(config.bar.layer == obar::BarLayer::Top, "valid layer");
      expect(config.bar.height == 28, "valid height");
      expect(config.bar.exclusive, "valid exclusive");
      expect(config.bar.spacing == 0, "valid spacing");
      expect(config.bar.edge_padding == 0, "valid default edge padding");
      expect(config.bar.font == "Inter", "valid font");
      expect(config.bar.font_size == 11, "valid font size");
      expect(config.bar.font_weight == 600, "valid default font weight");
      expect(config.bar.modules_left.size() == 1 && config.bar.modules_left[0] == "workspaces",
             "valid left module");
      expect(config.bar.modules_center.empty(), "valid center modules");
      expect(config.bar.modules_right.size() == 1 && config.bar.modules_right[0] == "network",
             "valid right module");
      expect(config.widgets.size() == 2, "valid widget count");
      const auto workspaces = config.widgets.find("workspaces");
      const auto network = config.widgets.find("network");
      expect(workspaces != config.widgets.end() &&
                 workspaces->second.type == obar::WidgetType::Workspaces,
             "workspaces widget type");
      if (workspaces != config.widgets.end()) {
        expect(workspaces->second.workspace_scroll_up == obar::WorkspaceScrollAction::FocusPrev,
               "workspace scroll_up action");
        expect(workspaces->second.workspace_scroll_down == obar::WorkspaceScrollAction::FocusNext,
               "workspace scroll_down action");
      }
      expect(network != config.widgets.end() && network->second.type == obar::WidgetType::Network,
             "network widget type");
      if (network != config.widgets.end()) {
        expect(network->second.network_interval == 3, "network interval");
        expect(network->second.format_wifi == "wifi {essid}", "network wifi format");
        expect(network->second.format_ethernet == "eth {ifname}", "network ethernet format");
        expect(network->second.format_disconnected == "wifi --", "network disconnected format");
      }
    }
  }

  {
    const obar::Config config = obar::defaultConfig();
    expect(config.bar.modules_left.size() == 1 && config.bar.modules_left[0] == "workspaces",
           "default left module");
    expect(config.bar.modules_center.empty(), "default center modules");
    expect(config.bar.modules_right.size() == 1 && config.bar.modules_right[0] == "network",
           "default right module");
    expect(config.bar.height == 28, "default height");
    expect(config.bar.position == obar::BarPosition::Bottom, "default position");
    expect(config.bar.edge_padding == 0, "default edge padding");
    expect(config.bar.font_weight == 600, "default font weight is 600");
    expect(config.widgets.contains("workspaces"), "default workspaces widget");
    expect(config.widgets.contains("network"), "default network widget");
    if (config.widgets.contains("workspaces")) {
      expect(config.widgets.at("workspaces").padding_left == 0,
             "default workspaces left padding is zero");
      expect(config.widgets.at("workspaces").padding_right == 0,
             "default workspaces right padding is zero");
      expect(config.widgets.at("workspaces").margin_right == 0,
             "default workspaces margin is zero");
    }
    if (config.widgets.contains("network")) {
      expect(config.widgets.at("network").padding_left == 6, "default network left padding");
      expect(config.widgets.at("network").padding_right == 6, "default network right padding");
      expect(config.widgets.at("network").margin_right == 2, "default network margin");
    }
  }

  {
    const obar::ConfigResult result = obar::parseConfig(
        R"TOML(
[bar.main]
modules_left = ["network", "workspaces"]

[widget.workspaces]
type = "workspaces"

[widget.network]
type = "network"
)TOML",
        "test.toml");
    expect(result.ok(), "module order config parses");
    if (result.config) {
      expect(result.config->bar.modules_left.size() == 2, "module order size");
      expect(result.config->bar.modules_left[0] == "network", "module order first");
      expect(result.config->bar.modules_left[1] == "workspaces", "module order second");
    }
  }

  {
    const obar::ConfigResult result = obar::parseConfig(
        R"TOML(
[bar.main]
position = "top"
layer = "overlay"
height = 32
exclusive = false
spacing = 5
edge_padding = 12
font = "Sans Serif"
font_size = 13
modules_left = ["workspaces"]
modules_center = []
modules_right = ["network"]

[widget.workspaces]
type = "workspaces"

[widget.network]
type = "network"
)TOML",
        "test.toml");
    expect(result.ok(), "all bar values config parses");
    if (result.config) {
      expect(result.config->bar.position == obar::BarPosition::Top, "all bar position");
      expect(result.config->bar.layer == obar::BarLayer::Overlay, "all bar layer");
      expect(result.config->bar.height == 32, "all bar height");
      expect(!result.config->bar.exclusive, "all bar exclusive");
      expect(result.config->bar.spacing == 5, "all bar spacing");
      expect(result.config->bar.edge_padding == 12, "all bar edge padding");
      expect(result.config->bar.font == "Sans Serif", "all bar font");
      expect(result.config->bar.font_size == 13, "all bar font size");
    }
  }

  {
    const obar::ConfigResult semibold =
        obar::parseConfig("[bar.main]\nfont_weight = 600\n", "test.toml");
    expect(semibold.ok(), "explicit font weight 600 parses");
    if (semibold.config) {
      expect(semibold.config->bar.font_weight == 600, "explicit font weight 600 stored");
    }

    const obar::ConfigResult regular =
        obar::parseConfig("[bar.main]\nfont_weight = 400\n", "test.toml");
    expect(regular.ok(), "explicit font weight 400 parses");
    if (regular.config) {
      expect(regular.config->bar.font_weight == 400, "explicit font weight 400 stored");
    }
  }

  {
    const obar::ConfigResult defaults = obar::parseConfig(
        "[bar.main]\nmodules_left = []\nmodules_center = []\nmodules_right = []\n", "test.toml");
    expect(defaults.ok(), "color defaults config parses");
    if (defaults.config) {
      expect(defaults.config->bar.background.r == obar::theme::background.r &&
                 defaults.config->bar.background.g == obar::theme::background.g &&
                 defaults.config->bar.background.b == obar::theme::background.b &&
                 defaults.config->bar.background.a == obar::theme::background.a,
             "default background color");
      expect(defaults.config->bar.network_disconnected.r == obar::theme::danger.r,
             "default network disconnected color");
    }
  }

  {
    const obar::ConfigResult result = obar::parseConfig(
        R"TOML(
[bar.main]
modules_left = []

[colors]
background = "#010203"
foreground = "#04050678"
danger = "#0a0b0c"
)TOML",
        "test.toml");
    expect(result.ok(), "6 and 8 digit colors parse");
    if (result.config) {
      const obar::BarConfig& bar = result.config->bar;
      expect(bar.background.r == 1 && bar.background.g == 2 && bar.background.b == 3 &&
                 bar.background.a == 255,
             "6 digit color channels");
      expect(bar.foreground.r == 4 && bar.foreground.g == 5 && bar.foreground.b == 6 &&
                 bar.foreground.a == 0x78,
             "8 digit color channels");
      expect(bar.network_disconnected.r == 0x0a && bar.workspace_urgent.r == 0x0a,
             "danger propagates to derived colors");
    }
  }

  expectError("[bar.main]\nunknown_key = 1\n", "unknown key 'unknown_key'",
              "unknown bar key rejected");
  expectError("[bar]\n", "missing required [bar.main] table", "missing bar.main rejected");
  expectError("[bar.main]\nheight = \"28\"\n", "key 'height' must be an integer",
              "wrong key type rejected");
  expectError("[bar.main]\nfont = \"\"\n", "key 'font' must not be empty", "empty font rejected");
  expectError("[bar.main]\nheight = \"28\n", "test.toml:2:", "TOML parse error has a location");
  expectError("[bar.main]\n[colors]\nunknown_color = \"#000000\"\n", "unknown key 'unknown_color'",
              "unknown color key rejected");
  expectError("[bar.main]\n[widget.workspaces]\ntype = \"workspaces\"\nbogus = true\n",
              "unknown key 'bogus'", "unknown workspaces key rejected");
  expectError("[bar.main]\n[widget.workspaces]\ntype = \"workspaces\"\nclick = \"toggle\"\n",
              "key 'click' only supports the value", "bad workspace click rejected");
  expectError(
      "[bar.main]\n[widget.workspaces]\ntype = \"workspaces\"\nscroll_up = \"focus-next\"\n",
      "key 'scroll_up' only supports", "bad workspace scroll_up rejected");
  expectError("[bar.main]\n[widget.workspaces]\ntype = \"workspaces\"\nscroll_down = \"none\"\n",
              "key 'scroll_down' only supports", "bad workspace scroll_down rejected");
  expectError("[bar.main]\n[widget.network]\ntype = \"network\"\ntooltip = true\n",
              "unknown key 'tooltip'", "unknown network key rejected");
  expectError("[bar.main]\nposition = \"left\"\n", "'position' must be 'top' or 'bottom'",
              "bad position rejected");
  expectError("[bar.main]\nlayer = \"middle\"\n", "'layer' must be 'top', 'bottom', or 'overlay'",
              "bad layer rejected");
  expectError("[bar.main]\nheight = 0\n", "'height' must be between 1 and 1024",
              "bad height rejected");
  expectError("[bar.main]\nspacing = 257\n", "'spacing' must be between 0 and 256",
              "bad spacing rejected");
  expectError("[bar.main]\nedge_padding = 65\n", "'edge_padding' must be between 0 and 64",
              "large edge padding rejected");
  expectError("[bar.main]\nedge_padding = -1\n", "'edge_padding' must be between 0 and 64",
              "negative edge padding rejected");
  expectError("[bar.main]\n[widget.network]\ntype = \"network\"\npadding = 65\n",
              "'padding' must be between 0 and 64", "large widget padding rejected");
  expectError("[bar.main]\n[widget.network]\ntype = \"network\"\nmargin = -1\n",
              "'margin' must be between 0 and 64", "negative widget margin rejected");
  expectError("[bar.main]\n[widget.cpu]\ntype = \"cpu\"\npadding = \"6\"\n",
              "key 'padding' must be an integer", "string widget padding rejected");
  expectError("[bar.main]\n[widget.network]\ntype = \"network\"\npadding_left = 65\n",
              "'padding_left' must be between 0 and 64", "large widget left padding rejected");
  expectError("[bar.main]\n[widget.network]\ntype = \"network\"\npadding_right = -1\n",
              "'padding_right' must be between 0 and 64", "negative widget right padding rejected");
  expectError("[bar.main]\n[widget.cpu]\ntype = \"cpu\"\npadding_right = \"6\"\n",
              "key 'padding_right' must be an integer", "string widget right padding rejected");
  expectError("[bar.main]\nfont_size = 5\n", "'font_size' must be between 6 and 96",
              "bad font size rejected");
  expectError("[bar.main]\nfont_weight = 99\n", "'font_weight' must be between 100 and 900",
              "low font weight rejected");
  expectError("[bar.main]\nfont_weight = 901\n", "'font_weight' must be between 100 and 900",
              "high font weight rejected");
  expectError("[bar.main]\nfont_weight = \"600\"\n", "key 'font_weight' must be an integer",
              "string font weight rejected");
  expectError("[bar.main]\n[colors]\nbackground = \"#12345\"\n", "must be #rrggbb or #rrggbbaa",
              "bad color rejected");
  expectError("[bar.main]\nmodules_left = [\"missing\"]\n", "references unknown widget 'missing'",
              "missing widget reference rejected");
  expectError("[bar.main]\nmodules_left = [\"workspaces\"]\nmodules_right = [\"workspaces\"]\n"
              "[widget.workspaces]\ntype = \"workspaces\"\n",
              "referenced more than once", "duplicate module reference rejected");
  expectError("[bar.main]\n[widget.custom]\ntype = \"custom\"\n",
              "supported types are 'workspaces', 'network', 'clock', 'cpu', 'temperature', "
              "'memory', 'disk', 'volume', 'battery', 'media', and 'tray'",
              "unsupported widget type rejected");
  expectError("[bar.main]\n[widget.cpu]\ntype = \"cpu\"\ntooltip = true\n", "unknown key 'tooltip'",
              "unknown cpu key rejected");
  expectError("[bar.main]\n[widget.cpu]\ntype = \"cpu\"\nformat = \"cpu {id}\"\n",
              "unknown template key 'id'", "bad cpu format token rejected");
  expectError("[bar.main]\n[widget.cpu]\ntype = \"cpu\"\ninterval = 0\n",
              "'interval' must be between 1 and 3600", "bad cpu interval rejected");
  expectError("[bar.main]\n[widget.cpu]\ntype = \"cpu\"\ncritical_threshold = 101\n",
              "'critical_threshold' must be between 0 and 100",
              "bad cpu critical threshold rejected");
  expectError("[bar.main]\n[widget.temperature]\ntype = \"temperature\"\nthermal_zone = -2\n",
              "'thermal_zone' must be between -1 and 64", "bad thermal zone rejected");
  expectError("[bar.main]\n[widget.temperature]\ntype = \"temperature\"\nformat = \"{usage}\"\n",
              "unknown template key 'usage'", "bad temperature format token rejected");
  expectError("[bar.main]\n[widget.memory]\ntype = \"memory\"\nformat = \"{free}\"\n",
              "unknown template key 'free'", "bad memory format token rejected");
  expectError("[bar.main]\n[widget.memory]\ntype = \"memory\"\nformat = \"{used:1.2f}\"\n",
              "invalid format spec", "bad memory format spec rejected");
  expectError("[bar.main]\n[widget.disk]\ntype = \"disk\"\npath = \"\"\n",
              "key 'path' must not be empty", "empty disk path rejected");
  expectError("[bar.main]\n[widget.disk]\ntype = \"disk\"\ntooltip = true\n",
              "unknown key 'tooltip'", "unknown disk key rejected");
  expectError("[bar.main]\n[widget.workspaces]\ntype = \"workspaces\"\nbackend = \"hyprland\"\n",
              "must be 'auto', 'niri', or 'sway'", "invalid workspace backend rejected");
  {
    const obar::ConfigResult result = obar::parseConfig(
        "[bar.main]\n[widget.workspaces]\ntype = \"workspaces\"\nshow_all_outputs = true\n",
        "test.toml");
    expect(result.ok(), "show_all_outputs true parses");
    if (result.config) {
      const auto iterator = result.config->widgets.find("workspaces");
      expect(iterator != result.config->widgets.end() && iterator->second.show_all_outputs,
             "show_all_outputs true is retained");
    }
  }
  expectError("[bar.main]\n[widget.network]\ntype = \"network\"\ninterval = 0\n",
              "'interval' must be between 1 and 3600", "bad network interval rejected");
  expectError("[bar.main]\n[widget.network]\ntype = \"network\"\nformat_wifi = \"wifi {ifname}\"\n",
              "unknown token '{ifname}'", "bad wifi format token rejected");
  expectError(
      "[bar.main]\n[widget.network]\ntype = \"network\"\nformat_disconnected = \"{essid}\"\n",
      "supports no tokens", "token in disconnected format rejected");
  expectError("[bar.main]\n[widget.workspaces]\ntype = \"workspaces\"\nformat = \"{id}\"\n",
              "only supports the value", "bad workspaces format rejected");

  {
    const obar::ConfigResult result = obar::parseConfig(
        "[bar.main]\n[widget.workspaces]\ntype = \"workspaces\"\nbackend = \"niri\"\n",
        "test.toml");
    expect(result.ok(), "niri backend parses");
    if (result.config) {
      const auto workspaces = result.config->widgets.find("workspaces");
      expect(workspaces != result.config->widgets.end() &&
                 workspaces->second.workspace_backend == obar::WorkspaceBackendType::Niri,
             "niri backend selected");
    }
  }

  {
    const obar::ConfigResult result = obar::parseConfig(
        R"TOML(
[bar.main]
modules_right = ["clock"]

[widget.clock]
type = "clock"
format = "{:%H:%M}"
format_alt = "{:%a, %d %b %Y}"
tooltip = false
)TOML",
        "test.toml");
    expect(result.ok(), "clock config parses");
    if (result.config) {
      const auto clock = result.config->widgets.find("clock");
      expect(clock != result.config->widgets.end() && clock->second.type == obar::WidgetType::Clock,
             "clock widget type");
      if (clock != result.config->widgets.end()) {
        expect(clock->second.clock_format == "{:%H:%M}", "clock format");
        expect(clock->second.clock_format_alt == "{:%a, %d %b %Y}", "clock format_alt");
        expect(!clock->second.clock_tooltip, "clock tooltip false");
      }
    }
  }

  {
    const obar::ConfigResult result = obar::parseConfig(
        R"TOML(
[bar.main]
edge_padding = 4
modules_left = ["workspaces"]
modules_right = ["network", "cpu"]

[widget.workspaces]
type = "workspaces"

[widget.network]
type = "network"
padding = 9
margin = 3

[widget.cpu]
type = "cpu"
padding_left = 4
padding_right = 8
margin = 1
)TOML",
        "test.toml");
    expect(result.ok(), "custom widget spacing config parses");
    if (result.config) {
      const auto workspaces = result.config->widgets.find("workspaces");
      const auto network = result.config->widgets.find("network");
      const auto cpu = result.config->widgets.find("cpu");
      expect(result.config->bar.edge_padding == 4, "custom bar edge padding");
      expect(workspaces != result.config->widgets.end() && workspaces->second.padding_left == 0 &&
                 workspaces->second.padding_right == 0 && workspaces->second.margin_right == 0,
             "workspaces spacing defaults to zero");
      expect(network != result.config->widgets.end() && network->second.padding_left == 9 &&
                 network->second.padding_right == 9 && network->second.margin_right == 3,
             "custom network padding shorthand and margin");
      expect(cpu != result.config->widgets.end() && cpu->second.padding_left == 4 &&
                 cpu->second.padding_right == 8 && cpu->second.margin_right == 1,
             "custom cpu per-edge padding and margin");
    }
  }

  {
    const obar::ConfigResult result = obar::parseConfig(
        R"TOML(
[bar.main]
modules_right = ["cpu"]

[widget.cpu]
type = "cpu"
padding_left = 4
padding = 9
padding_right = 7
)TOML",
        "test.toml");
    expect(result.ok(), "padding shorthand with per-edge overrides parses");
    if (result.config) {
      const auto cpu = result.config->widgets.find("cpu");
      expect(cpu != result.config->widgets.end() && cpu->second.padding_left == 4,
             "padding_left overrides padding regardless of TOML order");
      expect(cpu != result.config->widgets.end() && cpu->second.padding_right == 7,
             "padding_right overrides padding regardless of TOML order");
      expect(cpu != result.config->widgets.end() && cpu->second.margin_right == 2,
             "margin keeps its default when omitted");
    }
  }

  {
    const obar::WidgetConfig clock;
    expect(clock.padding_left == 6, "default widget left padding");
    expect(clock.padding_right == 6, "default widget right padding");
    expect(clock.margin_right == 2, "default widget margin");
    expect(clock.clock_format == "{:%H:%M}", "default clock format");
    expect(clock.clock_format_alt == "{:%a, %d %b %Y}", "default clock format_alt");
    expect(!clock.clock_tooltip, "default clock tooltip off");
    expect(clock.cpu_format == "cpu {usage}%", "default cpu format");
    expect(clock.cpu_interval == 2, "default cpu interval");
    expect(clock.cpu_critical_threshold == 92, "default cpu critical threshold");
    expect(clock.temperature_format == "{temperatureC}°C", "default temperature format");
    expect(clock.temperature_interval == 5, "default temperature interval");
    expect(clock.temperature_thermal_zone == -1, "default temperature thermal zone");
    expect(clock.temperature_critical_threshold == 85, "default temperature threshold");
    expect(clock.memory_format == "mem {used:0.1f}gb", "default memory format");
    expect(clock.memory_interval == 2, "default memory interval");
    expect(clock.disk_format == "disk {percentage_used}%", "default disk format");
    expect(clock.disk_path == "/", "default disk path");
    expect(clock.disk_interval == 30, "default disk interval");
    expect(clock.volume_format == "vol {volume}%", "default volume format");
    expect(clock.volume_format_muted == "vol muted", "default volume muted format");
    expect(clock.volume_scroll_step == 5, "default volume scroll step");
    expect(clock.battery_format == "bat {capacity}%", "default battery format");
    expect(clock.battery_format_charging == "bat {capacity}%", "default battery charging format");
    expect(clock.battery_format_discharging == "bat {capacity}%",
           "default battery discharging format");
    expect(clock.battery_format_plugged == "bat {capacity}%", "default battery plugged format");
    expect(clock.battery_interval == 5, "default battery interval");
    expect(clock.battery_warning_threshold == 20, "default battery warning threshold");
    expect(clock.battery_critical_threshold == 10, "default battery critical threshold");
    expect(clock.media_format == "{artist} • {title}", "default media format");
    expect(clock.media_format_paused == "{artist} • {title}", "default media paused format");
    expect(clock.media_format_stopped.empty(), "default media stopped format is empty");
    expect(clock.media_max_length == 0, "default media max length is unlimited");
    expect(clock.tray_icon_size == 12, "default tray icon size");
    expect(clock.tray_spacing == 4, "default tray spacing");
    expect(!clock.tray_drawer, "default tray drawer off");
  }

  {
    const obar::ConfigResult result = obar::parseConfig(
        R"TOML(
[bar.main]
modules_left = ["cpu"]
modules_center = ["temperature"]
modules_right = ["memory", "disk"]

[widget.cpu]
type = "cpu"
format = "cpu {usage}%"
interval = 4
critical_threshold = 80

[widget.temperature]
type = "temperature"
format = "{temperatureC}°C"
interval = 6
thermal_zone = 2
critical_threshold = 75

[widget.memory]
type = "memory"
format = "mem {used:0.2f}/{total:0.1f}gb"
interval = 3

[widget.disk]
type = "disk"
format = "disk {percentage_used}% {used:0.1f}/{total:0.1f}"
path = "/home"
interval = 45
)TOML",
        "test.toml");
    expect(result.ok(), "system widget config parses");
    if (result.config) {
      const auto cpu = result.config->widgets.find("cpu");
      const auto temperature = result.config->widgets.find("temperature");
      const auto memory = result.config->widgets.find("memory");
      const auto disk = result.config->widgets.find("disk");
      expect(cpu != result.config->widgets.end() && cpu->second.type == obar::WidgetType::Cpu,
             "cpu widget type");
      if (cpu != result.config->widgets.end()) {
        expect(cpu->second.cpu_format == "cpu {usage}%", "cpu format");
        expect(cpu->second.cpu_interval == 4, "cpu interval");
        expect(cpu->second.cpu_critical_threshold == 80, "cpu critical threshold");
      }
      expect(temperature != result.config->widgets.end() &&
                 temperature->second.type == obar::WidgetType::Temperature,
             "temperature widget type");
      if (temperature != result.config->widgets.end()) {
        expect(temperature->second.temperature_format == "{temperatureC}°C", "temperature format");
        expect(temperature->second.temperature_interval == 6, "temperature interval");
        expect(temperature->second.temperature_thermal_zone == 2, "temperature thermal zone");
        expect(temperature->second.temperature_critical_threshold == 75,
               "temperature critical threshold");
      }
      expect(memory != result.config->widgets.end() &&
                 memory->second.type == obar::WidgetType::Memory,
             "memory widget type");
      if (memory != result.config->widgets.end()) {
        expect(memory->second.memory_format == "mem {used:0.2f}/{total:0.1f}gb", "memory format");
        expect(memory->second.memory_interval == 3, "memory interval");
      }
      expect(disk != result.config->widgets.end() && disk->second.type == obar::WidgetType::Disk,
             "disk widget type");
      if (disk != result.config->widgets.end()) {
        expect(disk->second.disk_format == "disk {percentage_used}% {used:0.1f}/{total:0.1f}",
               "disk format");
        expect(disk->second.disk_path == "/home", "disk path");
        expect(disk->second.disk_interval == 45, "disk interval");
      }
    }
  }

  {
    const obar::ConfigResult result = obar::parseConfig(
        R"TOML(
[bar.main]
modules_right = ["volume"]

[widget.volume]
type = "volume"
format = "vol {volume}%"
format_muted = "muted {muted}"
scroll_step = 10
)TOML",
        "test.toml");
    expect(result.ok(), "volume config parses");
    if (result.config) {
      const auto volume = result.config->widgets.find("volume");
      expect(volume != result.config->widgets.end() &&
                 volume->second.type == obar::WidgetType::Volume,
             "volume widget type");
      if (volume != result.config->widgets.end()) {
        expect(volume->second.volume_format == "vol {volume}%", "volume format");
        expect(volume->second.volume_format_muted == "muted {muted}", "volume muted format");
        expect(volume->second.volume_scroll_step == 10, "volume scroll step");
      }
    }
  }

  {
    const obar::ConfigResult result = obar::parseConfig(
        R"TOML(
[bar.main]
modules_right = ["battery"]

[widget.battery]
type = "battery"
format = "bat {capacity}%"
format_charging = "chg {capacity}% {power:0.2f}W"
format_discharging = "dis {capacity}% {power:0.1f}W"
format_plugged = "plug {capacity}% {state}"
interval = 7
warning_threshold = 25
critical_threshold = 8
)TOML",
        "test.toml");
    expect(result.ok(), "battery config parses");
    if (result.config) {
      const auto battery = result.config->widgets.find("battery");
      expect(battery != result.config->widgets.end() &&
                 battery->second.type == obar::WidgetType::Battery,
             "battery widget type");
      if (battery != result.config->widgets.end()) {
        expect(battery->second.battery_format == "bat {capacity}%", "battery format");
        expect(battery->second.battery_format_charging == "chg {capacity}% {power:0.2f}W",
               "battery charging format");
        expect(battery->second.battery_format_discharging == "dis {capacity}% {power:0.1f}W",
               "battery discharging format");
        expect(battery->second.battery_format_plugged == "plug {capacity}% {state}",
               "battery plugged format");
        expect(battery->second.battery_interval == 7, "battery interval");
        expect(battery->second.battery_warning_threshold == 25, "battery warning threshold");
        expect(battery->second.battery_critical_threshold == 8, "battery critical threshold");
      }
    }
  }

  {
    const obar::ConfigResult result = obar::parseConfig(
        R"TOML(
[bar.main]
modules_center = ["media"]

[widget.media]
type = "media"
format = "{player}: {artist} - {title}"
format_paused = "paused {title}"
format_stopped = "{status}"
max_length = 42
padding_left = 3
padding_right = 7
margin = 1
)TOML",
        "test.toml");
    expect(result.ok(), "media config parses");
    if (result.config) {
      const auto media = result.config->widgets.find("media");
      expect(media != result.config->widgets.end() && media->second.type == obar::WidgetType::Media,
             "media widget type");
      if (media != result.config->widgets.end()) {
        expect(media->second.media_format == "{player}: {artist} - {title}", "media format");
        expect(media->second.media_format_paused == "paused {title}", "media paused format");
        expect(media->second.media_format_stopped == "{status}", "media stopped format");
        expect(media->second.media_max_length == 42, "media max length");
        expect(media->second.padding_left == 3 && media->second.padding_right == 7 &&
                   media->second.margin_right == 1,
               "media per-edge spacing");
      }
    }
  }

  {
    const obar::ConfigResult result = obar::parseConfig(
        R"TOML(
[bar.main]
modules_right = ["tray"]

[widget.tray]
type = "tray"
icon_size = 16
spacing = 2
drawer = false
padding = 4
)TOML",
        "test.toml");
    expect(result.ok(), "tray config parses");
    if (result.config) {
      const auto tray = result.config->widgets.find("tray");
      expect(tray != result.config->widgets.end() && tray->second.type == obar::WidgetType::Tray,
             "tray widget type");
      if (tray != result.config->widgets.end()) {
        expect(tray->second.tray_icon_size == 16, "tray icon size");
        expect(tray->second.tray_spacing == 2, "tray spacing");
        expect(!tray->second.tray_drawer, "tray drawer false");
        expect(tray->second.padding_left == 4 && tray->second.padding_right == 4,
               "tray padding shorthand");
      }
    }
  }

  expectError("[bar.main]\n[widget.tray]\ntype = \"tray\"\nicon_size = 3\n",
              "'icon_size' must be between 4 and 64", "small tray icon size rejected");
  expectError("[bar.main]\n[widget.tray]\ntype = \"tray\"\nicon_size = 65\n",
              "'icon_size' must be between 4 and 64", "large tray icon size rejected");
  expectError("[bar.main]\n[widget.tray]\ntype = \"tray\"\nspacing = -1\n",
              "'spacing' must be between 0 and 64", "negative tray spacing rejected");
  expectError("[bar.main]\n[widget.tray]\ntype = \"tray\"\nspacing = 65\n",
              "'spacing' must be between 0 and 64", "large tray spacing rejected");
  expectError("[bar.main]\n[widget.tray]\ntype = \"tray\"\ndrawer = true\n",
              "drawer = true is not implemented yet", "tray drawer true rejected");
  expectError("[bar.main]\n[widget.tray]\ntype = \"tray\"\nright_click = \"menu\"\n",
              "unknown key 'right_click'", "tray right click rejected");
  expectError("[bar.main]\n[widget.tray]\ntype = \"tray\"\nmenu = \"auto\"\n", "unknown key 'menu'",
              "tray menu key rejected");
  expectError("[bar.main]\n[widget.tray]\ntype = \"tray\"\nhide_passive = true\n",
              "unknown key 'hide_passive'", "tray hide passive key rejected");

  expectError("[bar.main]\n[widget.media]\ntype = \"media\"\nformat = \"{artist} {unknown}\"\n",
              "unknown token '{unknown}'", "bad media format token rejected");
  expectError("[bar.main]\n[widget.media]\ntype = \"media\"\nformat_paused = \"{artist\"\n",
              "unmatched '{'", "unterminated media format rejected");
  expectError("[bar.main]\n[widget.media]\ntype = \"media\"\nformat_stopped = \"}\"\n",
              "unmatched '}'", "stray media brace rejected");
  expectError("[bar.main]\n[widget.media]\ntype = \"media\"\nmax_length = -1\n",
              "'max_length' must be between 0 and 256", "negative media max length rejected");
  expectError("[bar.main]\n[widget.media]\ntype = \"media\"\nmax_length = 257\n",
              "'max_length' must be between 0 and 256", "large media max length rejected");
  expectError("[bar.main]\n[widget.media]\ntype = \"media\"\nmax_length = \"55\"\n",
              "key 'max_length' must be an integer", "string media max length rejected");
  expectError("[bar.main]\n[widget.media]\ntype = \"media\"\nclick = \"playerctl play-pause\"\n",
              "unknown key 'click'", "unsupported media click rejected");
  expectError("[bar.main]\n[widget.media]\ntype = \"media\"\nright_click = \"playerctl next\"\n",
              "unknown key 'right_click'", "unsupported media right click rejected");
  expectError("[bar.main]\n[widget.media]\ntype = \"media\"\npaused_opacity = 0.4\n",
              "unknown key 'paused_opacity'", "unsupported media opacity rejected");

  expectError("[bar.main]\n[widget.battery]\ntype = \"battery\"\nformat = \"{level}\"\n",
              "unknown template key 'level'", "bad battery format token rejected");
  expectError("[bar.main]\n[widget.battery]\ntype = \"battery\"\ninterval = 0\n",
              "'interval' must be between 1 and 3600", "bad battery interval rejected");
  expectError("[bar.main]\n[widget.battery]\ntype = \"battery\"\n"
              "warning_threshold = 10\ncritical_threshold = 20\n",
              "critical_threshold must be less than or equal to warning_threshold",
              "battery critical above warning rejected");
  expectError("[bar.main]\n[widget.battery]\ntype = \"battery\"\nclick = \"menu\"\n",
              "unknown key 'click'", "unsupported battery click rejected");
  expectError("[bar.main]\n[widget.battery]\ntype = \"battery\"\ntooltip = true\n",
              "unknown key 'tooltip'", "unsupported battery tooltip rejected");
  expectError("[bar.main]\n[widget.battery]\ntype = \"battery\"\n[widget.battery.states]\n"
              "warning = 20\n",
              "unknown key 'states'", "battery states table rejected");

  expectError("[bar.main]\n[widget.volume]\ntype = \"volume\"\nformat = \"{level}\"\n",
              "unknown token '{level}'", "bad volume format token rejected");
  expectError("[bar.main]\n[widget.volume]\ntype = \"volume\"\nformat_muted = \"{volume\"\n",
              "unmatched '{'", "unterminated volume muted format rejected");
  expectError("[bar.main]\n[widget.volume]\ntype = \"volume\"\nscroll_step = 0\n",
              "'scroll_step' must be between 1 and 100", "bad volume scroll step rejected");
  expectError("[bar.main]\n[widget.volume]\ntype = \"volume\"\nscroll_step = 101\n",
              "'scroll_step' must be between 1 and 100", "large volume scroll step rejected");
  expectError("[bar.main]\n[widget.volume]\ntype = \"volume\"\nclick = \"toggle-mute\"\n",
              "unknown key 'click'", "unsupported volume click rejected");
  expectError("[bar.main]\n[widget.volume]\ntype = \"volume\"\nformat = \"volume }\"\n",
              "unmatched '}'", "stray volume format brace rejected");

  expectError("[bar.main]\n[widget.clock]\ntype = \"clock\"\ntooltip = true\n",
              "not implemented yet", "clock tooltip true rejected");
  expectError("[bar.main]\n[widget.clock]\ntype = \"clock\"\nformat = \"\"\n", "must not be empty",
              "empty clock format rejected");
  expectError("[bar.main]\n[widget.clock]\ntype = \"clock\"\nformat = \"{:%H:%M\"\n",
              "unmatched '{'", "unterminated clock field rejected");
  expectError("[bar.main]\n[widget.clock]\ntype = \"clock\"\nformat = \"{foo}\"\n",
              "must contain ':'", "clock field without colon rejected");
  expectError("[bar.main]\n[widget.clock]\ntype = \"clock\"\nformat = \"{:foo}\"\n",
              "must contain a strftime", "clock field without percent rejected");
  expectError("[bar.main]\n[widget.clock]\ntype = \"clock\"\nformat_alt = \"}\"\n", "unmatched '}'",
              "malformed clock format_alt rejected");
  expectError("[bar.main]\n[widget.clock]\ntype = \"clock\"\ncolor = \"#ffffff\"\n",
              "unknown key 'color'", "unknown clock styling key rejected");

  {
    const obar::ConfigResult result =
        obar::loadConfig(std::string("/tmp/obar-config-test-does-not-exist.toml"));
    expect(!result.ok(), "missing explicit config fails");
    expect(contains(result.error, "not found"), "missing explicit config error is readable");
  }

  {
    const char* old_xdg_config_home = std::getenv("XDG_CONFIG_HOME");
    const std::optional<std::string> previous =
        old_xdg_config_home != nullptr ? std::optional<std::string>(old_xdg_config_home)
                                       : std::nullopt;

    std::string pattern =
        (std::filesystem::temp_directory_path() / "obar-config-test-XXXXXX").string();
    std::vector<char> buffer(pattern.begin(), pattern.end());
    buffer.push_back('\0');
    char* directory = mkdtemp(buffer.data());
    expect(directory != nullptr, "temporary XDG_CONFIG_HOME created");
    if (directory != nullptr) {
      setenv("XDG_CONFIG_HOME", directory, 1);
      const obar::ConfigResult result = obar::loadConfig();
      expect(result.ok(), "missing default config loads");
      expect(result.used_defaults, "missing default config uses defaults");

      if (previous) {
        setenv("XDG_CONFIG_HOME", previous->c_str(), 1);
      } else {
        unsetenv("XDG_CONFIG_HOME");
      }

      std::error_code error_code;
      std::filesystem::remove_all(directory, error_code);
      expect(!error_code, "temporary XDG_CONFIG_HOME removed");
    }
  }

  {
    const std::string path = std::string(OBAR_SOURCE_DIR) + "/examples/obar.toml";
    const obar::ConfigResult result = obar::loadConfig(path);
    expect(result.ok(), "checked-in examples/obar.toml parses");
    if (result.config) {
      expect(result.config->bar.height == 28, "example height");
      expect(result.config->bar.position == obar::BarPosition::Bottom, "example position");
      expect(result.config->bar.font_weight == 600, "example font weight is 600");
      expect(result.config->widgets.size() == 11, "example widget count");
      expect(result.config->bar.modules_center.size() == 1 &&
                 result.config->bar.modules_center[0] == "media",
             "example center media module");
      const auto cpu = result.config->widgets.find("cpu");
      const auto temperature = result.config->widgets.find("temperature");
      const auto media = result.config->widgets.find("media");
      const auto tray = result.config->widgets.find("tray");
      expect(media != result.config->widgets.end() &&
                 media->second.type == obar::WidgetType::Media &&
                 media->second.media_max_length == 55,
             "example media widget");
      expect(tray != result.config->widgets.end() && tray->second.type == obar::WidgetType::Tray &&
                 tray->second.tray_icon_size == 12 && tray->second.tray_spacing == 4 &&
                 !tray->second.tray_drawer,
             "example tray widget");
      expect(cpu != result.config->widgets.end() && cpu->second.cpu_format == "cpu {usage}%",
             "example cpu format has no separator dot");
      expect(cpu != result.config->widgets.end() && cpu->second.padding_left == 6 &&
                 cpu->second.padding_right == 3 && cpu->second.margin_right == 0,
             "example cpu uses grouped per-edge spacing");
      expect(temperature != result.config->widgets.end() && temperature->second.padding_left == 3 &&
                 temperature->second.padding_right == 6 && temperature->second.margin_right == 2,
             "example temperature uses grouped per-edge spacing");
    }
  }

  {
    const std::string path = std::string(OBAR_SOURCE_DIR) + "/examples/full.toml";
    const obar::ConfigResult result = obar::loadConfig(path);
    expect(result.ok(), "checked-in examples/full.toml parses");
    if (result.config) {
      expect(result.config->widgets.size() == 11, "full example widget count");
      expect(!result.config->widgets.contains("screenrecording") &&
                 !result.config->widgets.contains("last-updated"),
             "full example defers custom widgets");
      const auto right = result.config->bar.modules_right;
      expect(std::find(right.begin(), right.end(), "volume") != right.end(),
             "full example keeps volume in modules_right");
      const auto volume = result.config->widgets.find("volume");
      expect(volume != result.config->widgets.end() &&
                 volume->second.type == obar::WidgetType::Volume &&
                 volume->second.volume_format == "vol {volume}%" &&
                 volume->second.volume_format_muted == "vol muted" &&
                 volume->second.volume_scroll_step == 5,
             "full example volume widget is active and configured");
      const auto tray = result.config->widgets.find("tray");
      expect(tray != result.config->widgets.end() && tray->second.type == obar::WidgetType::Tray &&
                 tray->second.tray_icon_size == 12 && tray->second.tray_spacing == 4 &&
                 !tray->second.tray_drawer,
             "full example tray widget uses v1 keys");
    }
  }

  {
    const obar::ConfigResult result = obar::parseConfig(
        R"TOML(
[bar.main]
modules_left = ["network"]

[widget.network]
type = "network"
format_wifi = "SSID {essid}"
format_ethernet = "IF {ifname}"
format_disconnected = ""
)TOML",
        "test.toml");
    expect(result.ok(), "empty disconnected format is valid");
    if (result.config) {
      const auto network = result.config->widgets.find("network");
      expect(network != result.config->widgets.end() && network->second.format_disconnected.empty(),
             "empty disconnected format stored");
    }
  }

  {
    const obar::ConfigResult result = obar::parseConfig(
        R"TOML(
[bar.main]
modules_left = ["workspaces"]

[widget.workspaces]
type = "workspaces"
click = "activate"
scroll_up = ""
scroll_down = ""
)TOML",
        "test.toml");
    expect(result.ok(), "empty workspace scroll actions parse");
    if (result.config) {
      const auto workspaces = result.config->widgets.find("workspaces");
      expect(workspaces != result.config->widgets.end() &&
                 workspaces->second.workspace_scroll_up == obar::WorkspaceScrollAction::None &&
                 workspaces->second.workspace_scroll_down == obar::WorkspaceScrollAction::None,
             "empty workspace scroll actions disable directions");
    }
  }

  if (failures != 0) {
    std::fprintf(stderr, "%d config test(s) failed\n", failures);
    return 1;
  }
  std::printf("config tests passed\n");
  return 0;
}
