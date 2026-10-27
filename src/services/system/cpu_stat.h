#pragma once

#include <cstdint>
#include <filesystem>
#include <optional>
#include <string_view>

namespace obar {

struct CpuTotals {
  std::uint64_t total = 0;
  std::uint64_t idle = 0;
};

[[nodiscard]] std::optional<CpuTotals> parseCpuLine(std::string_view line,
                                                    std::string_view expected_label);

[[nodiscard]] std::optional<double> cpuUsageBetween(const CpuTotals& previous,
                                                    const CpuTotals& current);

[[nodiscard]] std::optional<CpuTotals>
readCpuTotals(const std::filesystem::path& stat_path = "/proc/stat");

} // namespace obar
