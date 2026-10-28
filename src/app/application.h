#pragma once

#include <signal.h>

#include <cstdint>
#include <memory>
#include <vector>

#include "app/poll_source.h"
#include "bar/bar.h"
#include "config/config.h"
#include "platform/wayland/wayland_backend.h"
#include "render/egl_renderer.h"
#include "render/image_renderer.h"
#include "render/rect_renderer.h"
#include "services/audio/volume_service.h"
#include "services/battery/battery_service.h"
#include "services/clock/clock_service.h"
#include "services/compositor/workspace_backend.h"
#include "services/mpris/mpris_service.h"
#include "services/network/network_service.h"
#include "services/system/system_monitor_service.h"
#include "services/tray/tray_service.h"
#include "text/text_renderer.h"

namespace obar {

class BarLayout;

class Application {
public:
  explicit Application(Config config);
  ~Application();

  Application(const Application&) = delete;
  Application& operator=(const Application&) = delete;

  int run();

private:
  bool initialize();
  bool setupSignals();
  void handleSignals();
  void handleConfigure(std::uint32_t width, std::uint32_t height);
  void handlePointerEvent(const PointerEvent& event);
  void renderBar();
  void registerPollSource(PollSource* source);
  int eventLoop();
  void shutdown();

  WaylandBackend backend_;
  Config config_;
  Bar bar_;
  std::unique_ptr<WorkspaceBackend> workspaces_;
  NetworkService network_;
  ClockService clock_;
  BatteryService battery_;
  VolumeService volume_;
  MprisService media_;
  TrayService tray_;
  SystemMonitorService system_;
  std::unique_ptr<BarLayout> layout_;
  std::vector<PollSource*> poll_sources_;
  std::unique_ptr<EglRenderer> renderer_;
  std::unique_ptr<RectRenderer> rect_renderer_;
  std::unique_ptr<ImageRenderer> image_renderer_;
  std::unique_ptr<TextRenderer> text_renderer_;
  int signal_fd_ = -1;
  sigset_t old_signal_mask_{};
  bool signal_mask_installed_ = false;
  bool workspaces_dirty_ = false;
  bool network_dirty_ = false;
  bool clock_dirty_ = false;
  bool battery_dirty_ = false;
  bool system_dirty_ = false;
  bool volume_dirty_ = false;
  bool media_dirty_ = false;
  bool tray_dirty_ = false;
  bool running_ = false;
  int exit_code_ = 0;
};

} // namespace obar
