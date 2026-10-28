#include "render/egl_renderer.h"

#include <EGL/eglext.h>
#include <GLES3/gl3.h>
#include <wayland-client.h>
#include <wayland-egl.h>

#include <cstdio>
#include <map>

namespace obar {

namespace {

void logEglError(const char* operation) {
  std::fprintf(stderr, "obar: %s failed (EGL error 0x%04x)\n", operation, eglGetError());
}

struct SharedEglDisplay {
  EGLDisplay display = EGL_NO_DISPLAY;
  int references = 0;
};

// A Wayland display has one EGLDisplay shared by every output's window surface.
// Each EglRenderer owns its own context; the display is terminated only after the
// last renderer goes away (for example when an output is hot-unplugged).
std::map<wl_display*, SharedEglDisplay>& sharedEglDisplays() {
  static std::map<wl_display*, SharedEglDisplay> displays;
  return displays;
}

EGLDisplay acquireSharedDisplay(wl_display* wayland_display) {
  SharedEglDisplay& shared = sharedEglDisplays()[wayland_display];
  if (shared.references > 0) {
    ++shared.references;
    return shared.display;
  }

  const auto get_platform_display = reinterpret_cast<PFNEGLGETPLATFORMDISPLAYEXTPROC>(
      eglGetProcAddress("eglGetPlatformDisplayEXT"));
  if (get_platform_display == nullptr) {
    std::fprintf(stderr,
                 "obar: eglGetPlatformDisplayEXT is unavailable; cannot create a Wayland EGL "
                 "display\n");
    sharedEglDisplays().erase(wayland_display);
    return EGL_NO_DISPLAY;
  }

  const EGLDisplay display =
      get_platform_display(EGL_PLATFORM_WAYLAND_KHR, wayland_display, nullptr);
  if (display == EGL_NO_DISPLAY) {
    logEglError("eglGetPlatformDisplayEXT");
    sharedEglDisplays().erase(wayland_display);
    return EGL_NO_DISPLAY;
  }

  EGLint major = 0;
  EGLint minor = 0;
  if (eglInitialize(display, &major, &minor) == EGL_FALSE) {
    logEglError("eglInitialize");
    sharedEglDisplays().erase(wayland_display);
    return EGL_NO_DISPLAY;
  }

  std::fprintf(stderr, "obar: EGL %d.%d initialized\n", major, minor);
  shared.display = display;
  shared.references = 1;
  return display;
}

void releaseSharedDisplay(wl_display* wayland_display, EGLDisplay display) {
  const auto iterator = sharedEglDisplays().find(wayland_display);
  if (iterator == sharedEglDisplays().end()) {
    return;
  }
  if (iterator->second.references > 1) {
    --iterator->second.references;
    return;
  }
  eglTerminate(display);
  sharedEglDisplays().erase(iterator);
}

} // namespace

EglRenderer::EglRenderer(wl_display* display, wl_surface* surface)
    : wayland_display_(display), wayland_surface_(surface) {}

EglRenderer::~EglRenderer() {
  destroy();
}

bool EglRenderer::initialize() {
  if (display_ != EGL_NO_DISPLAY) {
    return true;
  }
  if (wayland_display_ == nullptr || wayland_surface_ == nullptr) {
    std::fprintf(stderr, "obar: cannot initialize EGL without a Wayland display and surface\n");
    return false;
  }

  display_ = acquireSharedDisplay(wayland_display_);
  if (display_ == EGL_NO_DISPLAY) {
    return false;
  }

  if (eglBindAPI(EGL_OPENGL_ES_API) == EGL_FALSE) {
    logEglError("eglBindAPI");
    destroy();
    return false;
  }

  static constexpr EGLint kConfigAttributes[] = {
      EGL_SURFACE_TYPE,
      EGL_WINDOW_BIT,
      EGL_RENDERABLE_TYPE,
      EGL_OPENGL_ES3_BIT_KHR,
      EGL_RED_SIZE,
      8,
      EGL_GREEN_SIZE,
      8,
      EGL_BLUE_SIZE,
      8,
      EGL_ALPHA_SIZE,
      8,
      EGL_NONE,
  };
  EGLint config_count = 0;
  if (eglChooseConfig(display_, kConfigAttributes, &config_, 1, &config_count) == EGL_FALSE ||
      config_count == 0) {
    logEglError("eglChooseConfig");
    destroy();
    return false;
  }

  static constexpr EGLint kContextAttributes[] = {
      EGL_CONTEXT_MAJOR_VERSION, 3, EGL_CONTEXT_MINOR_VERSION, 0, EGL_NONE,
  };
  context_ = eglCreateContext(display_, config_, EGL_NO_CONTEXT, kContextAttributes);
  if (context_ == EGL_NO_CONTEXT) {
    logEglError("eglCreateContext");
    destroy();
    return false;
  }

  return true;
}

bool EglRenderer::resize(std::uint32_t width, std::uint32_t height) {
  if (display_ == EGL_NO_DISPLAY || context_ == EGL_NO_CONTEXT) {
    return false;
  }
  if (width == 0 || height == 0) {
    return true;
  }

  if (egl_surface_ == EGL_NO_SURFACE) {
    return createWindowSurface(width, height);
  }

  if (width != width_ || height != height_) {
    wl_egl_window_resize(egl_window_, static_cast<int>(width), static_cast<int>(height), 0, 0);
    width_ = width;
    height_ = height;
  }
  return true;
}

bool EglRenderer::createWindowSurface(std::uint32_t width, std::uint32_t height) {
  egl_window_ =
      wl_egl_window_create(wayland_surface_, static_cast<int>(width), static_cast<int>(height));
  if (egl_window_ == nullptr) {
    std::fprintf(stderr, "obar: wl_egl_window_create failed\n");
    return false;
  }

  egl_surface_ = eglCreateWindowSurface(
      display_, config_, reinterpret_cast<EGLNativeWindowType>(egl_window_), nullptr);
  if (egl_surface_ == EGL_NO_SURFACE) {
    logEglError("eglCreateWindowSurface");
    wl_egl_window_destroy(egl_window_);
    egl_window_ = nullptr;
    return false;
  }

  if (eglMakeCurrent(display_, egl_surface_, egl_surface_, context_) == EGL_FALSE) {
    logEglError("eglMakeCurrent");
    eglDestroySurface(display_, egl_surface_);
    egl_surface_ = EGL_NO_SURFACE;
    wl_egl_window_destroy(egl_window_);
    egl_window_ = nullptr;
    return false;
  }

  if (eglSwapInterval(display_, 1) == EGL_FALSE) {
    std::fprintf(stderr,
                 "obar: eglSwapInterval failed (EGL error 0x%04x); continuing without vsync\n",
                 eglGetError());
  }
  width_ = width;
  height_ = height;

  const auto* gl_version = glGetString(GL_VERSION);
  const auto* gl_renderer = glGetString(GL_RENDERER);
  std::fprintf(stderr, "obar: GLES %s (%s)\n",
               gl_version != nullptr ? reinterpret_cast<const char*>(gl_version) : "unknown",
               gl_renderer != nullptr ? reinterpret_cast<const char*>(gl_renderer) : "unknown");
  return true;
}

bool EglRenderer::beginFrame(const Color& color) {
  if (egl_surface_ == EGL_NO_SURFACE) {
    return false;
  }
  if (eglMakeCurrent(display_, egl_surface_, egl_surface_, context_) == EGL_FALSE) {
    logEglError("eglMakeCurrent");
    return false;
  }

  glViewport(0, 0, static_cast<GLsizei>(width_), static_cast<GLsizei>(height_));
  glDisable(GL_DEPTH_TEST);
  glDisable(GL_CULL_FACE);
  glEnable(GL_BLEND);
  glBlendFunc(GL_SRC_ALPHA, GL_ONE_MINUS_SRC_ALPHA);
  glClearColor(static_cast<GLfloat>(color.r) / 255.0F, static_cast<GLfloat>(color.g) / 255.0F,
               static_cast<GLfloat>(color.b) / 255.0F, static_cast<GLfloat>(color.a) / 255.0F);
  glClear(GL_COLOR_BUFFER_BIT);
  return true;
}

bool EglRenderer::endFrame() {
  if (egl_surface_ == EGL_NO_SURFACE) {
    return false;
  }

  glDisable(GL_BLEND);

  if (eglSwapBuffers(display_, egl_surface_) == EGL_FALSE) {
    logEglError("eglSwapBuffers");
    return false;
  }
  wl_surface_commit(wayland_surface_);
  return true;
}

void EglRenderer::destroy() {
  if (display_ == EGL_NO_DISPLAY) {
    return;
  }

  eglMakeCurrent(display_, EGL_NO_SURFACE, EGL_NO_SURFACE, EGL_NO_CONTEXT);
  if (egl_surface_ != EGL_NO_SURFACE) {
    eglDestroySurface(display_, egl_surface_);
    egl_surface_ = EGL_NO_SURFACE;
  }
  if (egl_window_ != nullptr) {
    wl_egl_window_destroy(egl_window_);
    egl_window_ = nullptr;
  }
  if (context_ != EGL_NO_CONTEXT) {
    eglDestroyContext(display_, context_);
    context_ = EGL_NO_CONTEXT;
  }
  const EGLDisplay display = display_;
  display_ = EGL_NO_DISPLAY;
  releaseSharedDisplay(wayland_display_, display);
  config_ = nullptr;
  width_ = 0;
  height_ = 0;
}

} // namespace obar
