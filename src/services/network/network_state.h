#pragma once

#include <cstdint>
#include <string>
#include <string_view>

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

struct NetworkFormats {
  std::string wifi = "wifi {essid}";
  std::string ethernet = "eth {ifname}";
  std::string disconnected = "wifi --";
};

[[nodiscard]] std::string sanitizeSsid(std::string_view raw, std::string_view fallback);

[[nodiscard]] std::string formatNetworkText(const NetworkSnapshot& snapshot);
[[nodiscard]] std::string formatNetworkText(const NetworkSnapshot& snapshot,
                                            const NetworkFormats& formats);

} // namespace obar
