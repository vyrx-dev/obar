#include "bar/bar.h"

#include <wayland-client.h>

#include "platform/wayland/layer_shell_protocol.h"
#include "platform/wayland/wayland_backend.h"

namespace obar {

namespace {

std::uint32_t toLayerShellLayer(BarLayer layer) {
  switch (layer) {
  case BarLayer::Bottom:
    return ZWLR_LAYER_SHELL_V1_LAYER_BOTTOM;
  case BarLayer::Overlay:
    return ZWLR_LAYER_SHELL_V1_LAYER_OVERLAY;
  case BarLayer::Top:
    break;
  }
  return ZWLR_LAYER_SHELL_V1_LAYER_TOP;
}

std::uint32_t anchorsFor(BarPosition position) {
  std::uint32_t anchors = ZWLR_LAYER_SURFACE_V1_ANCHOR_LEFT | ZWLR_LAYER_SURFACE_V1_ANCHOR_RIGHT;
  anchors |= position == BarPosition::Top ? ZWLR_LAYER_SURFACE_V1_ANCHOR_TOP
                                          : ZWLR_LAYER_SURFACE_V1_ANCHOR_BOTTOM;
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

Bar::Bar(WaylandBackend& backend, BarConfig config) : backend_(backend), config_(config) {}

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

  layer_surface_ =
      zwlr_layer_shell_v1_get_layer_surface(backend_.layerShell(), surface_, nullptr,
                                            toLayerShellLayer(config_.layer), config_.name_space);
  if (layer_surface_ == nullptr) {
    wl_surface_destroy(surface_);
    surface_ = nullptr;
    return false;
  }

  static constexpr zwlr_layer_surface_v1_listener kLayerSurfaceListener = {
      .configure = handleConfigure,
      .closed = handleClosed,
  };
  zwlr_layer_surface_v1_add_listener(layer_surface_, &kLayerSurfaceListener, this);

  zwlr_layer_surface_v1_set_anchor(layer_surface_, anchorsFor(config_.position));
  zwlr_layer_surface_v1_set_size(layer_surface_, 0, config_.height);
  zwlr_layer_surface_v1_set_exclusive_zone(layer_surface_,
                                           static_cast<std::int32_t>(config_.exclusive_zone));
  zwlr_layer_surface_v1_set_keyboard_interactivity(
      layer_surface_, ZWLR_LAYER_SURFACE_V1_KEYBOARD_INTERACTIVITY_NONE);

  wl_surface_commit(surface_);
  return true;
}

void Bar::destroy() {
  if (layer_surface_ != nullptr) {
    zwlr_layer_surface_v1_destroy(layer_surface_);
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
  zwlr_layer_surface_v1_ack_configure(surface, serial);
  self->applyOpaqueRegion(width, height);
  if (self->configure_callback_) {
    self->configure_callback_(width, height);
  }
}

void Bar::handleClosed(void* data, zwlr_layer_surface_v1* /*surface*/) {
  auto* self = static_cast<Bar*>(data);
  if (self->closed_callback_) {
    self->closed_callback_();
  }
}

void Bar::applyOpaqueRegion(std::uint32_t width, std::uint32_t height) {
  if (surface_ != nullptr && backend_.compositor() != nullptr) {
    updateOpaqueRegion(backend_.compositor(), surface_, width, height);
  }
}

} // namespace obar
