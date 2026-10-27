#include "app/frame_timer.h"

#include <poll.h>
#include <sys/timerfd.h>
#include <unistd.h>

#include <cerrno>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <utility>

namespace obar {

namespace {

constexpr long kTickNanoseconds = 16'000'000L;

} // namespace

FrameTimer::~FrameTimer() {
  shutdown();
}

bool FrameTimer::initialize(TickCallback callback) {
  shutdown();

  callback_ = std::move(callback);
  timer_fd_ = timerfd_create(CLOCK_MONOTONIC, TFD_NONBLOCK | TFD_CLOEXEC);
  if (timer_fd_ < 0) {
    std::fprintf(stderr, "obar: [app/frame] timerfd_create failed: %s\n", std::strerror(errno));
    return false;
  }
  return true;
}

void FrameTimer::request() {
  if (timer_fd_ < 0 || armed_) {
    return;
  }

  struct itimerspec timer{};
  timer.it_value.tv_sec = 0;
  timer.it_value.tv_nsec = kTickNanoseconds;
  if (timerfd_settime(timer_fd_, 0, &timer, nullptr) < 0) {
    std::fprintf(stderr, "obar: [app/frame] timerfd_settime failed: %s\n", std::strerror(errno));
    return;
  }
  armed_ = true;
}

void FrameTimer::stop() {
  if (timer_fd_ >= 0) {
    struct itimerspec timer{};
    if (timerfd_settime(timer_fd_, 0, &timer, nullptr) < 0) {
      std::fprintf(stderr, "obar: [app/frame] failed to disarm the timer: %s\n",
                   std::strerror(errno));
    }
  }
  armed_ = false;
}

void FrameTimer::shutdown() {
  callback_ = nullptr;
  if (timer_fd_ >= 0) {
    close(timer_fd_);
    timer_fd_ = -1;
  }
  armed_ = false;
}

std::size_t FrameTimer::pollSourceCount() const {
  return timer_fd_ >= 0 ? 1 : 0;
}

int FrameTimer::pollFd(std::size_t index) const {
  return index == 0 ? timer_fd_ : -1;
}

short FrameTimer::pollEvents(std::size_t index) const {
  return index == 0 && timer_fd_ >= 0 ? POLLIN : 0;
}

void FrameTimer::dispatch(std::size_t index, short revents) {
  (void)index;
  if (timer_fd_ < 0) {
    return;
  }
  if ((revents & (POLLERR | POLLHUP | POLLNVAL)) != 0) {
    stop();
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
      stop();
      return;
    }
    break;
  }

  if (!expired) {
    return;
  }

  armed_ = false;
  if (callback_) {
    callback_();
  }
}

} // namespace obar
