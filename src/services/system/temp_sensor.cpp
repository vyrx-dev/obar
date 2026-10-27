#include "services/system/temp_sensor.h"

#include <algorithm>
#include <fstream>
#include <string>
#include <string_view>
#include <vector>

namespace obar {

namespace {

namespace fs = std::filesystem;

std::string trim(std::string text) {
  std::size_t begin = 0;
  while (begin < text.size() && (text[begin] == ' ' || text[begin] == '\t' || text[begin] == '\r' ||
                                 text[begin] == '\n')) {
    ++begin;
  }
  std::size_t end = text.size();
  while (end > begin && (text[end - 1] == ' ' || text[end - 1] == '\t' || text[end - 1] == '\r' ||
                         text[end - 1] == '\n')) {
    --end;
  }
  return text.substr(begin, end - begin);
}

std::optional<std::string> readTextFile(const fs::path& path) {
  std::ifstream file{path};
  if (!file.is_open()) {
    return std::nullopt;
  }
  std::string line;
  if (!std::getline(file, line)) {
    return std::nullopt;
  }
  return trim(std::move(line));
}

std::optional<double> readMillidegreesCelsius(const fs::path& path) {
  std::ifstream file{path};
  if (!file.is_open()) {
    return std::nullopt;
  }
  long long raw = 0;
  if (!(file >> raw) || raw <= 0) {
    return std::nullopt;
  }
  return static_cast<double>(raw) / 1000.0;
}

bool isTempInputFile(std::string_view name) {
  constexpr std::string_view prefix = "temp";
  constexpr std::string_view suffix = "_input";
  if (!name.starts_with(prefix) || !name.ends_with(suffix)) {
    return false;
  }
  const std::string_view number =
      name.substr(prefix.size(), name.size() - prefix.size() - suffix.size());
  if (number.empty()) {
    return false;
  }
  for (const char character : number) {
    if (character < '0' || character > '9') {
      return false;
    }
  }
  return true;
}

int tempInputIndex(std::string_view name) {
  if (!isTempInputFile(name)) {
    return 0;
  }
  constexpr std::string_view prefix = "temp";
  constexpr std::string_view suffix = "_input";
  const std::string_view number =
      name.substr(prefix.size(), name.size() - prefix.size() - suffix.size());
  int index = 0;
  for (const char character : number) {
    index = index * 10 + (character - '0');
  }
  return index;
}

std::string lower(std::string_view text) {
  std::string result(text);
  for (char& character : result) {
    if (character >= 'A' && character <= 'Z') {
      character = static_cast<char>(character - 'A' + 'a');
    }
  }
  return result;
}

std::optional<int> driverPriority(std::string_view hwmon_name) {
  const std::string name = lower(hwmon_name);
  if (name == "k10temp") {
    return 0;
  }
  if (name == "zenpower") {
    return 1;
  }
  if (name == "coretemp") {
    return 2;
  }
  return std::nullopt;
}

int sensorPriority(std::string_view hwmon_name, std::string_view label, int input_index) {
  const std::string name = lower(hwmon_name);

  if (name == "k10temp" || name == "zenpower") {
    if (label.starts_with("Tctl")) {
      return 0;
    }
    if (input_index == 1) {
      return 1;
    }
    if (label.starts_with("Tdie")) {
      return 2;
    }
    if (label.starts_with("Package id")) {
      return 3;
    }
    if (label.starts_with("Core") || label.starts_with("Tccd")) {
      return 4;
    }
    return 20;
  }

  if (name == "coretemp") {
    if (label.starts_with("Package id")) {
      return 0;
    }
    if (input_index == 1) {
      return 1;
    }
    if (label.starts_with("Core")) {
      return 2;
    }
    return 20;
  }

  return 100;
}

std::optional<int> thermalZonePriority(std::string_view zone_type) {
  if (zone_type == "x86_pkg_temp") {
    return 0;
  }
  if (zone_type == "cpu-thermal") {
    return 1;
  }
  if (zone_type == "acpitz") {
    return 2;
  }
  return std::nullopt;
}

std::vector<fs::path> sortedDirectories(const fs::path& root) {
  std::vector<fs::path> paths;
  std::error_code error;
  if (!fs::is_directory(root, error)) {
    return paths;
  }

  for (fs::directory_iterator iterator{root, error}, end; !error && iterator != end;
       iterator.increment(error)) {
    if (iterator->is_directory(error)) {
      paths.push_back(iterator->path());
    }
  }
  std::ranges::sort(paths);
  return paths;
}

struct HwmonCandidate {
  double celsius = 0.0;
  int driver_priority = 100;
  int sensor_priority = 100;
  std::string source;
  std::string path;
};

std::optional<TemperatureReading> readPreferredThermalZone(const fs::path& thermal_root, int zone) {
  const fs::path temp_path = thermal_root / ("thermal_zone" + std::to_string(zone)) / "temp";
  const auto celsius = readMillidegreesCelsius(temp_path);
  if (!celsius.has_value()) {
    return std::nullopt;
  }
  return TemperatureReading{.celsius = *celsius, .source = "thermal_zone" + std::to_string(zone)};
}

std::optional<TemperatureReading> readHwmon(const fs::path& hwmon_root) {
  std::vector<HwmonCandidate> candidates;

  for (const fs::path& directory : sortedDirectories(hwmon_root)) {
    const auto name = readTextFile(directory / "name");
    if (!name.has_value()) {
      continue;
    }
    const auto priority = driverPriority(*name);
    if (!priority.has_value()) {
      continue;
    }

    std::error_code error;
    for (fs::directory_iterator iterator{directory, error}, end; !error && iterator != end;
         iterator.increment(error)) {
      const std::string file_name = iterator->path().filename().string();
      if (!isTempInputFile(file_name)) {
        continue;
      }

      const auto celsius = readMillidegreesCelsius(iterator->path());
      if (!celsius.has_value()) {
        continue;
      }

      const int index = tempInputIndex(file_name);
      const std::string base = file_name.substr(0, file_name.size() - 6);
      const std::string label =
          readTextFile(directory / (base + "_label")).value_or("temp" + std::to_string(index));

      candidates.push_back(HwmonCandidate{
          .celsius = *celsius,
          .driver_priority = *priority,
          .sensor_priority = sensorPriority(*name, label, index),
          .source = "hwmon:" + *name + ":" + label,
          .path = iterator->path().string(),
      });
    }
  }

  if (candidates.empty()) {
    return std::nullopt;
  }

  const auto best = std::ranges::min_element(
      candidates, [](const HwmonCandidate& lhs, const HwmonCandidate& rhs) {
        if (lhs.driver_priority != rhs.driver_priority) {
          return lhs.driver_priority < rhs.driver_priority;
        }
        if (lhs.sensor_priority != rhs.sensor_priority) {
          return lhs.sensor_priority < rhs.sensor_priority;
        }
        return lhs.path < rhs.path;
      });

  return TemperatureReading{.celsius = best->celsius, .source = best->source};
}

std::optional<TemperatureReading> readThermal(const fs::path& thermal_root) {
  struct ThermalCandidate {
    double celsius = 0.0;
    int priority = 100;
    std::string source;
    std::string path;
  };

  std::vector<ThermalCandidate> candidates;
  for (const fs::path& directory : sortedDirectories(thermal_root)) {
    const auto zone_type = readTextFile(directory / "type");
    if (!zone_type.has_value()) {
      continue;
    }
    const auto priority = thermalZonePriority(*zone_type);
    if (!priority.has_value()) {
      continue;
    }

    const fs::path temp_path = directory / "temp";
    const auto celsius = readMillidegreesCelsius(temp_path);
    if (!celsius.has_value()) {
      continue;
    }

    candidates.push_back(ThermalCandidate{
        .celsius = *celsius,
        .priority = *priority,
        .source = "thermal:" + *zone_type,
        .path = temp_path.string(),
    });
  }

  if (candidates.empty()) {
    return std::nullopt;
  }

  const auto best = std::ranges::min_element(
      candidates, [](const ThermalCandidate& lhs, const ThermalCandidate& rhs) {
        if (lhs.priority != rhs.priority) {
          return lhs.priority < rhs.priority;
        }
        return lhs.path < rhs.path;
      });

  return TemperatureReading{.celsius = best->celsius, .source = best->source};
}

} // namespace

std::optional<TemperatureReading> readCpuTemperature(const std::filesystem::path& hwmon_root,
                                                     const std::filesystem::path& thermal_root,
                                                     int preferred_thermal_zone) {
  try {
    if (preferred_thermal_zone >= 0) {
      if (auto reading = readPreferredThermalZone(thermal_root, preferred_thermal_zone);
          reading.has_value()) {
        return reading;
      }
    }

    if (auto reading = readHwmon(hwmon_root); reading.has_value()) {
      return reading;
    }

    return readThermal(thermal_root);
  } catch (...) {
    return std::nullopt;
  }
}

} // namespace obar
