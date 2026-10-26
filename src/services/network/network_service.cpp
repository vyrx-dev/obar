#include "services/network/network_service.h"

#include <poll.h>
#include <sys/timerfd.h>
#include <systemd/sd-bus.h>
#include <unistd.h>

#include <cerrno>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <optional>
#include <utility>

namespace obar {

namespace {

constexpr const char* kNetworkManagerService = "org.freedesktop.NetworkManager";
constexpr const char* kManagerPath = "/org/freedesktop/NetworkManager";
constexpr const char* kManagerInterface = "org.freedesktop.NetworkManager";
constexpr const char* kActiveConnectionInterface =
    "org.freedesktop.NetworkManager.Connection.Active";
constexpr const char* kDeviceInterface = "org.freedesktop.NetworkManager.Device";
constexpr const char* kWirelessDeviceInterface = "org.freedesktop.NetworkManager.Device.Wireless";
constexpr const char* kAccessPointInterface = "org.freedesktop.NetworkManager.AccessPoint";

constexpr int kDefaultRefreshSeconds = 3;
constexpr std::uint64_t kMethodTimeoutUsec = 50 * 1000;

std::optional<std::string> getStringProperty(sd_bus* bus, const char* path, const char* interface,
                                             const char* property) {
  sd_bus_error error{};
  char* value = nullptr;
  const int result = sd_bus_get_property_string(bus, kNetworkManagerService, path, interface,
                                                property, &error, &value);
  std::optional<std::string> output;
  if (result >= 0) {
    output = value != nullptr ? std::string(value) : std::string();
  }
  std::free(value);
  sd_bus_error_free(&error);
  return output;
}

std::optional<std::string> getObjectPathProperty(sd_bus* bus, const char* path,
                                                 const char* interface, const char* property) {
  sd_bus_error error{};
  sd_bus_message* reply = nullptr;
  int result = sd_bus_get_property(bus, kNetworkManagerService, path, interface, property, &error,
                                   &reply, "o");
  std::optional<std::string> output;
  if (result >= 0) {
    const char* value = nullptr;
    result = sd_bus_message_read(reply, "o", &value);
    if (result >= 0 && value != nullptr) {
      output = std::string(value);
    }
  }
  if (reply != nullptr) {
    sd_bus_message_unref(reply);
  }
  sd_bus_error_free(&error);
  return output;
}

std::optional<std::string> firstDevicePath(sd_bus* bus, const char* active_connection_path) {
  sd_bus_error error{};
  sd_bus_message* reply = nullptr;
  int result = sd_bus_get_property(bus, kNetworkManagerService, active_connection_path,
                                   kActiveConnectionInterface, "Devices", &error, &reply, "ao");
  std::optional<std::string> output;
  if (result >= 0) {
    result = sd_bus_message_enter_container(reply, SD_BUS_TYPE_ARRAY, "o");
    if (result > 0) {
      const char* value = nullptr;
      if (sd_bus_message_read(reply, "o", &value) > 0 && value != nullptr) {
        output = std::string(value);
      }
      sd_bus_message_exit_container(reply);
    }
  }
  if (reply != nullptr) {
    sd_bus_message_unref(reply);
  }
  sd_bus_error_free(&error);
  return output;
}

std::optional<std::string> getSsidProperty(sd_bus* bus, const char* access_point_path) {
  sd_bus_error error{};
  sd_bus_message* reply = nullptr;
  int result = sd_bus_get_property(bus, kNetworkManagerService, access_point_path,
                                   kAccessPointInterface, "Ssid", &error, &reply, "ay");
  std::optional<std::string> output;
  if (result >= 0) {
    const void* data = nullptr;
    std::size_t size = 0;
    result = sd_bus_message_read_array(reply, 'y', &data, &size);
    if (result >= 0 && data != nullptr && size > 0) {
      output = std::string(static_cast<const char*>(data), size);
    }
  }
  if (reply != nullptr) {
    sd_bus_message_unref(reply);
  }
  sd_bus_error_free(&error);
  return output;
}

} // namespace

NetworkService::~NetworkService() {
  shutdown();
}

void NetworkService::initialize(ChangeCallback callback, int interval_seconds) {
  callback_ = std::move(callback);
  const int refresh_seconds = interval_seconds > 0 ? interval_seconds : kDefaultRefreshSeconds;

  timer_fd_ = timerfd_create(CLOCK_MONOTONIC, TFD_NONBLOCK | TFD_CLOEXEC);
  if (timer_fd_ < 0) {
    std::fprintf(stderr, "obar: [service/network] timerfd_create failed: %s\n",
                 std::strerror(errno));
    return;
  }

  itimerspec timer{};
  timer.it_value.tv_sec = refresh_seconds;
  timer.it_interval.tv_sec = refresh_seconds;
  if (timerfd_settime(timer_fd_, 0, &timer, nullptr) < 0) {
    std::fprintf(stderr, "obar: [service/network] timerfd_settime failed: %s\n",
                 std::strerror(errno));
    close(timer_fd_);
    timer_fd_ = -1;
    return;
  }

  // The system bus is opened once. Individual property reads below are
  // synchronous with a 50 ms method timeout; this is a temporary simplification
  // until the service moves to asynchronous sd-bus calls.
  if (sd_bus_open_system(&bus_) < 0) {
    bus_ = nullptr;
    logFailureOnce("cannot connect to the system bus; network shows disconnected");
  } else {
    const int timeout_result = sd_bus_set_method_call_timeout(bus_, kMethodTimeoutUsec);
    if (timeout_result < 0) {
      std::fprintf(stderr, "obar: [service/network] sd_bus_set_method_call_timeout failed: %s\n",
                   std::strerror(-timeout_result));
    }
  }

  refresh();
}

void NetworkService::shutdown() {
  if (timer_fd_ >= 0) {
    close(timer_fd_);
    timer_fd_ = -1;
  }
  if (bus_ != nullptr) {
    sd_bus_flush_close_unref(bus_);
    bus_ = nullptr;
  }
  callback_ = nullptr;
}

std::size_t NetworkService::pollSourceCount() const {
  return timer_fd_ >= 0 ? 1 : 0;
}

int NetworkService::pollFd(std::size_t index) const {
  return index == 0 ? timer_fd_ : -1;
}

short NetworkService::pollEvents(std::size_t index) const {
  return index == 0 && timer_fd_ >= 0 ? POLLIN : 0;
}

void NetworkService::dispatch(std::size_t index, short revents) {
  if (index != 0 || timer_fd_ < 0) {
    return;
  }

  if ((revents & (POLLERR | POLLHUP | POLLNVAL)) != 0) {
    // A failed timer would otherwise stay ready forever and busy-loop the poll
    // loop. Disable refresh and show the disconnected state.
    std::fprintf(stderr,
                 "obar: [service/network] timer fd failed (revents=0x%x); refresh disabled\n",
                 static_cast<unsigned>(revents));
    close(timer_fd_);
    timer_fd_ = -1;
    if (snapshot_ != NetworkSnapshot{}) {
      snapshot_ = {};
      if (callback_) {
        callback_();
      }
    }
    return;
  }

  if ((revents & POLLIN) == 0) {
    return;
  }

  std::uint64_t expirations = 0;
  while (read(timer_fd_, &expirations, sizeof(expirations)) < 0 && errno == EINTR) {
  }
  refresh();
}

void NetworkService::refresh() {
  NetworkSnapshot next = querySnapshot();
  if (next == snapshot_) {
    return;
  }
  snapshot_ = std::move(next);
  if (callback_) {
    callback_();
  }
}

NetworkSnapshot NetworkService::querySnapshot() {
  if (bus_ == nullptr) {
    return {};
  }

  const std::optional<std::string> primary =
      getObjectPathProperty(bus_, kManagerPath, kManagerInterface, "PrimaryConnection");
  if (!primary) {
    logFailureOnce("NetworkManager primary connection is unavailable");
    return {};
  }
  failure_logged_ = false;
  if (primary->empty() || *primary == "/") {
    return {};
  }

  const std::optional<std::string> type =
      getStringProperty(bus_, primary->c_str(), kActiveConnectionInterface, "Type");
  if (!type) {
    return {};
  }
  const std::optional<std::string> id =
      getStringProperty(bus_, primary->c_str(), kActiveConnectionInterface, "Id");

  NetworkSnapshot snapshot;
  if (*type == "802-11-wireless") {
    snapshot.kind = NetworkKind::Wifi;
    snapshot.connected = true;

    std::string raw_ssid;
    const std::optional<std::string> device = firstDevicePath(bus_, primary->c_str());
    if (device && !device->empty()) {
      const std::optional<std::string> access_point = getObjectPathProperty(
          bus_, device->c_str(), kWirelessDeviceInterface, "ActiveAccessPoint");
      if (access_point && !access_point->empty() && *access_point != "/") {
        const std::optional<std::string> ssid = getSsidProperty(bus_, access_point->c_str());
        if (ssid) {
          raw_ssid = *ssid;
        }
      }
    }
    snapshot.ssid = sanitizeSsid(raw_ssid, id.value_or(std::string()));
    return snapshot;
  }

  if (*type == "802-3-ethernet") {
    snapshot.kind = NetworkKind::Ethernet;
    snapshot.connected = true;

    const std::optional<std::string> device = firstDevicePath(bus_, primary->c_str());
    if (device && !device->empty()) {
      const std::optional<std::string> ifname =
          getStringProperty(bus_, device->c_str(), kDeviceInterface, "Interface");
      if (ifname) {
        snapshot.ifname = *ifname;
      }
    }
    if (snapshot.ifname.empty() && id) {
      snapshot.ifname = *id;
    }
    return snapshot;
  }

  return {};
}

void NetworkService::logFailureOnce(const char* message) {
  if (failure_logged_) {
    return;
  }
  std::fprintf(stderr, "obar: [service/network] %s\n", message);
  failure_logged_ = true;
}

} // namespace obar
