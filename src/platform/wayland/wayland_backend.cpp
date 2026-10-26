#include "platform/wayland/wayland_backend.h"

#include <linux/input-event-codes.h>
#include <wayland-client.h>
#include <wayland-cursor.h>

#include <algorithm>
#include <cerrno>
#include <chrono>
#include <cstdio>
#include <cstdlib>
#include <cstring>

#include "platform/wayland/layer_shell_protocol.h"

namespace obar {

namespace {
constexpr std::uint32_t kCompositorVersion = 4;
constexpr std::uint32_t kLayerShellVersion = 3;
constexpr std::uint32_t kSeatVersion = 7;
constexpr std::uint32_t kNoGlobal = 0xffffffffU;
constexpr int kDefaultCursorSize = 24;
constexpr double kAxisDebounceMs = 200.0;

double monotonicMillis() {
  return std::chrono::duration<double, std::milli>(
             std::chrono::steady_clock::now().time_since_epoch())
      .count();
}

void ignorePointerAxisSource(void*, wl_pointer*, std::uint32_t) {}
void ignorePointerAxisStop(void*, wl_pointer*, std::uint32_t, std::uint32_t) {}
void ignorePointerAxisValue120(void*, wl_pointer*, std::uint32_t, std::int32_t) {}
void ignorePointerAxisRelativeDirection(void*, wl_pointer*, std::uint32_t, std::uint32_t) {}
void ignorePointerWarp(void*, wl_pointer*, wl_fixed_t, wl_fixed_t) {}

MouseButton translateButton(std::uint32_t button) {
  switch (button) {
  case BTN_LEFT:
    return MouseButton::Left;
  case BTN_MIDDLE:
    return MouseButton::Middle;
  case BTN_RIGHT:
    return MouseButton::Right;
  default:
    return MouseButton::Other;
  }
}

int cursorSize() {
  const char* value = std::getenv("XCURSOR_SIZE");
  if (value == nullptr || *value == '\0') {
    return kDefaultCursorSize;
  }
  char* end = nullptr;
  const long parsed = std::strtol(value, &end, 10);
  if (end == value || *end != '\0' || parsed <= 0 || parsed > 512) {
    return kDefaultCursorSize;
  }
  return static_cast<int>(parsed);
}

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
  seat_name_ = kNoGlobal;
  shm_name_ = kNoGlobal;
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
  destroyPointer();
  destroyCursor();
  if (seat_ != nullptr) {
    wl_seat_destroy(seat_);
    seat_ = nullptr;
  }
  if (shm_ != nullptr) {
    wl_shm_destroy(shm_);
    shm_ = nullptr;
  }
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
  seat_name_ = kNoGlobal;
  shm_name_ = kNoGlobal;
  seat_version_ = 0;
  input_surface_ = nullptr;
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

void WaylandBackend::setInputSurface(wl_surface* surface) {
  if (input_surface_ == surface) {
    return;
  }
  if (pointer_inside_) {
    notifyLeave();
  }
  input_surface_ = surface;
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

  if (std::strcmp(interface, wl_shm_interface.name) == 0) {
    if (shm_ != nullptr) {
      return;
    }
    const std::uint32_t bind_version = std::min(version, 1U);
    shm_ = static_cast<wl_shm*>(wl_registry_bind(registry_, name, &wl_shm_interface, bind_version));
    if (shm_ != nullptr) {
      shm_name_ = name;
    }
    return;
  }

  if (std::strcmp(interface, wl_seat_interface.name) == 0) {
    if (seat_ != nullptr) {
      return;
    }
    const std::uint32_t bind_version = std::min(version, kSeatVersion);
    seat_ =
        static_cast<wl_seat*>(wl_registry_bind(registry_, name, &wl_seat_interface, bind_version));
    if (seat_ == nullptr) {
      return;
    }
    seat_name_ = name;
    seat_version_ = bind_version;

    static constexpr wl_seat_listener kSeatListener = {
        .capabilities = handleSeatCapabilities,
        .name = handleSeatName,
    };
    wl_seat_add_listener(seat_, &kSeatListener, this);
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
    destroyPointer();
    destroyCursor();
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
    return;
  }

  if (name == seat_name_ && seat_ != nullptr) {
    destroyPointer();
    destroyCursor();
    wl_seat_destroy(seat_);
    seat_ = nullptr;
    seat_name_ = kNoGlobal;
    seat_version_ = 0;
    std::fprintf(stderr, "obar: the wl_seat global was removed; pointer input disabled\n");
    return;
  }

  if (name == shm_name_ && shm_ != nullptr) {
    destroyCursor();
    wl_shm_destroy(shm_);
    shm_ = nullptr;
    shm_name_ = kNoGlobal;
    std::fprintf(stderr, "obar: the wl_shm global was removed; the cursor is disabled\n");
  }
}

void WaylandBackend::handleSeatCapabilities(void* data, wl_seat* /*seat*/,
                                            std::uint32_t capabilities) {
  auto* self = static_cast<WaylandBackend*>(data);
  if ((capabilities & WL_SEAT_CAPABILITY_POINTER) != 0) {
    self->createPointer();
  } else {
    self->destroyPointer();
  }
}

void WaylandBackend::handleSeatName(void* /*data*/, wl_seat* /*seat*/, const char* /*name*/) {}

void WaylandBackend::createPointer() {
  if (seat_ == nullptr || pointer_ != nullptr) {
    return;
  }

  pointer_ = wl_seat_get_pointer(seat_);
  if (pointer_ == nullptr) {
    return;
  }
  cursor_attempted_ = false;

  static constexpr wl_pointer_listener kPointerListener = {
      .enter = handlePointerEnter,
      .leave = handlePointerLeave,
      .motion = handlePointerMotion,
      .button = handlePointerButton,
      .axis = handlePointerAxis,
      .frame = handlePointerFrame,
      .axis_source = ignorePointerAxisSource,
      .axis_stop = ignorePointerAxisStop,
      .axis_discrete = handlePointerAxisDiscrete,
      .axis_value120 = ignorePointerAxisValue120,
      .axis_relative_direction = ignorePointerAxisRelativeDirection,
      .warp = ignorePointerWarp,
  };
  wl_pointer_add_listener(pointer_, &kPointerListener, this);
}

void WaylandBackend::destroyPointer() {
  if (pointer_inside_) {
    notifyLeave();
  }
  resetScrollState();
  if (pointer_ != nullptr) {
    wl_pointer_destroy(pointer_);
    pointer_ = nullptr;
  }
  destroyCursor();
}

void WaylandBackend::notifyLeave() {
  if (!pointer_inside_) {
    return;
  }
  pointer_inside_ = false;
  PointerEvent event;
  event.type = PointerEventType::Leave;
  event.x = pointer_x_;
  event.y = pointer_y_;
  dispatchPointerEvent(event);
}

void WaylandBackend::ensureCursor(std::uint32_t serial) {
  if (compositor_ == nullptr) {
    return;
  }

  if (cursor_surface_ == nullptr) {
    cursor_surface_ = wl_compositor_create_surface(compositor_);
  }
  if (cursor_ == nullptr && !cursor_attempted_) {
    cursor_attempted_ = true;
    if (shm_ == nullptr) {
      if (!cursor_warned_) {
        std::fprintf(stderr, "obar: [wayland] wl_shm is unavailable; not setting a cursor\n");
        cursor_warned_ = true;
      }
      return;
    }
    cursor_theme_ = wl_cursor_theme_load(nullptr, cursorSize(), shm_);
    if (cursor_theme_ == nullptr) {
      if (!cursor_warned_) {
        std::fprintf(stderr, "obar: [wayland] failed to load a cursor theme\n");
        cursor_warned_ = true;
      }
      return;
    }
    cursor_ = wl_cursor_theme_get_cursor(cursor_theme_, "left_ptr");
    if (cursor_ == nullptr || cursor_->image_count == 0) {
      if (!cursor_warned_) {
        std::fprintf(stderr, "obar: [wayland] the cursor theme has no left_ptr cursor\n");
        cursor_warned_ = true;
      }
      cursor_ = nullptr;
      wl_cursor_theme_destroy(cursor_theme_);
      cursor_theme_ = nullptr;
      return;
    }
  }

  if (cursor_ == nullptr || cursor_surface_ == nullptr) {
    return;
  }
  wl_cursor_image* image = cursor_->images[0];
  wl_buffer* buffer = wl_cursor_image_get_buffer(image);
  if (buffer == nullptr) {
    return;
  }

  wl_pointer_set_cursor(pointer_, serial, cursor_surface_, image->hotspot_x, image->hotspot_y);
  wl_surface_attach(cursor_surface_, buffer, 0, 0);
  wl_surface_damage(cursor_surface_, 0, 0, static_cast<std::int32_t>(image->width),
                    static_cast<std::int32_t>(image->height));
  wl_surface_commit(cursor_surface_);
}

void WaylandBackend::destroyCursor() {
  if (cursor_surface_ != nullptr) {
    wl_surface_destroy(cursor_surface_);
    cursor_surface_ = nullptr;
  }
  cursor_ = nullptr;
  if (cursor_theme_ != nullptr) {
    wl_cursor_theme_destroy(cursor_theme_);
    cursor_theme_ = nullptr;
  }
  cursor_attempted_ = false;
}

void WaylandBackend::dispatchPointerEvent(const PointerEvent& event) {
  if (pointer_callback_) {
    pointer_callback_(event);
  }
}

void WaylandBackend::handlePointerEnter(void* data, wl_pointer* /*pointer*/, std::uint32_t serial,
                                        wl_surface* surface, std::int32_t surface_x,
                                        std::int32_t surface_y) {
  auto* self = static_cast<WaylandBackend*>(data);
  if (surface != self->input_surface_) {
    return;
  }
  self->pointer_inside_ = true;
  self->pointer_x_ = wl_fixed_to_double(surface_x);
  self->pointer_y_ = wl_fixed_to_double(surface_y);
  self->resetScrollState();
  self->ensureCursor(serial);

  PointerEvent event;
  event.type = PointerEventType::Enter;
  event.x = self->pointer_x_;
  event.y = self->pointer_y_;
  self->dispatchPointerEvent(event);
}

void WaylandBackend::handlePointerLeave(void* data, wl_pointer* /*pointer*/,
                                        std::uint32_t /*serial*/, wl_surface* surface) {
  auto* self = static_cast<WaylandBackend*>(data);
  if (surface != self->input_surface_ || !self->pointer_inside_) {
    return;
  }
  self->notifyLeave();
  self->resetScrollState();
}

void WaylandBackend::handlePointerMotion(void* data, wl_pointer* /*pointer*/,
                                         std::uint32_t /*time*/, std::int32_t surface_x,
                                         std::int32_t surface_y) {
  auto* self = static_cast<WaylandBackend*>(data);
  if (!self->pointer_inside_ || self->input_surface_ == nullptr) {
    return;
  }
  self->pointer_x_ = wl_fixed_to_double(surface_x);
  self->pointer_y_ = wl_fixed_to_double(surface_y);

  PointerEvent event;
  event.type = PointerEventType::Motion;
  event.x = self->pointer_x_;
  event.y = self->pointer_y_;
  self->dispatchPointerEvent(event);
}

void WaylandBackend::handlePointerButton(void* data, wl_pointer* /*pointer*/,
                                         std::uint32_t /*serial*/, std::uint32_t /*time*/,
                                         std::uint32_t button, std::uint32_t state) {
  auto* self = static_cast<WaylandBackend*>(data);
  if (!self->pointer_inside_ || state != WL_POINTER_BUTTON_STATE_PRESSED) {
    return;
  }

  PointerEvent event;
  event.type = PointerEventType::ButtonPress;
  event.x = self->pointer_x_;
  event.y = self->pointer_y_;
  event.button = translateButton(button);
  self->dispatchPointerEvent(event);
}

void WaylandBackend::handlePointerAxis(void* data, wl_pointer* /*pointer*/, std::uint32_t /*time*/,
                                       std::uint32_t axis, std::int32_t value) {
  auto* self = static_cast<WaylandBackend*>(data);
  if (!self->pointer_inside_ || axis != WL_POINTER_AXIS_VERTICAL_SCROLL) {
    return;
  }

  const double delta = wl_fixed_to_double(value);
  if (self->seat_version_ >= 5) {
    self->pending_axis_ += delta;
    self->pending_axis_valid_ = true;
  } else {
    self->emitFallbackScroll(delta);
  }
}

void WaylandBackend::handlePointerAxisDiscrete(void* data, wl_pointer* /*pointer*/,
                                               std::uint32_t axis, std::int32_t discrete) {
  auto* self = static_cast<WaylandBackend*>(data);
  if (!self->pointer_inside_ || axis != WL_POINTER_AXIS_VERTICAL_SCROLL) {
    return;
  }
  self->pending_discrete_ += discrete;
  self->pending_discrete_valid_ = true;
}

void WaylandBackend::handlePointerFrame(void* data, wl_pointer* /*pointer*/) {
  static_cast<WaylandBackend*>(data)->flushScrollFrame();
}

void WaylandBackend::emitFallbackScroll(double value) {
  if (value == 0.0) {
    return;
  }
  const bool direction = value > 0.0;
  const double now = monotonicMillis();
  if (last_scroll_valid_ && direction == last_scroll_direction_ &&
      now - last_scroll_ms_ < kAxisDebounceMs) {
    return;
  }
  last_scroll_valid_ = true;
  last_scroll_direction_ = direction;
  last_scroll_ms_ = now;

  PointerEvent event;
  event.type = PointerEventType::Scroll;
  event.x = pointer_x_;
  event.y = pointer_y_;
  event.scroll = direction ? 1.0 : -1.0;
  dispatchPointerEvent(event);
}

void WaylandBackend::flushScrollFrame() {
  if (!pointer_inside_) {
    resetScrollState();
    return;
  }

  if (pending_discrete_valid_ && pending_discrete_ != 0) {
    const double delta = static_cast<double>(pending_discrete_);
    resetScrollState();

    PointerEvent event;
    event.type = PointerEventType::Scroll;
    event.x = pointer_x_;
    event.y = pointer_y_;
    event.scroll = delta;
    dispatchPointerEvent(event);
    return;
  }

  if (pending_axis_valid_ && pending_axis_ != 0.0) {
    const double value = pending_axis_;
    resetScrollState();
    emitFallbackScroll(value);
    return;
  }
  resetScrollState();
}

void WaylandBackend::resetScrollState() {
  pending_axis_ = 0.0;
  pending_axis_valid_ = false;
  pending_discrete_ = 0;
  pending_discrete_valid_ = false;
}

} // namespace obar
