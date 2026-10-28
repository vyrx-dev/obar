#include "services/audio/volume_service.h"

#include <poll.h>
#include <sys/timerfd.h>
#include <unistd.h>

#include <algorithm>
#include <cerrno>
#include <chrono>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <string>
#include <utility>

namespace obar {

namespace {

constexpr int kPumpIntervalMs = 500;
constexpr int kRetrySeconds = 5;
constexpr int kServerInfoRetryMs = 1000;

VolumeSnapshot unavailableSnapshot() {
  VolumeSnapshot snapshot;
  snapshot.status_known = true;
  return snapshot;
}

void unrefOperation(pa_operation* operation) {
  if (operation != nullptr) {
    pa_operation_unref(operation);
  }
}

int volumePercent(const pa_cvolume& volume) {
  const pa_volume_t average = pa_cvolume_avg(&volume);
  const std::uint64_t scaled =
      (static_cast<std::uint64_t>(average) * 100 + PA_VOLUME_NORM / 2) / PA_VOLUME_NORM;
  return static_cast<int>(std::clamp<std::uint64_t>(scaled, 0, 100));
}

pa_volume_t volumeForPercent(int percent) {
  const std::uint64_t scaled =
      (static_cast<std::uint64_t>(std::clamp(percent, 0, 100)) * PA_VOLUME_NORM + 50) / 100;
  return static_cast<pa_volume_t>(scaled);
}

} // namespace

VolumeService::~VolumeService() {
  shutdown();
}

bool VolumeService::initialize(ChangeCallback callback) {
  shutdown();
  callback_ = std::move(callback);

  timer_fd_ = timerfd_create(CLOCK_MONOTONIC, TFD_NONBLOCK | TFD_CLOEXEC);
  if (timer_fd_ < 0) {
    std::fprintf(stderr, "obar: [service/volume] timerfd_create failed: %s\n",
                 std::strerror(errno));
    updateSnapshot(unavailableSnapshot());
    return false;
  }

  itimerspec timer{};
  timer.it_value.tv_nsec = static_cast<long>(kPumpIntervalMs) * 1000000L;
  timer.it_interval.tv_nsec = timer.it_value.tv_nsec;
  if (timerfd_settime(timer_fd_, 0, &timer, nullptr) < 0) {
    std::fprintf(stderr, "obar: [service/volume] timerfd_settime failed: %s\n",
                 std::strerror(errno));
    close(timer_fd_);
    timer_fd_ = -1;
    updateSnapshot(unavailableSnapshot());
    return false;
  }

  mainloop_ = pa_mainloop_new();
  if (mainloop_ == nullptr) {
    std::fprintf(stderr, "obar: [service/volume] pa_mainloop_new failed\n");
    close(timer_fd_);
    timer_fd_ = -1;
    updateSnapshot(unavailableSnapshot());
    return false;
  }

  active_ = true;
  createContext();
  pump();
  return true;
}

void VolumeService::shutdown() {
  active_ = false;
  reset_pending_ = false;
  callback_ = nullptr;

  if (context_ != nullptr) {
    pa_context_set_state_callback(context_, nullptr, nullptr);
    pa_context_set_subscribe_callback(context_, nullptr, nullptr);
    pa_context_disconnect(context_);
    pa_context_unref(context_);
    context_ = nullptr;
  }
  if (mainloop_ != nullptr) {
    pa_mainloop_free(mainloop_);
    mainloop_ = nullptr;
  }
  if (timer_fd_ >= 0) {
    close(timer_fd_);
    timer_fd_ = -1;
  }

  have_cvolume_ = false;
  cvolume_ = pa_cvolume{};
  tracked_index_ = PA_INVALID_INDEX;
  snapshot_ = {};
  failure_logged_ = false;
  retry_at_ = {};
  server_info_retry_at_ = {};
}

std::size_t VolumeService::pollSourceCount() const {
  return active_ && timer_fd_ >= 0 ? 1 : 0;
}

int VolumeService::pollFd(std::size_t index) const {
  return index == 0 ? timer_fd_ : -1;
}

short VolumeService::pollEvents(std::size_t index) const {
  return index == 0 && timer_fd_ >= 0 ? POLLIN : 0;
}

void VolumeService::dispatch(std::size_t index, short revents) {
  if (index != 0 || !active_ || timer_fd_ < 0) {
    return;
  }

  if ((revents & (POLLERR | POLLHUP | POLLNVAL)) != 0) {
    std::fprintf(stderr,
                 "obar: [service/volume] timer fd failed (revents=0x%x); refresh disabled\n",
                 static_cast<unsigned>(revents));
    close(timer_fd_);
    timer_fd_ = -1;
    active_ = false;
    updateSnapshot(unavailableSnapshot());
    return;
  }

  if ((revents & POLLIN) == 0) {
    return;
  }

  bool expired = false;
  for (;;) {
    std::uint64_t expirations = 0;
    const ssize_t bytes = read(timer_fd_, &expirations, sizeof(expirations));
    if (bytes == static_cast<ssize_t>(sizeof(expirations))) {
      expired = true;
      break;
    }
    if (bytes < 0) {
      if (errno == EINTR) {
        continue;
      }
      if (errno == EAGAIN || errno == EWOULDBLOCK) {
        break;
      }
      std::fprintf(stderr, "obar: [service/volume] failed to read the timer fd: %s\n",
                   std::strerror(errno));
      close(timer_fd_);
      timer_fd_ = -1;
      active_ = false;
      updateSnapshot(unavailableSnapshot());
      return;
    }
    break;
  }

  if (expired) {
    pump();
  }
}

bool VolumeService::adjustVolume(int delta_percent) {
  if (!snapshot_.available || context_ == nullptr || !have_cvolume_ ||
      tracked_index_ == PA_INVALID_INDEX) {
    return false;
  }

  const int current = std::clamp(snapshot_.volume, 0, 100);
  const int target = std::clamp(current + delta_percent, 0, 100);

  pa_cvolume updated = cvolume_;
  pa_cvolume_set(&updated, updated.channels, volumeForPercent(target));

  pa_operation* operation = pa_context_set_sink_volume_by_index(
      context_, tracked_index_, &updated, &VolumeService::setVolumeCallback, this);
  if (operation == nullptr) {
    return false;
  }
  unrefOperation(operation);

  cvolume_ = updated;
  have_cvolume_ = true;

  VolumeSnapshot next = snapshot_;
  next.volume = target;
  updateSnapshot(std::move(next));
  return true;
}

bool VolumeService::createContext() {
  if (context_ != nullptr) {
    return true;
  }
  if (mainloop_ == nullptr) {
    return false;
  }

  context_ = pa_context_new(pa_mainloop_get_api(mainloop_), "obar");
  if (context_ == nullptr) {
    std::fprintf(stderr, "obar: [service/volume] pa_context_new failed\n");
    updateSnapshot(unavailableSnapshot());
    logDisconnectedOnce();
    retry_at_ = std::chrono::steady_clock::now() + std::chrono::seconds(kRetrySeconds);
    return false;
  }

  pa_context_set_state_callback(context_, &VolumeService::contextStateCallback, this);
  pa_context_set_subscribe_callback(context_, &VolumeService::subscribeCallback, this);

  if (pa_context_connect(context_, nullptr, PA_CONTEXT_NOFLAGS, nullptr) < 0) {
    updateSnapshot(unavailableSnapshot());
    logDisconnectedOnce();
    resetContext();
    retry_at_ = std::chrono::steady_clock::now() + std::chrono::seconds(kRetrySeconds);
    return false;
  }
  return true;
}

void VolumeService::pump() {
  if (reset_pending_) {
    resetContext();
    reset_pending_ = false;
  }

  if (context_ == nullptr) {
    if (std::chrono::steady_clock::now() < retry_at_) {
      return;
    }
    if (!createContext()) {
      return;
    }
  }
  if (mainloop_ == nullptr || context_ == nullptr) {
    return;
  }

  if (server_info_retry_at_ != std::chrono::steady_clock::time_point{} &&
      pa_context_get_state(context_) == PA_CONTEXT_READY &&
      std::chrono::steady_clock::now() >= server_info_retry_at_) {
    server_info_retry_at_ = {};
    requestServerInfo();
  }

  const auto failPump = [this](const char* message) {
    std::fprintf(stderr, "obar: [service/volume] %s\n", message);
    updateSnapshot(unavailableSnapshot());
    logDisconnectedOnce();
    resetContext();
    retry_at_ = std::chrono::steady_clock::now() + std::chrono::seconds(kRetrySeconds);
  };

  if (pa_mainloop_prepare(mainloop_, 0) < 0) {
    failPump("pa_mainloop_prepare failed; retrying");
    return;
  }
  if (pa_mainloop_poll(mainloop_) < 0) {
    failPump("pa_mainloop_poll failed; retrying");
    return;
  }
  if (pa_mainloop_dispatch(mainloop_) < 0) {
    failPump("pa_mainloop_dispatch failed; retrying");
    return;
  }

  if (reset_pending_) {
    resetContext();
    reset_pending_ = false;
  }
}

void VolumeService::resetContext() {
  if (context_ != nullptr) {
    pa_context_set_state_callback(context_, nullptr, nullptr);
    pa_context_set_subscribe_callback(context_, nullptr, nullptr);
    pa_context_disconnect(context_);
    pa_context_unref(context_);
    context_ = nullptr;
  }
  have_cvolume_ = false;
  cvolume_ = pa_cvolume{};
  tracked_index_ = PA_INVALID_INDEX;
  server_info_retry_at_ = {};
}

void VolumeService::requestServerInfo() {
  if (context_ == nullptr) {
    return;
  }
  unrefOperation(pa_context_get_server_info(context_, &VolumeService::serverInfoCallback, this));
}

void VolumeService::requestSinkInfoByName(const std::string& name) {
  if (context_ == nullptr || name.empty()) {
    return;
  }
  unrefOperation(pa_context_get_sink_info_by_name(context_, name.c_str(),
                                                  &VolumeService::sinkInfoCallback, this));
}

void VolumeService::requestSinkInfoByIndex(std::uint32_t index) {
  if (context_ == nullptr) {
    return;
  }
  unrefOperation(
      pa_context_get_sink_info_by_index(context_, index, &VolumeService::sinkInfoCallback, this));
}

void VolumeService::applySinkInfo(const pa_sink_info& info) {
  VolumeSnapshot next;
  next.status_known = true;
  next.available = true;
  next.muted = info.mute != 0;
  next.volume = volumePercent(info.volume);
  next.sink_index = info.index;
  next.sink_name = info.name != nullptr ? std::string(info.name) : std::string();

  cvolume_ = info.volume;
  have_cvolume_ = info.volume.channels > 0;
  tracked_index_ = info.index;
  updateSnapshot(std::move(next));
}

void VolumeService::updateSnapshot(VolumeSnapshot next) {
  if (next == snapshot_) {
    return;
  }
  snapshot_ = std::move(next);
  if (callback_) {
    callback_();
  }
}

void VolumeService::logDisconnectedOnce() {
  if (failure_logged_) {
    return;
  }
  std::fprintf(stderr,
               "obar: [service/volume] audio server unavailable; volume shows -- (retrying)\n");
  failure_logged_ = true;
}

void VolumeService::contextStateCallback(pa_context* context, void* userdata) {
  auto* self = static_cast<VolumeService*>(userdata);
  if (self == nullptr || self->context_ != context) {
    return;
  }

  switch (pa_context_get_state(context)) {
  case PA_CONTEXT_READY: {
    self->failure_logged_ = false;
    self->reset_pending_ = false;
    self->server_info_retry_at_ = {};
    pa_operation* operation =
        pa_context_subscribe(context,
                             static_cast<pa_subscription_mask_t>(PA_SUBSCRIPTION_MASK_SINK |
                                                                 PA_SUBSCRIPTION_MASK_SERVER),
                             nullptr, nullptr);
    if (operation == nullptr) {
      std::fprintf(stderr, "obar: [service/volume] failed to subscribe to sink changes\n");
    } else {
      unrefOperation(operation);
    }
    self->requestServerInfo();
    break;
  }
  case PA_CONTEXT_FAILED:
  case PA_CONTEXT_TERMINATED:
    self->updateSnapshot(unavailableSnapshot());
    self->logDisconnectedOnce();
    self->reset_pending_ = true;
    self->retry_at_ = std::chrono::steady_clock::now() + std::chrono::seconds(kRetrySeconds);
    break;
  default:
    break;
  }
}

void VolumeService::subscribeCallback(pa_context* context, pa_subscription_event_type_t type,
                                      std::uint32_t index, void* userdata) {
  auto* self = static_cast<VolumeService*>(userdata);
  if (self == nullptr || self->context_ != context) {
    return;
  }

  switch (type & PA_SUBSCRIPTION_EVENT_FACILITY_MASK) {
  case PA_SUBSCRIPTION_EVENT_SERVER:
    self->requestServerInfo();
    break;
  case PA_SUBSCRIPTION_EVENT_SINK:
    if (self->tracked_index_ != PA_INVALID_INDEX && index == self->tracked_index_) {
      self->requestSinkInfoByIndex(index);
    }
    break;
  default:
    break;
  }
}

void VolumeService::serverInfoCallback(pa_context* context, const pa_server_info* info,
                                       void* userdata) {
  auto* self = static_cast<VolumeService*>(userdata);
  if (self == nullptr || self->context_ != context) {
    return;
  }
  const bool has_default_sink =
      info != nullptr && info->default_sink_name != nullptr && *info->default_sink_name != '\0';
  if (!has_default_sink) {
    self->updateSnapshot(volumeSnapshotForServerInfo(self->snapshot_, false));
    self->server_info_retry_at_ =
        std::chrono::steady_clock::now() + std::chrono::milliseconds(kServerInfoRetryMs);
    return;
  }
  self->server_info_retry_at_ = {};
  self->requestSinkInfoByName(info->default_sink_name);
}

void VolumeService::sinkInfoCallback(pa_context* context, const pa_sink_info* info, int eol,
                                     void* userdata) {
  auto* self = static_cast<VolumeService*>(userdata);
  if (self == nullptr || self->context_ != context) {
    return;
  }
  if (eol < 0) {
    std::fprintf(stderr, "obar: [service/volume] failed to read the default sink\n");
    self->updateSnapshot(volumeSnapshotForServerInfo(self->snapshot_, false));
    self->server_info_retry_at_ =
        std::chrono::steady_clock::now() + std::chrono::milliseconds(kServerInfoRetryMs);
    return;
  }
  if (eol > 0 || info == nullptr) {
    return;
  }
  self->applySinkInfo(*info);
}

void VolumeService::setVolumeCallback(pa_context* context, int success, void* userdata) {
  auto* self = static_cast<VolumeService*>(userdata);
  if (self == nullptr || self->context_ != context) {
    return;
  }
  if (success == 0) {
    std::fprintf(stderr, "obar: [service/volume] failed to set the sink volume\n");
  }
}

} // namespace obar
