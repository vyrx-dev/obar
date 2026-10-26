#include <cstdio>
#include <string>

#include "services/network/network_state.h"

namespace {

int failures = 0;

void expect(bool condition, const char* message) {
  if (!condition) {
    std::fprintf(stderr, "FAIL: %s\n", message);
    ++failures;
  }
}

} // namespace

int main() {
  obar::NetworkSnapshot wifi;
  wifi.kind = obar::NetworkKind::Wifi;
  wifi.ssid = "HomeNet";
  wifi.connected = true;
  expect(obar::formatNetworkText(wifi) == "wifi HomeNet", "wifi format");

  obar::NetworkSnapshot ethernet;
  ethernet.kind = obar::NetworkKind::Ethernet;
  ethernet.ifname = "enp3s0";
  ethernet.connected = true;
  expect(obar::formatNetworkText(ethernet) == "eth enp3s0", "ethernet format");

  obar::NetworkSnapshot disconnected;
  expect(obar::formatNetworkText(disconnected) == "wifi --", "disconnected format");

  obar::NetworkSnapshot wifi_without_ssid;
  wifi_without_ssid.kind = obar::NetworkKind::Wifi;
  wifi_without_ssid.connected = true;
  expect(obar::formatNetworkText(wifi_without_ssid) == "wifi --", "wifi missing ssid fallback");

  obar::NetworkSnapshot ethernet_without_ifname;
  ethernet_without_ifname.kind = obar::NetworkKind::Ethernet;
  ethernet_without_ifname.connected = true;
  expect(obar::formatNetworkText(ethernet_without_ifname) == "wifi --",
         "ethernet missing ifname fallback");

  expect(wifi != disconnected, "snapshot equality distinguishes states");

  if (failures != 0) {
    std::fprintf(stderr, "%d network format test(s) failed\n", failures);
    return 1;
  }
  std::printf("network format tests passed\n");
  return 0;
}
