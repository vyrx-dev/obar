#pragma once

#include <cstddef>
#include <functional>

#include "app/poll_source.h"

namespace obar {

class ClockService : public PollSource {
public:
  using ChangeCallback = std::function<void()>;

  ClockService() = default;
  ~ClockService() override;

  ClockService(const ClockService&) = delete;
  ClockService& operator=(const ClockService&) = delete;

  bool initialize(ChangeCallback callback, bool show_seconds);
  void shutdown();

  [[nodiscard]] std::size_t pollSourceCount() const override;
  [[nodiscard]] int pollFd(std::size_t index) const override;
  [[nodiscard]] short pollEvents(std::size_t index) const override;
  void dispatch(std::size_t index, short revents) override;

private:
  bool armNextBoundary();
  void disable(const char* message);

  int timer_fd_ = -1;
  bool show_seconds_ = false;
  ChangeCallback callback_;
};

} // namespace obar
