#pragma once

#include <cstddef>
#include <functional>

#include "app/poll_source.h"

namespace obar {

class FrameTimer : public PollSource {
public:
  using TickCallback = std::function<void()>;

  FrameTimer() = default;
  ~FrameTimer() override;

  FrameTimer(const FrameTimer&) = delete;
  FrameTimer& operator=(const FrameTimer&) = delete;

  bool initialize(TickCallback callback);
  void request();
  void stop();
  void shutdown();

  [[nodiscard]] std::size_t pollSourceCount() const override;
  [[nodiscard]] int pollFd(std::size_t index) const override;
  [[nodiscard]] short pollEvents(std::size_t index) const override;
  void dispatch(std::size_t index, short revents) override;

private:
  int timer_fd_ = -1;
  bool armed_ = false;
  TickCallback callback_;
};

} // namespace obar
