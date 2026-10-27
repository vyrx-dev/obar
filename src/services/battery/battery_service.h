#pragma once

#include <cstddef>
#include <functional>

#include "app/poll_source.h"
#include "services/battery/battery_state.h"

struct sd_bus;
struct sd_bus_error;
struct sd_bus_message;
struct sd_bus_slot;

namespace obar {

class BatteryService : public PollSource {
public:
  using ChangeCallback = std::function<void()>;

  BatteryService() = default;
  ~BatteryService() override;

  BatteryService(const BatteryService&) = delete;
  BatteryService& operator=(const BatteryService&) = delete;

  bool initialize(ChangeCallback callback, int interval_seconds = 5);
  void shutdown();

  [[nodiscard]] std::size_t pollSourceCount() const override;
  [[nodiscard]] int pollFd(std::size_t index) const override;
  [[nodiscard]] short pollEvents(std::size_t index) const override;
  void dispatch(std::size_t index, short revents) override;

  [[nodiscard]] const BatterySnapshot& snapshot() const {
    return snapshot_;
  }

private:
  bool openBus();
  void resetBus();
  void requestRefresh();
  void updateSnapshot(BatterySnapshot next);
  void logFailureOnce(const char* message);

  static int onPropertiesChanged(sd_bus_message* message, void* userdata, sd_bus_error* error);
  static int onGetAllReply(sd_bus_message* message, void* userdata, sd_bus_error* error);
  static bool parseProperties(sd_bus_message* message, BatterySnapshot& snapshot);

  sd_bus* bus_ = nullptr;
  sd_bus_slot* match_slot_ = nullptr;
  int timer_fd_ = -1;
  int interval_seconds_ = 5;
  bool refresh_in_flight_ = false;
  bool refresh_pending_ = false;
  bool failure_logged_ = false;
  BatterySnapshot snapshot_;
  ChangeCallback callback_;
};

} // namespace obar
