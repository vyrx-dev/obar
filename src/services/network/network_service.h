#pragma once

#include <cstddef>
#include <functional>

#include "app/poll_source.h"
#include "services/network/network_state.h"

struct sd_bus;

namespace obar {

class NetworkService : public PollSource {
public:
  using ChangeCallback = std::function<void()>;

  NetworkService() = default;
  ~NetworkService() override;

  NetworkService(const NetworkService&) = delete;
  NetworkService& operator=(const NetworkService&) = delete;

  void initialize(ChangeCallback callback, int interval_seconds = 3);
  void shutdown();

  [[nodiscard]] std::size_t pollSourceCount() const override;
  [[nodiscard]] int pollFd(std::size_t index) const override;
  [[nodiscard]] short pollEvents(std::size_t index) const override;
  void dispatch(std::size_t index, short revents) override;

  [[nodiscard]] const NetworkSnapshot& snapshot() const {
    return snapshot_;
  }

private:
  void refresh();
  [[nodiscard]] NetworkSnapshot querySnapshot();
  void logFailureOnce(const char* message);

  sd_bus* bus_ = nullptr;
  int timer_fd_ = -1;
  NetworkSnapshot snapshot_;
  ChangeCallback callback_;
  bool failure_logged_ = false;
};

} // namespace obar
