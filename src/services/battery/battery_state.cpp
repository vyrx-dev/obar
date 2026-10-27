#include "services/battery/battery_state.h"

#include <algorithm>
#include <cmath>
#include <cstdlib>
#include <optional>
#include <string>
#include <string_view>

#include "services/system/format_template.h"

namespace obar {

namespace {

std::string_view stateToken(BatteryState state) {
  switch (state) {
  case BatteryState::Charging:
  case BatteryState::PendingCharge:
    return "charging";
  case BatteryState::Discharging:
  case BatteryState::PendingDischarge:
    return "discharging";
  case BatteryState::FullyCharged:
  case BatteryState::Empty:
    return "plugged";
  case BatteryState::Unknown:
    break;
  }
  return "unknown";
}

std::string_view selectFormat(const BatterySnapshot& snapshot, const BatteryFormats& formats) {
  if (!snapshot.available || !snapshot.present) {
    return formats.format;
  }
  switch (snapshot.state) {
  case BatteryState::Charging:
  case BatteryState::PendingCharge:
    return formats.format_charging;
  case BatteryState::Discharging:
    return formats.format_discharging;
  case BatteryState::FullyCharged:
  case BatteryState::Empty:
    return formats.format_plugged;
  case BatteryState::PendingDischarge:
  case BatteryState::Unknown:
    break;
  }
  return formats.format;
}

} // namespace

std::string formatBatteryText(const BatterySnapshot& snapshot, const BatteryFormats& formats) {
  const bool usable = snapshot.available && snapshot.present;
  const std::string_view format = selectFormat(snapshot, formats);
  const BatteryState state = usable ? snapshot.state : BatteryState::Unknown;

  const auto resolve = [&](std::string_view key,
                           std::string_view spec) -> std::optional<std::string> {
    if (key == "capacity") {
      if (!usable) {
        return std::nullopt;
      }
      return std::to_string(std::clamp(snapshot.capacity, 0, 100));
    }
    if (key == "power") {
      if (!usable) {
        return std::nullopt;
      }
      return formatFixed(std::abs(snapshot.power_w), formatPrecision(spec, 1));
    }
    if (key == "state") {
      return std::string(stateToken(state));
    }
    return std::nullopt;
  };

  return formatTemplate(format, resolve);
}

} // namespace obar
