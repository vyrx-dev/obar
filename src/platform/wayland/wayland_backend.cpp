#include "platform/wayland/wayland_backend.h"

#include <wayland-client.h>

#include <algorithm>
#include <cerrno>
#include <cstdio>
#include <cstring>

#include "platform/wayland/layer_shell_protocol.h"

namespace obar {

namespace {
constexpr std::uint32_t kCompositorVersion = 4;
constexpr std::uint32_t kLayerShellVersion = 3;
constexpr std::uint32_t kNoGlobal = 0xffffffffU;
} // namespace

WaylandBackend::~WaylandBackend() {
  disconnect();
}

bool WaylandBackend::connect() {
  if (display_ != nullptr) {
    return true;
  }

  display_ = wl_display_connect(nullptr);
  if (display_ == nullptr) {
    std::fprintf(stderr, "obar: failed to connect to a Wayland display\n");
    return false;
  }

  compositor_name_ = kNoGlobal;
  layer_shell_name_ = kNoGlobal;
  required_global_lost_ = false;

  registry_ = wl_display_get_registry(display_);
  if (registry_ == nullptr) {
    std::fprintf(stderr, "obar: failed to get the Wayland registry\n");
    disconnect();
    return false;
  }

  static constexpr wl_registry_listener kRegistryListener = {
      .global = handleGlobal,
      .global_remove = handleGlobalRemove,
  };
  if (wl_registry_add_listener(registry_, &kRegistryListener, this) != 0) {
    std::fprintf(stderr, "obar: failed to listen to the Wayland registry\n");
    disconnect();
    return false;
  }

  if (!roundtrip()) {
    disconnect();
    return false;
  }

  if (compositor_ == nullptr || layer_shell_ == nullptr) {
    std::fprintf(stderr, "obar: missing required Wayland globals (wl_compositor, "
                         "zwlr_layer_shell_v1)\n");
    disconnect();
    return false;
  }

  return true;
}

void WaylandBackend::disconnect() {
  if (layer_shell_ != nullptr) {
    obar_layer_shell_destroy(layer_shell_);
    layer_shell_ = nullptr;
  }
  if (compositor_ != nullptr) {
    wl_compositor_destroy(compositor_);
    compositor_ = nullptr;
  }
  compositor_name_ = kNoGlobal;
  layer_shell_name_ = kNoGlobal;
  required_global_lost_ = false;
  if (registry_ != nullptr) {
    wl_registry_destroy(registry_);
    registry_ = nullptr;
  }
  if (display_ != nullptr) {
    wl_display_flush(display_);
    wl_display_disconnect(display_);
    display_ = nullptr;
  }
}

bool WaylandBackend::roundtrip() {
  if (display_ == nullptr) {
    return false;
  }
  if (wl_display_roundtrip(display_) < 0) {
    std::fprintf(stderr, "obar: Wayland roundtrip failed\n");
    return false;
  }
  return true;
}

bool WaylandBackend::flush() {
  if (display_ == nullptr) {
    return false;
  }
  if (wl_display_flush(display_) < 0 && errno != EAGAIN) {
    std::fprintf(stderr, "obar: failed to flush the Wayland display: %s\n", std::strerror(errno));
    return false;
  }
  return true;
}

int WaylandBackend::fd() const {
  return display_ != nullptr ? wl_display_get_fd(display_) : -1;
}

void WaylandBackend::handleGlobal(void* data, wl_registry* /*registry*/, std::uint32_t name,
                                  const char* interface, std::uint32_t version) {
  static_cast<WaylandBackend*>(data)->bindGlobal(name, interface, version);
}

void WaylandBackend::handleGlobalRemove(void* data, wl_registry* /*registry*/, std::uint32_t name) {
  static_cast<WaylandBackend*>(data)->removeGlobal(name);
}

void WaylandBackend::bindGlobal(std::uint32_t name, const char* interface, std::uint32_t version) {
  if (std::strcmp(interface, wl_compositor_interface.name) == 0) {
    if (compositor_ != nullptr) {
      return;
    }
    const std::uint32_t bind_version = std::min(version, kCompositorVersion);
    compositor_ = static_cast<wl_compositor*>(
        wl_registry_bind(registry_, name, &wl_compositor_interface, bind_version));
    if (compositor_ != nullptr) {
      compositor_name_ = name;
    }
    return;
  }

  if (std::strcmp(interface, obar_layer_shell_interface_name()) == 0) {
    if (layer_shell_ != nullptr) {
      return;
    }
    const std::uint32_t bind_version = std::min(version, kLayerShellVersion);
    layer_shell_ = static_cast<zwlr_layer_shell_v1*>(
        wl_registry_bind(registry_, name, obar_layer_shell_interface(), bind_version));
    if (layer_shell_ != nullptr) {
      layer_shell_name_ = name;
    }
  }
}

void WaylandBackend::removeGlobal(std::uint32_t name) {
  if (name == compositor_name_ && compositor_ != nullptr) {
    wl_proxy_destroy(reinterpret_cast<wl_proxy*>(compositor_));
    compositor_ = nullptr;
    compositor_name_ = kNoGlobal;
    required_global_lost_ = true;
    std::fprintf(stderr, "obar: the wl_compositor global was removed\n");
    return;
  }

  if (name == layer_shell_name_ && layer_shell_ != nullptr) {
    wl_proxy_destroy(reinterpret_cast<wl_proxy*>(layer_shell_));
    layer_shell_ = nullptr;
    layer_shell_name_ = kNoGlobal;
    required_global_lost_ = true;
    std::fprintf(stderr, "obar: the zwlr_layer_shell_v1 global was removed\n");
  }
}

} // namespace obar
