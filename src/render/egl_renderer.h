#pragma once

#include <EGL/egl.h>

#include <cstdint>

#include "ui/color.h"

struct wl_display;
struct wl_egl_window;
struct wl_surface;

namespace obar {

class EglRenderer {
public:
  EglRenderer(wl_display* display, wl_surface* surface);
  ~EglRenderer();

  EglRenderer(const EglRenderer&) = delete;
  EglRenderer& operator=(const EglRenderer&) = delete;

  bool initialize();
  bool resize(std::uint32_t width, std::uint32_t height);
  bool beginFrame(const Color& color);
  bool endFrame();
  void destroy();

  [[nodiscard]] std::uint32_t width() const {
    return width_;
  }
  [[nodiscard]] std::uint32_t height() const {
    return height_;
  }

private:
  bool createWindowSurface(std::uint32_t width, std::uint32_t height);

  wl_display* wayland_display_;
  wl_surface* wayland_surface_;
  wl_egl_window* egl_window_ = nullptr;
  EGLDisplay display_ = EGL_NO_DISPLAY;
  EGLConfig config_ = nullptr;
  EGLContext context_ = EGL_NO_CONTEXT;
  EGLSurface egl_surface_ = EGL_NO_SURFACE;
  std::uint32_t width_ = 0;
  std::uint32_t height_ = 0;
};

} // namespace obar
