#include "services/system/system_monitor_service.h"

#include <poll.h>
#include <sys/timerfd.h>
#include <unistd.h>

#include <algorithm>
#include <cerrno>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <utility>

#include "services/system/temp_sensor.h"

namespace obar {

SystemMonitorService::~SystemMonitorService() {
  shutdown();
}

bool SystemMonitorService::initialize(ChangeCallback callback, int interval_seconds,
                                      std::vector<std::string> disk_paths,
                                      int preferred_thermal_zone) {
  shutdown();

  callback_ = std::move(callback);
  interval_seconds_ = std::clamp(interval_seconds, 1, 3600);
  preferred_thermal_zone_ = preferred_thermal_zone;

  for (std::string& path : disk_paths) {
    if (path.empty()) {
      path = "/";
    }
    if (std::ranges::find(disk_paths_, path) == disk_paths_.end()) {
      disk_paths_.push_back(path);
    }
  }
  if (disk_paths_.empty()) {
    disk_paths_.push_back("/");
  }

  timer_fd_ = timerfd_create(CLOCK_MONOTONIC, TFD_NONBLOCK | TFD_CLOEXEC);
  if (timer_fd_ < 0) {
    std::fprintf(stderr, "obar: [service/system] timerfd_create failed: %s\n",
                 std::strerror(errno));
    return false;
  }

  sample();

  struct itimerspec timer{};
  timer.it_interval.tv_sec = interval_seconds_;
  timer.it_value.tv_sec = interval_seconds_;
  if (timerfd_settime(timer_fd_, 0, &timer, nullptr) < 0) {
    std::fprintf(stderr, "obar: [service/system] timerfd_settime failed: %s\n",
                 std::strerror(errno));
    disable("failed to arm the sampling timer");
    return false;
  }

  active_ = true;
  return true;
}

void SystemMonitorService::shutdown() {
  if (timer_fd_ >= 0) {
    close(timer_fd_);
    timer_fd_ = -1;
  }
  active_ = false;
  callback_ = nullptr;
  disk_paths_.clear();
  disks_.clear();
  previous_cpu_.reset();
}

std::size_t SystemMonitorService::pollSourceCount() const {
  return active_ && timer_fd_ >= 0 ? 1 : 0;
}

int SystemMonitorService::pollFd(std::size_t index) const {
  return index == 0 ? timer_fd_ : -1;
}

short SystemMonitorService::pollEvents(std::size_t index) const {
  return index == 0 && timer_fd_ >= 0 ? POLLIN : 0;
}

void SystemMonitorService::dispatch(std::size_t index, short revents) {
  (void)index;
  if (!active_ || timer_fd_ < 0) {
    return;
  }
  if ((revents & (POLLERR | POLLHUP | POLLNVAL)) != 0) {
    disable("timerfd reported an error");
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
      disable("failed to read the timerfd");
      return;
    }
    break;
  }

  if (!expired) {
    return;
  }

  sample();
  if (callback_) {
    callback_();
  }
}

const SystemSnapshot& SystemMonitorService::snapshot() const {
  return snapshot_;
}

std::optional<DiskStats> SystemMonitorService::diskStats(std::string_view path) const {
  const std::string key = path.empty() ? std::string{"/"} : std::string(path);
  const auto iterator = disks_.find(key);
  if (iterator == disks_.end()) {
    return std::nullopt;
  }
  return iterator->second;
}

void SystemMonitorService::sample() {
  if (const auto current_cpu = readCpuTotals(); current_cpu.has_value()) {
    if (previous_cpu_.has_value()) {
      if (const auto usage = cpuUsageBetween(*previous_cpu_, *current_cpu); usage.has_value()) {
        snapshot_.cpu_usage_percent = *usage;
      }
    } else {
      snapshot_.cpu_usage_percent = 0.0;
    }
    previous_cpu_ = current_cpu;
  }

  if (const auto memory = readMeminfo(); memory.has_value()) {
    snapshot_.memory = *memory;
  }

  if (const auto temperature =
          readCpuTemperature("/sys/class/hwmon", "/sys/class/thermal", preferred_thermal_zone_);
      temperature.has_value()) {
    snapshot_.temperature_c = temperature->celsius;
  } else {
    snapshot_.temperature_c = std::nullopt;
  }

  for (const std::string& path : disk_paths_) {
    if (const auto stats = readDiskStats(path); stats.has_value()) {
      disks_[path] = *stats;
    } else {
      disks_.erase(path);
    }
  }
}

void SystemMonitorService::disable(const char* message) {
  std::fprintf(stderr, "obar: [service/system] %s: %s\n", message, std::strerror(errno));
  if (timer_fd_ >= 0) {
    close(timer_fd_);
    timer_fd_ = -1;
  }
  active_ = false;
}

} // namespace obar
