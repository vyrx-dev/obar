#pragma once

#include <filesystem>
#include <optional>
#include <string>

namespace obar {

struct TemperatureReading {
  double celsius = 0.0;
  std::string source;
};

[[nodiscard]] std::optional<TemperatureReading>
readCpuTemperature(const std::filesystem::path& hwmon_root = "/sys/class/hwmon",
                   const std::filesystem::path& thermal_root = "/sys/class/thermal",
                   int preferred_thermal_zone = -1);

} // namespace obar
