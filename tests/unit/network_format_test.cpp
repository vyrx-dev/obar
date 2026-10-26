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
  expect(obar::formatNetworkText(ethernet_without_ifname) == "eth --",
         "connected ethernet missing ifname fallback");

  obar::NetworkSnapshot ethernet_disconnected;
  ethernet_disconnected.kind = obar::NetworkKind::Ethernet;
  expect(obar::formatNetworkText(ethernet_disconnected) == "wifi --",
         "disconnected ethernet format");

  expect(obar::sanitizeSsid("Caf\xC3\xA9", "fallback") == "Caf\xC3\xA9",
         "sanitize valid utf-8 ssid");
  expect(obar::sanitizeSsid(std::string("Home\0\0", 6), "fallback") == "Home",
         "sanitize strips trailing nuls");
  expect(obar::sanitizeSsid(std::string("\xFF\xFE", 2), "fallback") == "fallback",
         "sanitize rejects invalid utf-8");
  expect(obar::sanitizeSsid("", "fallback") == "fallback", "sanitize empty ssid");
  expect(obar::sanitizeSsid(std::string("Bad\nName", 8), "fallback") == "fallback",
         "sanitize rejects embedded control character");
  expect(obar::sanitizeSsid(std::string("\0\0", 2), "fallback") == "fallback",
         "sanitize all-nul ssid");

  expect(wifi != disconnected, "snapshot equality distinguishes states");

  obar::NetworkFormats custom;
  custom.wifi = "SSID:{essid}";
  custom.ethernet = "IF:{ifname}";
  custom.disconnected = "offline";
  expect(obar::formatNetworkText(wifi, custom) == "SSID:HomeNet", "custom wifi format");
  expect(obar::formatNetworkText(ethernet, custom) == "IF:enp3s0", "custom ethernet format");
  expect(obar::formatNetworkText(disconnected, custom) == "offline", "custom disconnected format");

  obar::NetworkFormats empty_disconnected;
  empty_disconnected.disconnected = "";
  expect(obar::formatNetworkText(disconnected, empty_disconnected).empty(),
         "empty disconnected format draws nothing");

  expect(obar::formatNetworkText(wifi_without_ssid, custom) == "SSID:--",
         "custom wifi missing ssid fallback");
  expect(obar::formatNetworkText(ethernet_without_ifname, custom) == "IF:--",
         "custom ethernet missing ifname fallback");

  if (failures != 0) {
    std::fprintf(stderr, "%d network format test(s) failed\n", failures);
    return 1;
  }
  std::printf("network format tests passed\n");
  return 0;
}
