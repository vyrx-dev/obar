#include "services/clock/clock_service.h"

#include <poll.h>
#include <sys/timerfd.h>
#include <time.h>
#include <unistd.h>

#include <cerrno>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <utility>

namespace obar {

ClockService::~ClockService() {
  shutdown();
}

bool ClockService::initialize(ChangeCallback callback, bool show_seconds) {
  shutdown();
  callback_ = std::move(callback);
  show_seconds_ = show_seconds;

  timer_fd_ = timerfd_create(CLOCK_REALTIME, TFD_NONBLOCK | TFD_CLOEXEC);
  if (timer_fd_ < 0) {
    std::fprintf(stderr, "obar: [service/clock] timerfd_create failed: %s\n", std::strerror(errno));
    return false;
  }
  if (!armNextBoundary()) {
    return false;
  }
  return true;
}

void ClockService::shutdown() {
  if (timer_fd_ >= 0) {
    close(timer_fd_);
    timer_fd_ = -1;
  }
  callback_ = nullptr;
}

std::size_t ClockService::pollSourceCount() const {
  return timer_fd_ >= 0 ? 1 : 0;
}

int ClockService::pollFd(std::size_t index) const {
  return index == 0 ? timer_fd_ : -1;
}

short ClockService::pollEvents(std::size_t index) const {
  return index == 0 && timer_fd_ >= 0 ? POLLIN : 0;
}

void ClockService::dispatch(std::size_t index, short revents) {
  (void)index;
  if (timer_fd_ < 0) {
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

  if (!armNextBoundary()) {
    return;
  }
  if (expired && callback_) {
    callback_();
  }
}

bool ClockService::armNextBoundary() {
  if (timer_fd_ < 0) {
    return false;
  }

  struct timespec now{};
  if (clock_gettime(CLOCK_REALTIME, &now) != 0) {
    disable("clock_gettime failed");
    return false;
  }

  struct itimerspec timer{};
  if (show_seconds_) {
    timer.it_value.tv_sec = now.tv_sec + 1;
  } else {
    timer.it_value.tv_sec = (now.tv_sec / 60 + 1) * 60;
  }
  timer.it_value.tv_nsec = 0;

  if (timerfd_settime(timer_fd_, TFD_TIMER_ABSTIME, &timer, nullptr) < 0) {
    disable("timerfd_settime failed");
    return false;
  }
  return true;
}

void ClockService::disable(const char* message) {
  std::fprintf(stderr, "obar: [service/clock] %s: %s\n", message, std::strerror(errno));
  if (timer_fd_ >= 0) {
    close(timer_fd_);
    timer_fd_ = -1;
  }
}

} // namespace obar
