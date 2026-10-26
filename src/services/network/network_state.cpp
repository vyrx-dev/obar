#include "services/network/network_state.h"

namespace obar {

std::string formatNetworkText(const NetworkSnapshot& snapshot) {
  switch (snapshot.kind) {
  case NetworkKind::Wifi:
    return snapshot.connected && !snapshot.ssid.empty() ? "wifi " + snapshot.ssid : "wifi --";
  case NetworkKind::Ethernet:
    return snapshot.connected && !snapshot.ifname.empty() ? "eth " + snapshot.ifname : "wifi --";
  case NetworkKind::Disconnected:
    break;
  }
  return "wifi --";
}

} // namespace obar
