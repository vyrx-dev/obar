#include "app/application.h"

#include <poll.h>
#include <sys/signalfd.h>
#include <unistd.h>
#include <wayland-client.h>

#include <algorithm>
#include <cerrno>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <optional>
#include <utility>

#include "bar/bar_layout.h"
#include "services/clock/clock_format.h"
#include "services/compositor/niri_backend.h"
#include "services/compositor/sway_backend.h"

namespace obar {

namespace {

bool referencesWidgetType(const Config& config, WidgetType type) {
  const std::vector<std::string>* sections[] = {
      &config.bar.modules_left,
      &config.bar.modules_center,
      &config.bar.modules_right,
  };
  for (const std::vector<std::string>* section : sections) {
    for (const std::string& name : *section) {
      const auto iterator = config.widgets.find(name);
      if (iterator != config.widgets.end() && iterator->second.type == type) {
        return true;
      }
    }
  }
  return false;
}

const WidgetConfig* firstWorkspaceWidget(const Config& config) {
  const std::vector<std::string>* sections[] = {
      &config.bar.modules_left,
      &config.bar.modules_center,
      &config.bar.modules_right,
  };
  for (const std::vector<std::string>* section : sections) {
    for (const std::string& name : *section) {
      const auto iterator = config.widgets.find(name);
      if (iterator != config.widgets.end() && iterator->second.type == WidgetType::Workspaces) {
        return &iterator->second;
      }
    }
  }
  return nullptr;
}

std::unique_ptr<WorkspaceBackend> makeWorkspaceBackend(WorkspaceBackendType type) {
  switch (type) {
  case WorkspaceBackendType::Niri:
    return std::make_unique<NiriBackend>();
  case WorkspaceBackendType::Sway:
    return std::make_unique<SwayBackend>();
  case WorkspaceBackendType::Auto: {
    const char* niri_socket = std::getenv("NIRI_SOCKET");
    if (niri_socket != nullptr && *niri_socket != '\0') {
      return std::make_unique<NiriBackend>();
    }
    const char* sway_socket = std::getenv("SWAYSOCK");
    if (sway_socket != nullptr && *sway_socket != '\0') {
      return std::make_unique<SwayBackend>();
    }
    return std::make_unique<DisabledWorkspaceBackend>();
  }
  }
  return std::make_unique<DisabledWorkspaceBackend>();
}

bool clockShowsSeconds(const Config& config) {
  const std::vector<std::string>* sections[] = {
      &config.bar.modules_left,
      &config.bar.modules_center,
      &config.bar.modules_right,
  };
  for (const std::vector<std::string>* section : sections) {
    for (const std::string& name : *section) {
      const auto iterator = config.widgets.find(name);
      if (iterator != config.widgets.end() && iterator->second.type == WidgetType::Clock &&
          formatShowsSeconds(iterator->second.clock_format)) {
        return true;
      }
    }
  }
  return false;
}

bool referencesSystemWidget(const Config& config) {
  return referencesWidgetType(config, WidgetType::Cpu) ||
         referencesWidgetType(config, WidgetType::Temperature) ||
         referencesWidgetType(config, WidgetType::Memory) ||
         referencesWidgetType(config, WidgetType::Disk);
}

int systemInterval(const Config& config) {
  int interval = 2;
  bool found = false;
  const std::vector<std::string>* sections[] = {
      &config.bar.modules_left,
      &config.bar.modules_center,
      &config.bar.modules_right,
  };
  for (const std::vector<std::string>* section : sections) {
    for (const std::string& name : *section) {
      const auto iterator = config.widgets.find(name);
      if (iterator == config.widgets.end()) {
        continue;
      }
      const WidgetConfig& widget = iterator->second;
      std::optional<int> configured;
      switch (widget.type) {
      case WidgetType::Cpu:
        configured = static_cast<int>(widget.cpu_interval);
        break;
      case WidgetType::Temperature:
        configured = static_cast<int>(widget.temperature_interval);
        break;
      case WidgetType::Memory:
        configured = static_cast<int>(widget.memory_interval);
        break;
      case WidgetType::Disk:
        configured = static_cast<int>(widget.disk_interval);
        break;
      case WidgetType::Workspaces:
      case WidgetType::Network:
      case WidgetType::Clock:
      case WidgetType::Volume:
      case WidgetType::Battery:
      case WidgetType::Media:
      case WidgetType::Tray:
        break;
      }
      if (configured.has_value()) {
        interval = found ? std::min(interval, *configured) : *configured;
        found = true;
      }
    }
  }
  return interval;
}

std::vector<std::string> systemDiskPaths(const Config& config) {
  std::vector<std::string> paths;
  const std::vector<std::string>* sections[] = {
      &config.bar.modules_left,
      &config.bar.modules_center,
      &config.bar.modules_right,
  };
  for (const std::vector<std::string>* section : sections) {
    for (const std::string& name : *section) {
      const auto iterator = config.widgets.find(name);
      if (iterator == config.widgets.end() || iterator->second.type != WidgetType::Disk) {
        continue;
      }
      const std::string& path = iterator->second.disk_path;
      if (std::find(paths.begin(), paths.end(), path) == paths.end()) {
        paths.push_back(path);
      }
    }
  }
  return paths;
}

int systemThermalZone(const Config& config) {
  const std::vector<std::string>* sections[] = {
      &config.bar.modules_left,
      &config.bar.modules_center,
      &config.bar.modules_right,
  };
  for (const std::vector<std::string>* section : sections) {
    for (const std::string& name : *section) {
      const auto iterator = config.widgets.find(name);
      if (iterator != config.widgets.end() && iterator->second.type == WidgetType::Temperature) {
        return iterator->second.temperature_thermal_zone;
      }
    }
  }
  return -1;
}

int networkInterval(const Config& config) {
  int interval = 3;
  bool found = false;
  const std::vector<std::string>* sections[] = {
      &config.bar.modules_left,
      &config.bar.modules_center,
      &config.bar.modules_right,
  };
  for (const std::vector<std::string>* section : sections) {
    for (const std::string& name : *section) {
      const auto iterator = config.widgets.find(name);
      if (iterator != config.widgets.end() && iterator->second.type == WidgetType::Network) {
        const int configured = static_cast<int>(iterator->second.network_interval);
        interval = found ? std::min(interval, configured) : configured;
        found = true;
      }
    }
  }
  return interval;
}

int batteryInterval(const Config& config) {
  int interval = 5;
  bool found = false;
  const std::vector<std::string>* sections[] = {
      &config.bar.modules_left,
      &config.bar.modules_center,
      &config.bar.modules_right,
  };
  for (const std::vector<std::string>* section : sections) {
    for (const std::string& name : *section) {
      const auto iterator = config.widgets.find(name);
      if (iterator != config.widgets.end() && iterator->second.type == WidgetType::Battery) {
        const int configured = static_cast<int>(iterator->second.battery_interval);
        interval = found ? std::min(interval, configured) : configured;
        found = true;
      }
    }
  }
  return interval;
}

} // namespace

struct BarRuntime {
  BarRuntime(WaylandBackend& backend, const Config& config, const OutputInfo& output)
      : output(output.output), output_name(output.name), scale(output.scale),
        bar(backend, config.bar, output.output) {}

  wl_output* output = nullptr;
  std::string output_name;
  int scale = 1;
  Bar bar;
  std::unique_ptr<EglRenderer> renderer;
  std::unique_ptr<RectRenderer> rect_renderer;
  std::unique_ptr<ImageRenderer> image_renderer;
  std::unique_ptr<TextRenderer> text_renderer;
  std::unique_ptr<BarLayout> layout;
  bool closed = false;
};

Application::Application(Config config) : config_(std::move(config)) {}

Application::~Application() {
  shutdown();
}

int Application::run() {
  if (!initialize()) {
    shutdown();
    return 1;
  }

  const int result = eventLoop();
  shutdown();
  return result;
}

bool Application::initialize() {
  if (!backend_.connect()) {
    return false;
  }
  if (!setupSignals()) {
    return false;
  }

  backend_.setPointerCallback([this](const PointerEvent& event) { handlePointerEvent(event); });
  backend_.setOutputCallbacks([this](const OutputInfo& /*output*/) { outputs_dirty_ = true; },
                              [this](wl_output* /*output*/) { outputs_dirty_ = true; });

  // The registry roundtrip with connect() binds wl_output; a second roundtrip
  // delivers geometry/mode/scale/name/done before the first runtime is created.
  if (!backend_.roundtrip()) {
    return false;
  }

  running_ = true;
  syncRuntimes();
  if (!running_) {
    std::fprintf(stderr, "obar: failed to create any layer-shell surfaces\n");
    return false;
  }

  const bool workspaces_referenced = referencesWidgetType(config_, WidgetType::Workspaces);
  const bool network_referenced = referencesWidgetType(config_, WidgetType::Network);
  const bool clock_referenced = referencesWidgetType(config_, WidgetType::Clock);
  const bool battery_referenced = referencesWidgetType(config_, WidgetType::Battery);
  const bool system_referenced = referencesSystemWidget(config_);
  const bool volume_referenced = referencesWidgetType(config_, WidgetType::Volume);
  const bool media_referenced = referencesWidgetType(config_, WidgetType::Media);
  const bool tray_referenced = referencesWidgetType(config_, WidgetType::Tray);

  if (workspaces_referenced) {
    const WidgetConfig* workspace_widget = firstWorkspaceWidget(config_);
    const WorkspaceBackendType type = workspace_widget != nullptr
                                          ? workspace_widget->workspace_backend
                                          : WorkspaceBackendType::Auto;
    workspaces_ = makeWorkspaceBackend(type);
    registerPollSource(workspaces_.get());
    workspaces_->initialize([this] { workspaces_dirty_ = true; });
  } else {
    workspaces_ = std::make_unique<DisabledWorkspaceBackend>();
  }

  if (network_referenced) {
    registerPollSource(&network_);
    network_.initialize([this] { network_dirty_ = true; }, networkInterval(config_));
  }

  if (clock_referenced) {
    registerPollSource(&clock_);
    clock_.initialize([this] { clock_dirty_ = true; }, clockShowsSeconds(config_));
  }

  if (battery_referenced) {
    registerPollSource(&battery_);
    battery_.initialize([this] { battery_dirty_ = true; }, batteryInterval(config_));
  }

  if (system_referenced) {
    registerPollSource(&system_);
    system_.initialize([this] { system_dirty_ = true; }, systemInterval(config_),
                       systemDiskPaths(config_), systemThermalZone(config_));
  }

  if (volume_referenced) {
    registerPollSource(&volume_);
    volume_.initialize([this] { volume_dirty_ = true; });
  }

  if (media_referenced) {
    registerPollSource(&media_);
    media_.initialize([this] { media_dirty_ = true; });
  }

  if (tray_referenced) {
    registerPollSource(&tray_);
    tray_.initialize([this] { tray_dirty_ = true; });
  }

  services_ready_ = true;
  for (const std::unique_ptr<BarRuntime>& runtime : runtimes_) {
    attachLayout(*runtime);
  }
  workspaces_dirty_ = workspaces_referenced;
  network_dirty_ = network_referenced;
  clock_dirty_ = clock_referenced;
  battery_dirty_ = battery_referenced;
  system_dirty_ = system_referenced;
  volume_dirty_ = volume_referenced;
  media_dirty_ = media_referenced;
  tray_dirty_ = tray_referenced;

  if (!backend_.roundtrip()) {
    return false;
  }
  if (!running_ || backend_.requiredGlobalLost()) {
    return false;
  }
  return true;
}

BarRuntime* Application::createRuntime(const OutputInfo& output) {
  auto runtime = std::make_unique<BarRuntime>(backend_, config_, output);
  BarRuntime* pointer = runtime.get();
  pointer->bar.setConfigureCallback([this, pointer](std::uint32_t width, std::uint32_t height) {
    handleConfigure(pointer, width, height);
  });
  pointer->bar.setClosedCallback([this, pointer] { handleClosed(pointer); });
  if (!pointer->bar.create()) {
    std::fprintf(stderr, "obar: failed to create a layer-shell surface for output '%s'\n",
                 output.name.c_str());
    return nullptr;
  }
  backend_.addInputSurface(pointer->bar.surface());
  if (services_ready_) {
    attachLayout(*pointer);
  }
  runtimes_.push_back(std::move(runtime));
  return pointer;
}

BarRuntime* Application::createFallbackRuntime() {
  OutputInfo fallback;
  return createRuntime(fallback);
}

void Application::attachLayout(BarRuntime& runtime) {
  if (runtime.layout) {
    return;
  }
  runtime.layout = std::make_unique<BarLayout>(config_, *workspaces_, network_, battery_, system_,
                                               volume_, media_, tray_, runtime.output_name);
}

void Application::syncRuntimes() {
  const std::vector<OutputInfo> outputs = backend_.outputs();

  if (!outputs.empty()) {
    for (auto iterator = runtimes_.begin(); iterator != runtimes_.end();) {
      if ((*iterator)->output == nullptr) {
        backend_.removeInputSurface((*iterator)->bar.surface());
        iterator = runtimes_.erase(iterator);
      } else {
        ++iterator;
      }
    }
  }

  for (const OutputInfo& output : outputs) {
    const auto existing = std::find_if(runtimes_.begin(), runtimes_.end(),
                                       [&output](const std::unique_ptr<BarRuntime>& runtime) {
                                         return runtime->output == output.output;
                                       });
    if (existing == runtimes_.end()) {
      createRuntime(output);
      continue;
    }
    BarRuntime& runtime = **existing;
    if (runtime.output_name != output.name || runtime.scale != output.scale) {
      const bool name_changed = runtime.output_name != output.name;
      runtime.output_name = output.name;
      runtime.scale = output.scale;
      if (name_changed && runtime.layout) {
        runtime.layout.reset();
        if (services_ready_) {
          attachLayout(runtime);
        }
      }
    }
  }

  for (auto iterator = runtimes_.begin(); iterator != runtimes_.end();) {
    BarRuntime* runtime = iterator->get();
    if (runtime->output == nullptr) {
      ++iterator;
      continue;
    }
    const bool present =
        std::any_of(outputs.begin(), outputs.end(), [runtime](const OutputInfo& output) {
          return output.output == runtime->output;
        });
    if (!present) {
      backend_.removeInputSurface(runtime->bar.surface());
      iterator = runtimes_.erase(iterator);
    } else {
      ++iterator;
    }
  }

  if (outputs.empty() && runtimes_.empty() && !services_ready_) {
    // A compositor with no outputs yet still gets the startup nullptr fallback.
    createFallbackRuntime();
  }
  if (runtimes_.empty() && (!services_ready_ || !outputs.empty())) {
    running_ = false;
  }
}

void Application::pruneRuntimes() {
  for (auto iterator = runtimes_.begin(); iterator != runtimes_.end();) {
    if ((*iterator)->closed) {
      backend_.removeInputSurface((*iterator)->bar.surface());
      iterator = runtimes_.erase(iterator);
    } else {
      ++iterator;
    }
  }
  // During startup a failed fallback surface is fatal. Once services are ready,
  // zero runtimes can mean the last output was unplugged; stay alive and wait
  // for a later output hotplug instead of exiting in the closed callback.
  if (runtimes_.empty() && !services_ready_) {
    running_ = false;
  }
}

void Application::handleConfigure(BarRuntime* runtime, std::uint32_t width, std::uint32_t height) {
  if (runtime->closed) {
    return;
  }
  if (!runtime->renderer) {
    runtime->renderer = std::make_unique<EglRenderer>(backend_.display(), runtime->bar.surface());
    if (!runtime->renderer->initialize()) {
      std::fprintf(stderr, "obar: EGL initialization failed for output '%s'\n",
                   runtime->output_name.c_str());
      runtime->closed = true;
      return;
    }
  }

  if (!runtime->renderer->resize(width, height)) {
    std::fprintf(stderr, "obar: failed to resize the EGL surface for output '%s'\n",
                 runtime->output_name.c_str());
    runtime->closed = true;
    return;
  }

  renderRuntime(*runtime);
}

void Application::handleClosed(BarRuntime* runtime) {
  runtime->closed = true;
}

BarRuntime* Application::runtimeForSurface(wl_surface* surface) const {
  for (const std::unique_ptr<BarRuntime>& runtime : runtimes_) {
    if (runtime->bar.surface() == surface) {
      return runtime.get();
    }
  }
  return nullptr;
}

void Application::handlePointerEvent(const PointerEvent& event) {
  BarRuntime* runtime = runtimeForSurface(event.target);
  if (runtime == nullptr || !runtime->layout || !runtime->text_renderer || !runtime->renderer) {
    return;
  }

  const int viewport_width = static_cast<int>(runtime->renderer->width());
  switch (event.type) {
  case PointerEventType::ButtonPress:
    runtime->layout->dispatchClick(static_cast<float>(event.x), static_cast<float>(event.y),
                                   event.button, *runtime->text_renderer, viewport_width);
    break;
  case PointerEventType::Scroll:
    runtime->layout->dispatchScroll(static_cast<float>(event.x), static_cast<float>(event.y),
                                    event.scroll, *runtime->text_renderer, viewport_width);
    break;
  case PointerEventType::Enter:
  case PointerEventType::Leave:
  case PointerEventType::Motion:
    break;
  }
}

void Application::renderRuntime(BarRuntime& runtime) {
  if (runtime.closed || !runtime.renderer || runtime.renderer->width() == 0 ||
      runtime.renderer->height() == 0) {
    return;
  }

  if (!runtime.renderer->beginFrame(config_.bar.background)) {
    std::fprintf(stderr, "obar: failed to begin the bar frame for output '%s'\n",
                 runtime.output_name.c_str());
    runtime.closed = true;
    return;
  }

  if (runtime.layout) {
    if (!runtime.rect_renderer) {
      runtime.rect_renderer = std::make_unique<RectRenderer>();
      if (!runtime.rect_renderer->initialize()) {
        std::fprintf(stderr, "obar: rect initialization failed; continuing without backgrounds\n");
        runtime.rect_renderer.reset();
      }
    }

    if (!runtime.text_renderer) {
      runtime.text_renderer = std::make_unique<TextRenderer>();
      if (!runtime.text_renderer->initialize(
              config_.bar.font, static_cast<int>(config_.bar.font_size), config_.bar.font_weight)) {
        std::fprintf(stderr, "obar: text initialization failed; continuing without text\n");
        runtime.text_renderer.reset();
      }
    }

    if (!runtime.image_renderer) {
      runtime.image_renderer = std::make_unique<ImageRenderer>();
      if (!runtime.image_renderer->initialize()) {
        std::fprintf(stderr, "obar: image initialization failed; continuing without tray icons\n");
        runtime.image_renderer.reset();
      }
    }

    if (runtime.text_renderer) {
      runtime.layout->draw(*runtime.text_renderer, runtime.rect_renderer.get(),
                           runtime.image_renderer.get(),
                           static_cast<int>(runtime.renderer->width()),
                           static_cast<int>(runtime.renderer->height()));
    }
  }

  if (!runtime.renderer->endFrame()) {
    std::fprintf(stderr, "obar: failed to present the bar frame for output '%s'\n",
                 runtime.output_name.c_str());
    runtime.closed = true;
  }
}

void Application::renderAllBars() {
  for (const std::unique_ptr<BarRuntime>& runtime : runtimes_) {
    renderRuntime(*runtime);
  }
  pruneRuntimes();
}

void Application::registerPollSource(PollSource* source) {
  poll_sources_.push_back(source);
}

bool Application::setupSignals() {
  sigset_t mask;
  sigemptyset(&mask);
  sigaddset(&mask, SIGINT);
  sigaddset(&mask, SIGTERM);

  if (sigprocmask(SIG_BLOCK, &mask, &old_signal_mask_) != 0) {
    std::fprintf(stderr, "obar: failed to block termination signals: %s\n", std::strerror(errno));
    return false;
  }
  signal_mask_installed_ = true;

  signal_fd_ = signalfd(-1, &mask, SFD_CLOEXEC | SFD_NONBLOCK);
  if (signal_fd_ < 0) {
    std::fprintf(stderr, "obar: failed to create the signal fd: %s\n", std::strerror(errno));
    return false;
  }
  return true;
}

void Application::handleSignals() {
  for (;;) {
    signalfd_siginfo info{};
    const ssize_t bytes = read(signal_fd_, &info, sizeof(info));
    if (bytes == static_cast<ssize_t>(sizeof(info))) {
      if (info.ssi_signo == SIGINT || info.ssi_signo == SIGTERM) {
        running_ = false;
      }
      continue;
    }
    if (bytes < 0) {
      if (errno == EINTR) {
        continue;
      }
      if (errno == EAGAIN || errno == EWOULDBLOCK) {
        return;
      }
      std::fprintf(stderr, "obar: failed to read the signal fd: %s\n", std::strerror(errno));
      running_ = false;
      exit_code_ = 1;
      return;
    }
    std::fprintf(stderr, "obar: short read from the signal fd\n");
    running_ = false;
    exit_code_ = 1;
    return;
  }
}

int Application::eventLoop() {
  while (running_) {
    if (wl_display_dispatch_pending(backend_.display()) < 0) {
      std::fprintf(stderr, "obar: failed to dispatch pending Wayland events\n");
      return 1;
    }
    if (backend_.requiredGlobalLost()) {
      running_ = false;
      break;
    }
    if (outputs_dirty_) {
      outputs_dirty_ = false;
      syncRuntimes();
    }
    pruneRuntimes();
    if (!running_) {
      break;
    }

    if (workspaces_dirty_ || network_dirty_ || clock_dirty_ || battery_dirty_ || system_dirty_ ||
        volume_dirty_ || media_dirty_ || tray_dirty_) {
      workspaces_dirty_ = false;
      network_dirty_ = false;
      clock_dirty_ = false;
      battery_dirty_ = false;
      system_dirty_ = false;
      volume_dirty_ = false;
      media_dirty_ = false;
      tray_dirty_ = false;
      renderAllBars();
      if (!running_) {
        break;
      }
    }

    if (!backend_.flush()) {
      return 1;
    }

    if (wl_display_prepare_read(backend_.display()) != 0) {
      if (errno == EAGAIN) {
        continue;
      }
      std::fprintf(stderr, "obar: failed to prepare a Wayland read: %s\n", std::strerror(errno));
      return 1;
    }

    struct ActiveSource {
      PollSource* source;
      std::size_t index;
    };

    std::size_t source_count = 0;
    for (PollSource* source : poll_sources_) {
      source_count += source->pollSourceCount();
    }

    std::vector<pollfd> fds;
    std::vector<ActiveSource> active_sources;
    fds.reserve(2 + source_count);
    active_sources.reserve(source_count);
    fds.push_back({.fd = backend_.fd(), .events = POLLIN, .revents = 0});
    fds.push_back({.fd = signal_fd_, .events = POLLIN, .revents = 0});
    for (PollSource* source : poll_sources_) {
      const std::size_t count = source->pollSourceCount();
      for (std::size_t index = 0; index < count; ++index) {
        const int fd = source->pollFd(index);
        if (fd < 0) {
          continue;
        }
        active_sources.push_back({.source = source, .index = index});
        fds.push_back({.fd = fd, .events = source->pollEvents(index), .revents = 0});
      }
    }

    int ready = 0;
    do {
      ready = poll(fds.data(), fds.size(), -1);
    } while (ready < 0 && errno == EINTR);

    if (ready < 0) {
      wl_display_cancel_read(backend_.display());
      std::fprintf(stderr, "obar: poll failed: %s\n", std::strerror(errno));
      return 1;
    }

    const bool wayland_ready = (fds[0].revents & POLLIN) != 0;
    if ((fds[1].revents & POLLIN) != 0) {
      handleSignals();
    }

    if (!running_) {
      if (wayland_ready) {
        wl_display_read_events(backend_.display());
      } else {
        wl_display_cancel_read(backend_.display());
      }
      break;
    }

    if (wayland_ready) {
      if (wl_display_read_events(backend_.display()) < 0) {
        std::fprintf(stderr, "obar: failed to read Wayland events\n");
        return 1;
      }
      if (wl_display_dispatch_pending(backend_.display()) < 0) {
        std::fprintf(stderr, "obar: failed to dispatch Wayland events\n");
        return 1;
      }
    } else {
      wl_display_cancel_read(backend_.display());
    }

    if ((fds[0].revents & (POLLERR | POLLHUP | POLLNVAL)) != 0) {
      std::fprintf(stderr, "obar: the Wayland connection was lost\n");
      return 1;
    }

    for (std::size_t index = 0; index < active_sources.size(); ++index) {
      const short revents = fds[2 + index].revents;
      if (revents != 0) {
        active_sources[index].source->dispatch(active_sources[index].index, revents);
      }
    }

    if (outputs_dirty_) {
      outputs_dirty_ = false;
      syncRuntimes();
    }
    pruneRuntimes();
    if (!running_) {
      break;
    }

    if (workspaces_dirty_ || network_dirty_ || clock_dirty_ || battery_dirty_ || system_dirty_ ||
        volume_dirty_ || media_dirty_ || tray_dirty_) {
      workspaces_dirty_ = false;
      network_dirty_ = false;
      clock_dirty_ = false;
      battery_dirty_ = false;
      system_dirty_ = false;
      volume_dirty_ = false;
      media_dirty_ = false;
      tray_dirty_ = false;
      renderAllBars();
    }
    if (!running_) {
      break;
    }
  }

  return exit_code_;
}

void Application::shutdown() {
  for (const std::unique_ptr<BarRuntime>& runtime : runtimes_) {
    backend_.removeInputSurface(runtime->bar.surface());
  }
  runtimes_.clear();
  battery_.shutdown();
  volume_.shutdown();
  media_.shutdown();
  tray_.shutdown();
  clock_.shutdown();
  system_.shutdown();
  if (workspaces_) {
    workspaces_->shutdown();
    workspaces_.reset();
  }
  network_.shutdown();
  poll_sources_.clear();
  backend_.setPointerCallback({});
  backend_.setOutputCallbacks({}, {});
  backend_.disconnect();

  if (signal_fd_ >= 0) {
    close(signal_fd_);
    signal_fd_ = -1;
  }
  if (signal_mask_installed_) {
    sigprocmask(SIG_SETMASK, &old_signal_mask_, nullptr);
    signal_mask_installed_ = false;
  }
}

} // namespace obar
