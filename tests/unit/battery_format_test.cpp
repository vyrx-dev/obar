#include <cstdio>
#include <string>

#include "services/battery/battery_state.h"

namespace {

int failures = 0;

void expectEqual(const std::string& actual, const std::string& expected, const char* message) {
  if (actual != expected) {
    std::fprintf(stderr, "FAIL: %s (expected '%s', got '%s')\n", message, expected.c_str(),
                 actual.c_str());
    ++failures;
  }
}

} // namespace

int main() {
  const obar::BatteryFormats formats{
      .format = "base {capacity} {state}",
      .format_charging = "charge {capacity} {state}",
      .format_discharging = "discharge {capacity} {state}",
      .format_plugged = "plugged {capacity} {state}",
  };

  obar::BatterySnapshot snapshot;
  snapshot.available = true;
  snapshot.present = true;
  snapshot.capacity = 73;

  snapshot.state = obar::BatteryState::Charging;
  expectEqual(obar::formatBatteryText(snapshot, formats), "charge 73 charging",
              "charging selects charging format");

  snapshot.state = obar::BatteryState::PendingCharge;
  expectEqual(obar::formatBatteryText(snapshot, formats), "charge 73 charging",
              "pending charge selects charging format");

  snapshot.state = obar::BatteryState::Discharging;
  expectEqual(obar::formatBatteryText(snapshot, formats), "discharge 73 discharging",
              "discharging selects discharging format");

  snapshot.state = obar::BatteryState::PendingDischarge;
  expectEqual(obar::formatBatteryText(snapshot, formats), "base 73 discharging",
              "pending discharge uses base format and discharging token");

  snapshot.state = obar::BatteryState::FullyCharged;
  expectEqual(obar::formatBatteryText(snapshot, formats), "plugged 73 plugged",
              "fully charged selects plugged format");

  snapshot.state = obar::BatteryState::Empty;
  expectEqual(obar::formatBatteryText(snapshot, formats), "plugged 73 plugged",
              "empty selects plugged format");

  snapshot.state = obar::BatteryState::Unknown;
  expectEqual(obar::formatBatteryText(snapshot, formats), "base 73 unknown",
              "unknown uses base format and unknown token");

  {
    obar::BatterySnapshot power;
    power.available = true;
    power.present = true;
    power.capacity = 42;
    power.state = obar::BatteryState::Discharging;
    power.power_w = -12.34;
    const obar::BatteryFormats power_formats{
        .format = "{power}|{power:0.2f}|{power:0.0f}",
        .format_charging = "{power}",
        .format_discharging = "{power}|{power:0.2f}|{power:0.0f}",
        .format_plugged = "{power}",
    };
    expectEqual(obar::formatBatteryText(power, power_formats), "12.3|12.34|12",
                "power is absolute and uses the requested precision");
  }

  {
    obar::BatterySnapshot unavailable;
    unavailable.available = false;
    unavailable.present = true;
    unavailable.capacity = 55;
    unavailable.state = obar::BatteryState::Discharging;
    unavailable.power_w = 3.0;
    const obar::BatteryFormats tokens{
        .format = "{capacity}|{power}|{state}",
        .format_charging = "charging {capacity}",
        .format_discharging = "discharging {capacity}",
        .format_plugged = "plugged {capacity}",
    };
    expectEqual(obar::formatBatteryText(unavailable, tokens), "--|--|unknown",
                "unavailable uses base format and -- tokens");

    unavailable.available = true;
    unavailable.present = false;
    expectEqual(obar::formatBatteryText(unavailable, tokens), "--|--|unknown",
                "absent uses base format and -- tokens");
  }

  {
    obar::BatterySnapshot literal;
    literal.available = true;
    literal.present = true;
    literal.capacity = 100;
    literal.state = obar::BatteryState::FullyCharged;
    const obar::BatteryFormats literal_formats{
        .format = "battery is {capacity} percent",
        .format_charging = "",
        .format_discharging = "",
        .format_plugged = "literal {{full}} {capacity}% at {state}",
    };
    expectEqual(obar::formatBatteryText(literal, literal_formats), "literal {full} 100% at plugged",
                "literal text and escaped braces are preserved");
  }

  if (failures != 0) {
    std::fprintf(stderr, "%d battery format test(s) failed\n", failures);
    return 1;
  }
  std::printf("battery format tests passed\n");
  return 0;
}
