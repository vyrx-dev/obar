#include "bar/bar.h"

#include <wayland-client.h>

#include "platform/wayland/layer_shell_protocol.h"
#include "platform/wayland/wayland_backend.h"

namespace obar {

namespace {

constexpr const char* kNameSpace = "obar";

std::uint32_t toLayerShellLayer(BarLayer layer) {
  switch (layer) {
  case BarLayer::Bottom:
    return OBAR_LAYER_BOTTOM;
  case BarLayer::Overlay:
    return OBAR_LAYER_OVERLAY;
  case BarLayer::Top:
    break;
  }
  return OBAR_LAYER_TOP;
}

std::uint32_t anchorsFor(BarPosition position) {
  std::uint32_t anchors = OBAR_ANCHOR_LEFT | OBAR_ANCHOR_RIGHT;
  anchors |= position == BarPosition::Top ? OBAR_ANCHOR_TOP : OBAR_ANCHOR_BOTTOM;
  return anchors;
}

void updateOpaqueRegion(wl_compositor* compositor, wl_surface* surface, std::uint32_t width,
                        std::uint32_t height) {
  wl_region* region = wl_compositor_create_region(compositor);
  if (region == nullptr) {
    return;
  }
  wl_region_add(region, 0, 0, static_cast<std::int32_t>(width), static_cast<std::int32_t>(height));
  wl_surface_set_opaque_region(surface, region);
  wl_region_destroy(region);
}

} // namespace

Bar::Bar(WaylandBackend& backend, BarConfig config, wl_output* output)
    : backend_(backend), config_(config), output_(output) {}

Bar::~Bar() {
  destroy();
}

bool Bar::create() {
  if (surface_ != nullptr) {
    return true;
  }
  if (backend_.compositor() == nullptr || backend_.layerShell() == nullptr) {
    return false;
  }

  surface_ = wl_compositor_create_surface(backend_.compositor());
  if (surface_ == nullptr) {
    return false;
  }

  layer_surface_ = obar_layer_surface_create(backend_.layerShell(), surface_, output_,
                                             toLayerShellLayer(config_.layer), kNameSpace);
  if (layer_surface_ == nullptr) {
    wl_surface_destroy(surface_);
    surface_ = nullptr;
    return false;
  }

  static constexpr obar_layer_surface_listener kLayerSurfaceListener = {
      .configure = handleConfigure,
      .closed = handleClosed,
  };
  obar_layer_surface_add_listener(layer_surface_, &kLayerSurfaceListener, this);

  obar_layer_surface_set_anchor(layer_surface_, anchorsFor(config_.position));
  obar_layer_surface_set_size(layer_surface_, 0, config_.height);
  obar_layer_surface_set_exclusive_zone(
      layer_surface_, config_.exclusive ? static_cast<std::int32_t>(config_.height) : 0);
  obar_layer_surface_set_keyboard_interactivity(layer_surface_, OBAR_KEYBOARD_NONE);

  wl_surface_commit(surface_);
  return true;
}

void Bar::destroy() {
  if (layer_surface_ != nullptr) {
    obar_layer_surface_destroy(layer_surface_);
    layer_surface_ = nullptr;
  }
  if (surface_ != nullptr) {
    wl_surface_destroy(surface_);
    surface_ = nullptr;
  }
}

void Bar::handleConfigure(void* data, zwlr_layer_surface_v1* surface, std::uint32_t serial,
                          std::uint32_t width, std::uint32_t height) {
  auto* self = static_cast<Bar*>(data);
  obar_layer_surface_ack_configure(surface, serial);

  const std::uint32_t fallback_width = width != 0 ? width : 1;
  const std::uint32_t fallback_height =
      height != 0 ? height : (self->config_.height != 0 ? self->config_.height : 1);
  self->applyOpaqueRegion(fallback_width, fallback_height);
  if (self->configure_callback_) {
    self->configure_callback_(fallback_width, fallback_height);
  }
  if (self->surface_ != nullptr) {
    wl_surface_commit(self->surface_);
  }
}

void Bar::handleClosed(void* data, zwlr_layer_surface_v1* /*surface*/) {
  auto* self = static_cast<Bar*>(data);
  if (self->closed_callback_) {
    self->closed_callback_();
  }
}

void Bar::applyOpaqueRegion(std::uint32_t width, std::uint32_t height) {
  if (surface_ == nullptr || backend_.compositor() == nullptr) {
    return;
  }
  if (config_.background.a < 255) {
    wl_surface_set_opaque_region(surface_, nullptr);
    return;
  }
  updateOpaqueRegion(backend_.compositor(), surface_, width, height);
}

} // namespace obar
