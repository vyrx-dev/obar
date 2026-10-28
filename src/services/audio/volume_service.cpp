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
constexpr int kFastPumpDelayMs = 10;
constexpr int kFastPumpWindowMs = 250;
constexpr int kOptimisticWindowMs = 300;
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
  pa_mainloop_set_poll_func(mainloop_, &VolumeService::pollCallback, this);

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
  default_sink_name_.clear();
  sink_candidates_.clear();
  pulse_pollfds_.clear();
  sink_list_pending_ = false;
  snapshot_ = {};
  failure_logged_ = false;
  lookup_failure_logged_ = false;
  optimistic_pending_ = false;
  optimistic_until_ = {};
  fast_pump_until_ = {};
  retry_at_ = {};
  server_info_retry_at_ = {};
}

std::size_t VolumeService::pollSourceCount() const {
  if (!active_ || timer_fd_ < 0) {
    return 0;
  }
  return 1 + pulse_pollfds_.size();
}

int VolumeService::pollFd(std::size_t index) const {
  if (!active_ || timer_fd_ < 0) {
    return -1;
  }
  if (index == 0) {
    return timer_fd_;
  }
  const std::size_t pulse_index = index - 1;
  return pulse_index < pulse_pollfds_.size() ? pulse_pollfds_[pulse_index].fd : -1;
}

short VolumeService::pollEvents(std::size_t index) const {
  if (!active_ || timer_fd_ < 0) {
    return 0;
  }
  if (index == 0) {
    return POLLIN;
  }
  const std::size_t pulse_index = index - 1;
  return pulse_index < pulse_pollfds_.size() ? pulse_pollfds_[pulse_index].events : 0;
}

void VolumeService::dispatch(std::size_t index, short revents) {
  if (!active_ || timer_fd_ < 0 || index >= pollSourceCount()) {
    return;
  }

  if (index != 0) {
    // A libpulse-owned fd woke the main poll; let the library consume it.
    pump();
    return;
  }

  if ((revents & (POLLERR | POLLHUP | POLLNVAL)) != 0) {
    std::fprintf(stderr,
                 "obar: [service/volume] timer fd failed (revents=0x%x); refresh disabled\n",
                 static_cast<unsigned>(revents));
    close(timer_fd_);
    timer_fd_ = -1;
    active_ = false;
    pulse_pollfds_.clear();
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
      pulse_pollfds_.clear();
      updateSnapshot(unavailableSnapshot());
      return;
    }
    break;
  }

  if (expired) {
    pump();
  }
}

int VolumeService::pollCallback(struct pollfd* fds, unsigned long count, int timeout,
                                void* userdata) {
  auto* self = static_cast<VolumeService*>(userdata);
  if (self != nullptr) {
    self->capturePollFds(fds, count);
  }
  int result = 0;
  do {
    result = ::poll(fds, static_cast<nfds_t>(count), timeout);
  } while (result < 0 && errno == EINTR);
  return result;
}

void VolumeService::capturePollFds(const struct pollfd* fds, unsigned long count) {
  if (fds == nullptr || count == 0) {
    pulse_pollfds_.clear();
    return;
  }
  pulse_pollfds_.assign(fds, fds + count);
}

bool VolumeService::adjustVolume(int delta_percent) {
  if (!snapshot_.available || context_ == nullptr || !have_cvolume_ ||
      tracked_index_ == PA_INVALID_INDEX || pa_context_get_state(context_) != PA_CONTEXT_READY) {
    return false;
  }

  const int current = std::clamp(snapshot_.volume, 0, 100);
  const int target = std::clamp(current + delta_percent, 0, 100);

  pa_cvolume updated = cvolume_;
  pa_cvolume_set(&updated, updated.channels, volumeValueForPercent(target));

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

  optimistic_pending_ = true;
  optimistic_volume_ = target;
  optimistic_until_ =
      std::chrono::steady_clock::now() + std::chrono::milliseconds(kOptimisticWindowMs);

  // The mainloop is poll-driven, so flush the queued set request immediately
  // instead of waiting for the next 500 ms timer expiration.
  scheduleFastPump();
  pump();
  return true;
}

void VolumeService::armTimer(int delay_ms) {
  if (timer_fd_ < 0) {
    return;
  }
  itimerspec timer{};
  const int delay = std::max(delay_ms, 1);
  timer.it_value.tv_sec = delay / 1000;
  timer.it_value.tv_nsec = static_cast<long>(delay % 1000) * 1000000L;
  timer.it_interval.tv_sec = kPumpIntervalMs / 1000;
  timer.it_interval.tv_nsec = static_cast<long>(kPumpIntervalMs % 1000) * 1000000L;
  if (timerfd_settime(timer_fd_, 0, &timer, nullptr) < 0) {
    std::fprintf(stderr, "obar: [service/volume] timerfd_settime failed: %s\n",
                 std::strerror(errno));
  }
}

void VolumeService::scheduleFastPump() {
  fast_pump_until_ =
      std::chrono::steady_clock::now() + std::chrono::milliseconds(kFastPumpWindowMs);
  armTimer(kFastPumpDelayMs);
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

  const auto now = std::chrono::steady_clock::now();
  if (optimistic_pending_ && now >= optimistic_until_) {
    optimistic_pending_ = false;
    if (tracked_index_ != PA_INVALID_INDEX) {
      requestSinkInfoByIndex(tracked_index_);
    }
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

  // Drive the connect/authorize handshake with short pumps too. Once the
  // context is READY, normal requests schedule their own short bursts.
  const pa_context_state_t context_state = pa_context_get_state(context_);
  if (context_state != PA_CONTEXT_READY && context_state != PA_CONTEXT_FAILED &&
      context_state != PA_CONTEXT_TERMINATED) {
    fast_pump_until_ = now + std::chrono::milliseconds(kFastPumpWindowMs);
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

  // Keep a short burst of fast pumps after a request or change so replies are
  // processed in milliseconds; idle falls back to the 500 ms timer.
  if (std::chrono::steady_clock::now() < fast_pump_until_) {
    armTimer(kFastPumpDelayMs);
  } else {
    fast_pump_until_ = {};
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
  sink_list_pending_ = false;
  sink_candidates_.clear();
  pulse_pollfds_.clear();
  default_sink_name_.clear();
  lookup_failure_logged_ = false;
  optimistic_pending_ = false;
  optimistic_until_ = {};
}

void VolumeService::requestServerInfo() {
  if (context_ == nullptr || pa_context_get_state(context_) != PA_CONTEXT_READY) {
    return;
  }
  pa_operation* operation =
      pa_context_get_server_info(context_, &VolumeService::serverInfoCallback, this);
  if (operation == nullptr) {
    scheduleSinkLookupRetry();
    return;
  }
  unrefOperation(operation);
  scheduleFastPump();
}

void VolumeService::requestSinkInfoByName(const std::string& name) {
  if (name.empty()) {
    requestSinkInfoList();
    return;
  }
  if (context_ == nullptr || pa_context_get_state(context_) != PA_CONTEXT_READY) {
    return;
  }
  pa_operation* operation = pa_context_get_sink_info_by_name(
      context_, name.c_str(), &VolumeService::sinkInfoCallback, this);
  if (operation == nullptr) {
    requestSinkInfoList();
    return;
  }
  unrefOperation(operation);
  scheduleFastPump();
}

void VolumeService::requestSinkInfoByIndex(std::uint32_t index) {
  if (context_ == nullptr || index == PA_INVALID_INDEX ||
      pa_context_get_state(context_) != PA_CONTEXT_READY) {
    return;
  }
  pa_operation* operation =
      pa_context_get_sink_info_by_index(context_, index, &VolumeService::sinkInfoCallback, this);
  if (operation == nullptr) {
    requestSinkInfoList();
    return;
  }
  unrefOperation(operation);
  scheduleFastPump();
}

void VolumeService::requestSinkInfoList() {
  if (context_ == nullptr || sink_list_pending_ ||
      pa_context_get_state(context_) != PA_CONTEXT_READY) {
    return;
  }
  sink_list_pending_ = true;
  sink_candidates_.clear();
  pa_operation* operation =
      pa_context_get_sink_info_list(context_, &VolumeService::sinkListCallback, this);
  if (operation == nullptr) {
    sink_list_pending_ = false;
    sink_candidates_.clear();
    logSinkLookupFailureOnce("failed to list audio sinks; retrying");
    scheduleSinkLookupRetry();
    return;
  }
  unrefOperation(operation);
  scheduleFastPump();
}

void VolumeService::applySinkInfo(const pa_sink_info& info) {
  applySinkData(info.index, info.name != nullptr ? std::string(info.name) : std::string(),
                info.mute != 0, info.volume);
}

void VolumeService::applySinkData(std::uint32_t index, const std::string& name, bool muted,
                                  const pa_cvolume& volume) {
  const int reported_volume = volumePercentFromAverage(pa_cvolume_avg(&volume));
  const auto now = std::chrono::steady_clock::now();
  const bool optimistic = optimistic_pending_ && now < optimistic_until_;
  if (optimistic_pending_ && (!optimistic || reported_volume == optimistic_volume_)) {
    optimistic_pending_ = false;
  }

  VolumeSnapshot next;
  next.status_known = true;
  next.available = true;
  next.muted = muted;
  next.volume = optimistic ? optimistic_volume_ : reported_volume;
  next.sink_index = index;
  next.sink_name = name;

  cvolume_ = volume;
  have_cvolume_ = volume.channels > 0;
  tracked_index_ = index;
  lookup_failure_logged_ = false;
  // Only a server-info reply with a real default name, or a list match against
  // that name, settles the lookup. A single-sink guess while the default name
  // is still unknown must keep retrying so it cannot stick on the wrong sink.
  if (!default_sink_name_.empty() && name == default_sink_name_) {
    server_info_retry_at_ = {};
  }
  updateSnapshot(std::move(next));
}

void VolumeService::scheduleSinkLookupRetry() {
  server_info_retry_at_ =
      std::chrono::steady_clock::now() + std::chrono::milliseconds(kServerInfoRetryMs);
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

void VolumeService::logSinkLookupFailureOnce(const char* message) {
  if (lookup_failure_logged_) {
    return;
  }
  std::fprintf(stderr, "obar: [service/volume] %s\n", message);
  lookup_failure_logged_ = true;
}

void VolumeService::contextStateCallback(pa_context* context, void* userdata) {
  auto* self = static_cast<VolumeService*>(userdata);
  if (self == nullptr || self->context_ != context) {
    return;
  }

  switch (pa_context_get_state(context)) {
  case PA_CONTEXT_READY: {
    self->failure_logged_ = false;
    self->lookup_failure_logged_ = false;
    self->reset_pending_ = false;
    self->server_info_retry_at_ = {};
    self->optimistic_pending_ = false;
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
  case PA_SUBSCRIPTION_EVENT_SINK: {
    const bool tracked = self->tracked_index_ != PA_INVALID_INDEX && index == self->tracked_index_;
    switch (type & PA_SUBSCRIPTION_EVENT_TYPE_MASK) {
    case PA_SUBSCRIPTION_EVENT_REMOVE:
      if (tracked) {
        self->tracked_index_ = PA_INVALID_INDEX;
        self->have_cvolume_ = false;
        self->optimistic_pending_ = false;
      }
      // The default sink usually changes with a removal; re-resolve it even if
      // the removed sink was not the one currently tracked.
      self->requestServerInfo();
      break;
    case PA_SUBSCRIPTION_EVENT_NEW:
      self->requestServerInfo();
      break;
    case PA_SUBSCRIPTION_EVENT_CHANGE:
    default:
      if (tracked) {
        self->requestSinkInfoByIndex(index);
      } else if (self->tracked_index_ == PA_INVALID_INDEX) {
        self->requestServerInfo();
      }
      break;
    }
    break;
  }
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
    self->default_sink_name_.clear();
    self->updateSnapshot(volumeSnapshotForServerInfo(self->snapshot_, false));
    // The server may transiently report no default while a device changes.
    // Ask for the full sink list so a single existing sink can be recovered.
    self->requestSinkInfoList();
    if (self->sink_list_pending_) {
      self->scheduleSinkLookupRetry();
    }
    return;
  }
  self->default_sink_name_ = info->default_sink_name;
  self->server_info_retry_at_ = {};
  if (self->snapshot_.available && self->tracked_index_ != PA_INVALID_INDEX &&
      self->snapshot_.sink_name == self->default_sink_name_) {
    self->requestSinkInfoByIndex(self->tracked_index_);
  } else {
    self->requestSinkInfoByName(self->default_sink_name_);
  }
}

void VolumeService::sinkInfoCallback(pa_context* context, const pa_sink_info* info, int eol,
                                     void* userdata) {
  auto* self = static_cast<VolumeService*>(userdata);
  if (self == nullptr || self->context_ != context) {
    return;
  }
  if (eol < 0) {
    self->logSinkLookupFailureOnce("failed to read the default sink; retrying with the sink list");
    self->requestSinkInfoList();
    if (self->sink_list_pending_) {
      self->scheduleSinkLookupRetry();
    }
    return;
  }
  if (eol > 0 || info == nullptr) {
    return;
  }
  self->applySinkInfo(*info);
}

void VolumeService::sinkListCallback(pa_context* context, const pa_sink_info* info, int eol,
                                     void* userdata) {
  auto* self = static_cast<VolumeService*>(userdata);
  if (self == nullptr || self->context_ != context) {
    return;
  }
  if (eol < 0) {
    self->sink_list_pending_ = false;
    self->sink_candidates_.clear();
    self->logSinkLookupFailureOnce("failed to list audio sinks; retrying");
    self->scheduleSinkLookupRetry();
    if (!self->snapshot_.available) {
      self->updateSnapshot(volumeSnapshotForServerInfo(self->snapshot_, false));
    }
    return;
  }
  if (eol == 0) {
    if (info != nullptr) {
      self->sink_candidates_.push_back(
          {.index = info->index,
           .name = info->name != nullptr ? std::string(info->name) : std::string(),
           .muted = info->mute != 0,
           .volume = info->volume});
    }
    return;
  }

  self->sink_list_pending_ = false;

  if (self->sink_candidates_.empty()) {
    self->tracked_index_ = PA_INVALID_INDEX;
    self->have_cvolume_ = false;
    self->optimistic_pending_ = false;
    self->updateSnapshot(unavailableSnapshot());
    self->scheduleSinkLookupRetry();
    return;
  }

  std::vector<std::string_view> names;
  names.reserve(self->sink_candidates_.size());
  for (const SinkCandidate& candidate : self->sink_candidates_) {
    names.push_back(candidate.name);
  }

  std::size_t selected = selectDefaultSink(self->default_sink_name_, names);
  if (selected == kNoSink) {
    // The default name can be stale for a moment during a device switch.
    // Keep the already-tracked sink if it is still present rather than
    // replacing a good snapshot with a different device.
    for (std::size_t index = 0; index < self->sink_candidates_.size(); ++index) {
      if (self->sink_candidates_[index].index == self->tracked_index_) {
        selected = index;
        break;
      }
    }
  }
  if (selected == kNoSink && !self->snapshot_.sink_name.empty()) {
    for (std::size_t index = 0; index < self->sink_candidates_.size(); ++index) {
      if (self->sink_candidates_[index].name == self->snapshot_.sink_name) {
        selected = index;
        break;
      }
    }
  }
  if (selected == kNoSink && !self->snapshot_.available) {
    // Audio exists but the default is unknown; recover with the first sink
    // instead of leaving the widget permanently at "--".
    selected = 0;
  }
  if (selected == kNoSink) {
    self->logSinkLookupFailureOnce("default audio sink not found in the sink list; retrying");
    self->scheduleSinkLookupRetry();
    return;
  }

  const SinkCandidate& candidate = self->sink_candidates_[selected];
  self->applySinkData(candidate.index, candidate.name, candidate.muted, candidate.volume);
}

void VolumeService::setVolumeCallback(pa_context* context, int success, void* userdata) {
  auto* self = static_cast<VolumeService*>(userdata);
  if (self == nullptr || self->context_ != context) {
    return;
  }
  if (success == 0) {
    self->optimistic_pending_ = false;
    std::fprintf(stderr, "obar: [service/volume] failed to set the sink volume\n");
  }
  if (self->tracked_index_ != PA_INVALID_INDEX) {
    self->requestSinkInfoByIndex(self->tracked_index_);
  }
}

} // namespace obar
