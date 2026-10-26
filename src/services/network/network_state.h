#pragma once

#include <cstdint>
#include <string>

namespace obar {

enum class NetworkKind : std::uint8_t {
  Disconnected,
  Wifi,
  Ethernet,
};

struct NetworkSnapshot {
  NetworkKind kind = NetworkKind::Disconnected;
  std::string ssid;
  std::string ifname;
  bool connected = false;

  [[nodiscard]] bool operator==(const NetworkSnapshot&) const = default;
};

[[nodiscard]] std::string formatNetworkText(const NetworkSnapshot& snapshot);

} // namespace obar
