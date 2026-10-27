#include "services/battery/battery_service.h"

#include <poll.h>
#include <sys/timerfd.h>
#include <systemd/sd-bus.h>
#include <unistd.h>

#include <algorithm>
#include <cerrno>
#include <cmath>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <utility>

namespace obar {

namespace {

constexpr const char* kUPowerService = "org.freedesktop.UPower";
constexpr const char* kDisplayDevicePath = "/org/freedesktop/UPower/devices/DisplayDevice";
constexpr const char* kDeviceInterface = "org.freedesktop.UPower.Device";
constexpr const char* kPropertiesInterface = "org.freedesktop.DBus.Properties";
constexpr const char* kMatchRule =
    "type='signal',sender='org.freedesktop.UPower',path_namespace='/org/freedesktop/UPower'";

constexpr int kDefaultRefreshSeconds = 5;
constexpr std::uint64_t kMethodTimeoutUsec = 2 * 1000 * 1000;

BatteryState decodeState(std::uint32_t value) {
  switch (value) {
  case 1:
    return BatteryState::Charging;
  case 2:
    return BatteryState::Discharging;
  case 3:
    return BatteryState::Empty;
  case 4:
    return BatteryState::FullyCharged;
  case 5:
    return BatteryState::PendingCharge;
  case 6:
    return BatteryState::PendingDischarge;
  default:
    return BatteryState::Unknown;
  }
}

bool isVariantType(const char* contents, const char* expected) {
  return contents != nullptr && std::strcmp(contents, expected) == 0;
}

} // namespace

BatteryService::~BatteryService() {
  shutdown();
}

bool BatteryService::initialize(ChangeCallback callback, int interval_seconds) {
  shutdown();
  callback_ = std::move(callback);
  interval_seconds_ = interval_seconds > 0 ? interval_seconds : kDefaultRefreshSeconds;

  timer_fd_ = timerfd_create(CLOCK_MONOTONIC, TFD_NONBLOCK | TFD_CLOEXEC);
  if (timer_fd_ < 0) {
    std::fprintf(stderr, "obar: [service/battery] timerfd_create failed: %s\n",
                 std::strerror(errno));
    return false;
  }

  itimerspec timer{};
  timer.it_value.tv_sec = interval_seconds_;
  timer.it_interval.tv_sec = interval_seconds_;
  if (timerfd_settime(timer_fd_, 0, &timer, nullptr) < 0) {
    std::fprintf(stderr, "obar: [service/battery] timerfd_settime failed: %s\n",
                 std::strerror(errno));
    close(timer_fd_);
    timer_fd_ = -1;
    return false;
  }

  openBus();
  requestRefresh();
  return true;
}

void BatteryService::shutdown() {
  if (match_slot_ != nullptr) {
    sd_bus_slot_unref(match_slot_);
    match_slot_ = nullptr;
  }
  if (bus_ != nullptr) {
    sd_bus_flush_close_unref(bus_);
    bus_ = nullptr;
  }
  if (timer_fd_ >= 0) {
    close(timer_fd_);
    timer_fd_ = -1;
  }
  refresh_in_flight_ = false;
  refresh_pending_ = false;
  callback_ = nullptr;
}

std::size_t BatteryService::pollSourceCount() const {
  std::size_t count = timer_fd_ >= 0 ? 1 : 0;
  count += bus_ != nullptr ? 1 : 0;
  return count;
}

int BatteryService::pollFd(std::size_t index) const {
  if (timer_fd_ >= 0) {
    if (index == 0) {
      return timer_fd_;
    }
    --index;
  }
  if (index == 0 && bus_ != nullptr) {
    return sd_bus_get_fd(bus_);
  }
  return -1;
}

short BatteryService::pollEvents(std::size_t index) const {
  if (timer_fd_ >= 0) {
    if (index == 0) {
      return POLLIN;
    }
    --index;
  }
  if (index == 0 && bus_ != nullptr) {
    return static_cast<short>(sd_bus_get_events(bus_));
  }
  return 0;
}

void BatteryService::dispatch(std::size_t index, short revents) {
  std::size_t timer_index = 0;
  const bool has_timer = timer_fd_ >= 0;
  if (!has_timer) {
    timer_index = static_cast<std::size_t>(-1);
  }

  if (has_timer && index == timer_index) {
    if ((revents & (POLLERR | POLLHUP | POLLNVAL)) != 0) {
      std::fprintf(stderr,
                   "obar: [service/battery] timer fd failed (revents=0x%x); refresh disabled\n",
                   static_cast<unsigned>(revents));
      close(timer_fd_);
      timer_fd_ = -1;
      return;
    }
    if ((revents & POLLIN) == 0) {
      return;
    }

    std::uint64_t expirations = 0;
    while (read(timer_fd_, &expirations, sizeof(expirations)) < 0 && errno == EINTR) {
    }
    requestRefresh();
    return;
  }

  const std::size_t bus_index = has_timer ? 1 : 0;
  if (index != bus_index || bus_ == nullptr) {
    return;
  }

  if ((revents & (POLLERR | POLLHUP | POLLNVAL)) != 0) {
    std::fprintf(stderr,
                 "obar: [service/battery] system bus connection failed (revents=0x%x); "
                 "reconnecting\n",
                 static_cast<unsigned>(revents));
    resetBus();
    if (openBus()) {
      requestRefresh();
    }
    return;
  }
  if ((revents & POLLIN) == 0) {
    return;
  }

  for (;;) {
    const int result = sd_bus_process(bus_, nullptr);
    if (result < 0) {
      std::fprintf(stderr, "obar: [service/battery] sd_bus_process failed: %s\n",
                   std::strerror(-result));
      resetBus();
      if (openBus()) {
        requestRefresh();
      }
      return;
    }
    if (result == 0) {
      break;
    }
  }
  sd_bus_flush(bus_);
}

bool BatteryService::openBus() {
  if (bus_ != nullptr) {
    return true;
  }

  sd_bus* bus = nullptr;
  const int result = sd_bus_open_system(&bus);
  if (result < 0) {
    bus_ = nullptr;
    logFailureOnce("cannot connect to the system bus; battery shows --");
    return false;
  }
  bus_ = bus;

  const int timeout_result = sd_bus_set_method_call_timeout(bus_, kMethodTimeoutUsec);
  if (timeout_result < 0) {
    std::fprintf(stderr, "obar: [service/battery] sd_bus_set_method_call_timeout failed: %s\n",
                 std::strerror(-timeout_result));
  }

  const int match_result =
      sd_bus_add_match(bus_, &match_slot_, kMatchRule, &BatteryService::onPropertiesChanged, this);
  if (match_result < 0) {
    match_slot_ = nullptr;
    std::fprintf(stderr, "obar: [service/battery] sd_bus_add_match failed: %s\n",
                 std::strerror(-match_result));
  }
  sd_bus_flush(bus_);
  for (;;) {
    const int processed = sd_bus_process(bus_, nullptr);
    if (processed <= 0) {
      break;
    }
  }
  return true;
}

void BatteryService::resetBus() {
  if (match_slot_ != nullptr) {
    sd_bus_slot_unref(match_slot_);
    match_slot_ = nullptr;
  }
  if (bus_ != nullptr) {
    sd_bus_flush_close_unref(bus_);
    bus_ = nullptr;
  }
  refresh_in_flight_ = false;
  refresh_pending_ = false;
  updateSnapshot({});
}

void BatteryService::requestRefresh() {
  if (bus_ == nullptr && !openBus()) {
    return;
  }
  if (refresh_in_flight_) {
    refresh_pending_ = true;
    return;
  }

  refresh_in_flight_ = true;
  const int result = sd_bus_call_method_async(
      bus_, nullptr, kUPowerService, kDisplayDevicePath, kPropertiesInterface, "GetAll",
      &BatteryService::onGetAllReply, this, "s", kDeviceInterface);
  if (result < 0) {
    refresh_in_flight_ = false;
    std::fprintf(stderr, "obar: [service/battery] failed to queue UPower GetAll: %s\n",
                 std::strerror(-result));
    resetBus();
    return;
  }
  sd_bus_flush(bus_);
}

void BatteryService::updateSnapshot(BatterySnapshot next) {
  if (next == snapshot_) {
    return;
  }
  snapshot_ = std::move(next);
  if (callback_) {
    callback_();
  }
}

void BatteryService::logFailureOnce(const char* message) {
  if (failure_logged_) {
    return;
  }
  std::fprintf(stderr, "obar: [service/battery] %s\n", message);
  failure_logged_ = true;
}

int BatteryService::onPropertiesChanged(sd_bus_message* message, void* userdata,
                                        sd_bus_error* error) {
  (void)message;
  (void)error;
  auto* service = static_cast<BatteryService*>(userdata);
  if (service != nullptr) {
    service->requestRefresh();
  }
  return 0;
}

int BatteryService::onGetAllReply(sd_bus_message* message, void* userdata, sd_bus_error* error) {
  auto* service = static_cast<BatteryService*>(userdata);
  if (service == nullptr) {
    return 0;
  }

  service->refresh_in_flight_ = false;
  bool parsed = false;

  if ((error != nullptr && sd_bus_error_is_set(error)) ||
      (message != nullptr && sd_bus_message_is_method_error(message, nullptr) > 0)) {
    service->logFailureOnce("UPower display device is unavailable; battery shows --");
  } else if (message != nullptr) {
    BatterySnapshot next;
    parsed = parseProperties(message, next);
    if (parsed) {
      next.available = true;
      service->failure_logged_ = false;
      service->updateSnapshot(std::move(next));
    } else {
      service->logFailureOnce("cannot parse UPower display device properties; battery shows --");
    }
  }

  if (!parsed) {
    service->updateSnapshot({});
  }

  if (service->refresh_pending_) {
    service->refresh_pending_ = false;
    service->requestRefresh();
  }
  return 0;
}

bool BatteryService::parseProperties(sd_bus_message* message, BatterySnapshot& snapshot) {
  int result = sd_bus_message_enter_container(message, SD_BUS_TYPE_ARRAY, "{sv}");
  if (result <= 0) {
    return false;
  }

  double percentage = 0.0;
  double energy_rate = 0.0;
  std::uint32_t state = 0;
  int is_present = 0;
  int power_supply = 0;

  for (;;) {
    result = sd_bus_message_enter_container(message, SD_BUS_TYPE_DICT_ENTRY, "sv");
    if (result < 0) {
      return false;
    }
    if (result == 0) {
      break;
    }

    const char* key = nullptr;
    result = sd_bus_message_read(message, "s", &key);
    if (result <= 0 || key == nullptr) {
      return false;
    }

    char type = 0;
    const char* contents = nullptr;
    result = sd_bus_message_peek_type(message, &type, &contents);
    if (result <= 0) {
      return false;
    }

    const std::string_view name(key);
    if (type != SD_BUS_TYPE_VARIANT) {
      if (sd_bus_message_skip(message, "v") < 0) {
        return false;
      }
    } else if (name == "Percentage" && isVariantType(contents, "d")) {
      if (sd_bus_message_read(message, "v", "d", &percentage) < 0) {
        return false;
      }
    } else if (name == "State" && isVariantType(contents, "u")) {
      if (sd_bus_message_read(message, "v", "u", &state) < 0) {
        return false;
      }
    } else if (name == "IsPresent" && isVariantType(contents, "b")) {
      if (sd_bus_message_read(message, "v", "b", &is_present) < 0) {
        return false;
      }
    } else if (name == "PowerSupply" && isVariantType(contents, "b")) {
      if (sd_bus_message_read(message, "v", "b", &power_supply) < 0) {
        return false;
      }
    } else if (name == "EnergyRate" && isVariantType(contents, "d")) {
      if (sd_bus_message_read(message, "v", "d", &energy_rate) < 0) {
        return false;
      }
    } else if (sd_bus_message_skip(message, "v") < 0) {
      return false;
    }

    if (sd_bus_message_exit_container(message) < 0) {
      return false;
    }
  }

  if (sd_bus_message_exit_container(message) < 0) {
    return false;
  }

  snapshot.present = is_present != 0 && power_supply != 0;
  snapshot.capacity = std::clamp(static_cast<int>(std::lround(percentage)), 0, 100);
  snapshot.state = decodeState(state);
  snapshot.power_w = std::abs(energy_rate);
  return true;
}

} // namespace obar
