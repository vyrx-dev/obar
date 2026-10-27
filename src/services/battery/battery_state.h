#pragma once

#include <cstdint>
#include <string>
#include <string_view>

namespace obar {

enum class BatteryState : std::uint8_t {
  Unknown,
  Charging,
  Discharging,
  Empty,
  FullyCharged,
  PendingCharge,
  PendingDischarge,
};

struct BatterySnapshot {
  bool available = false;
  bool present = false;
  int capacity = 0;
  BatteryState state = BatteryState::Unknown;
  double power_w = 0.0;

  [[nodiscard]] bool operator==(const BatterySnapshot&) const = default;
};

struct BatteryFormats {
  std::string_view format = "bat {capacity}%";
  std::string_view format_charging = "bat {capacity}%";
  std::string_view format_discharging = "bat {capacity}%";
  std::string_view format_plugged = "bat {capacity}%";
};

[[nodiscard]] std::string formatBatteryText(const BatterySnapshot& snapshot,
                                            const BatteryFormats& formats);

} // namespace obar
