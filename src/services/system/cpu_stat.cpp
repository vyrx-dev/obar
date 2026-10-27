#include "services/system/cpu_stat.h"

#include <algorithm>
#include <fstream>
#include <sstream>
#include <string>

namespace obar {

std::optional<CpuTotals> parseCpuLine(std::string_view line, std::string_view expected_label) {
  std::istringstream stream{std::string(line)};
  std::string label;
  std::uint64_t user = 0;
  std::uint64_t nice = 0;
  std::uint64_t system = 0;
  std::uint64_t idle = 0;
  std::uint64_t iowait = 0;
  std::uint64_t irq = 0;
  std::uint64_t softirq = 0;
  std::uint64_t steal = 0;

  if (!(stream >> label >> user >> nice >> system >> idle)) {
    return std::nullopt;
  }
  if (label != expected_label) {
    return std::nullopt;
  }

  stream >> iowait >> irq >> softirq >> steal;

  CpuTotals totals{};
  totals.idle = idle + iowait;
  totals.total = user + nice + system + idle + iowait + irq + softirq + steal;
  return totals;
}

std::optional<double> cpuUsageBetween(const CpuTotals& previous, const CpuTotals& current) {
  if (current.total <= previous.total) {
    return std::nullopt;
  }

  const std::uint64_t total_delta = current.total - previous.total;
  const std::uint64_t idle_delta = current.idle >= previous.idle ? current.idle - previous.idle : 0;
  const double busy = 1.0 - static_cast<double>(idle_delta) / static_cast<double>(total_delta);
  return std::clamp(100.0 * busy, 0.0, 100.0);
}

std::optional<CpuTotals> readCpuTotals(const std::filesystem::path& stat_path) {
  std::ifstream file{stat_path};
  if (!file.is_open()) {
    return std::nullopt;
  }

  std::string line;
  while (std::getline(file, line)) {
    if (line.empty()) {
      continue;
    }
    return parseCpuLine(line, "cpu");
  }
  return std::nullopt;
}

} // namespace obar
