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
      expect(config.bar.font == "Inter", "valid font");
      expect(config.bar.font_size == 11, "valid font size");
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
    expect(config.widgets.contains("workspaces"), "default workspaces widget");
    expect(config.widgets.contains("network"), "default network widget");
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
      expect(result.config->bar.font == "Sans Serif", "all bar font");
      expect(result.config->bar.font_size == 13, "all bar font size");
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
  expectError("[bar.main]\nfont_size = 5\n", "'font_size' must be between 6 and 96",
              "bad font size rejected");
  expectError("[bar.main]\n[colors]\nbackground = \"#12345\"\n", "must be #rrggbb or #rrggbbaa",
              "bad color rejected");
  expectError("[bar.main]\nmodules_left = [\"missing\"]\n", "references unknown widget 'missing'",
              "missing widget reference rejected");
  expectError("[bar.main]\nmodules_left = [\"workspaces\"]\nmodules_right = [\"workspaces\"]\n"
              "[widget.workspaces]\ntype = \"workspaces\"\n",
              "referenced more than once", "duplicate module reference rejected");
  expectError("[bar.main]\n[widget.cpu]\ntype = \"cpu\"\n",
              "supported types are 'workspaces', 'network', and 'clock'",
              "unsupported widget type rejected");
  expectError("[bar.main]\n[widget.workspaces]\ntype = \"workspaces\"\nbackend = \"hyprland\"\n",
              "must be 'auto', 'niri', or 'sway'", "invalid workspace backend rejected");
  expectError("[bar.main]\n[widget.workspaces]\ntype = \"workspaces\"\nshow_all_outputs = true\n",
              "not implemented yet", "show_all_outputs true rejected");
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
    const obar::WidgetConfig clock;
    expect(clock.clock_format == "{:%H:%M}", "default clock format");
    expect(clock.clock_format_alt == "{:%a, %d %b %Y}", "default clock format_alt");
    expect(!clock.clock_tooltip, "default clock tooltip off");
  }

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
      expect(result.config->widgets.size() == 3, "example widget count");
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
