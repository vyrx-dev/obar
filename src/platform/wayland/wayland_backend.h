#pragma once

#include <cstdint>

struct wl_compositor;
struct wl_display;
struct wl_registry;
struct zwlr_layer_shell_v1;

namespace obar {

class WaylandBackend {
public:
  WaylandBackend() = default;
  ~WaylandBackend();

  WaylandBackend(const WaylandBackend&) = delete;
  WaylandBackend& operator=(const WaylandBackend&) = delete;

  bool connect();
  void disconnect();

  [[nodiscard]] bool roundtrip();
  [[nodiscard]] bool flush();
  [[nodiscard]] int fd() const;

  [[nodiscard]] wl_display* display() const {
    return display_;
  }
  [[nodiscard]] wl_compositor* compositor() const {
    return compositor_;
  }
  [[nodiscard]] zwlr_layer_shell_v1* layerShell() const {
    return layer_shell_;
  }
  [[nodiscard]] bool requiredGlobalLost() const {
    return required_global_lost_;
  }

private:
  static void handleGlobal(void* data, wl_registry* registry, std::uint32_t name,
                           const char* interface, std::uint32_t version);
  static void handleGlobalRemove(void* data, wl_registry* registry, std::uint32_t name);

  void bindGlobal(std::uint32_t name, const char* interface, std::uint32_t version);
  void removeGlobal(std::uint32_t name);

  wl_display* display_ = nullptr;
  wl_registry* registry_ = nullptr;
  wl_compositor* compositor_ = nullptr;
  zwlr_layer_shell_v1* layer_shell_ = nullptr;
  std::uint32_t compositor_name_ = 0;
  std::uint32_t layer_shell_name_ = 0;
  bool required_global_lost_ = false;
};

} // namespace obar
