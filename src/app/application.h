#pragma once

#include <signal.h>

#include <cstdint>
#include <memory>

#include "bar/bar.h"
#include "platform/wayland/wayland_backend.h"
#include "render/egl_renderer.h"
#include "text/text_renderer.h"

namespace obar {

class Application {
public:
  Application();
  ~Application();

  Application(const Application&) = delete;
  Application& operator=(const Application&) = delete;

  int run();

private:
  bool initialize();
  bool setupSignals();
  void handleSignals();
  void handleConfigure(std::uint32_t width, std::uint32_t height);
  int eventLoop();
  void shutdown();

  WaylandBackend backend_;
  BarConfig config_;
  Bar bar_;
  std::unique_ptr<EglRenderer> renderer_;
  std::unique_ptr<TextRenderer> text_renderer_;
  int signal_fd_ = -1;
  sigset_t old_signal_mask_{};
  bool signal_mask_installed_ = false;
  bool running_ = false;
  int exit_code_ = 0;
};

} // namespace obar
