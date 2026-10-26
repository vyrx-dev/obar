#pragma once

#include <cstdint>
#include <functional>
#include <utility>

#include "ui/color.h"
#include "ui/theme.h"

struct wl_surface;
struct zwlr_layer_surface_v1;

namespace obar {

class WaylandBackend;

enum class BarPosition { Top, Bottom };
enum class BarLayer { Top, Bottom, Overlay };

struct BarConfig {
  BarPosition position = BarPosition::Bottom;
  BarLayer layer = BarLayer::Top;
  std::uint32_t height = 28;
  std::uint32_t exclusive_zone = 28;
  const char* name_space = "obar";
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

class Bar {
public:
  using ConfigureCallback = std::function<void(std::uint32_t width, std::uint32_t height)>;
  using ClosedCallback = std::function<void()>;

  Bar(WaylandBackend& backend, BarConfig config);
  ~Bar();

  Bar(const Bar&) = delete;
  Bar& operator=(const Bar&) = delete;

  bool create();
  void destroy();

  [[nodiscard]] wl_surface* surface() const {
    return surface_;
  }
  [[nodiscard]] const BarConfig& config() const {
    return config_;
  }

  void setConfigureCallback(ConfigureCallback callback) {
    configure_callback_ = std::move(callback);
  }
  void setClosedCallback(ClosedCallback callback) {
    closed_callback_ = std::move(callback);
  }

private:
  static void handleConfigure(void* data, zwlr_layer_surface_v1* surface, std::uint32_t serial,
                              std::uint32_t width, std::uint32_t height);
  static void handleClosed(void* data, zwlr_layer_surface_v1* surface);

  void applyOpaqueRegion(std::uint32_t width, std::uint32_t height);

  WaylandBackend& backend_;
  BarConfig config_;
  wl_surface* surface_ = nullptr;
  zwlr_layer_surface_v1* layer_surface_ = nullptr;
  ConfigureCallback configure_callback_;
  ClosedCallback closed_callback_;
};

} // namespace obar
