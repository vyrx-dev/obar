#pragma once

#include <cstdint>
#include <functional>
#include <utility>

#include "ui/color.h"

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
  Color background{0x12, 0x12, 0x12, 0xff};
  Color foreground{0xd0, 0xd0, 0xd0, 0xff};
  Color workspace_active_bg{0x33, 0x33, 0x33, 0xff};
  Color workspace_active{0xa0, 0xa0, 0xa0, 0xff};
  Color workspace_occupied{0xa0, 0xa0, 0xa0, 0xff};
  Color workspace_empty{0x50, 0x50, 0x50, 0xff};
  Color workspace_urgent{0x6b, 0x3a, 0x3a, 0xff};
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
