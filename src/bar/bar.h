#pragma once

#include <cstdint>
#include <functional>
#include <utility>

#include "config/config.h"

struct wl_output;
struct wl_surface;
struct zwlr_layer_surface_v1;

namespace obar {

class WaylandBackend;

class Bar {
public:
  using ConfigureCallback = std::function<void(std::uint32_t width, std::uint32_t height)>;
  using ClosedCallback = std::function<void()>;

  Bar(WaylandBackend& backend, BarConfig config, wl_output* output = nullptr);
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
  wl_output* output_ = nullptr;
  wl_surface* surface_ = nullptr;
  zwlr_layer_surface_v1* layer_surface_ = nullptr;
  ConfigureCallback configure_callback_;
  ClosedCallback closed_callback_;
};

} // namespace obar
