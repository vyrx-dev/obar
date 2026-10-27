#pragma once

#include <cstdint>
#include <filesystem>
#include <optional>
#include <string_view>

namespace obar {

struct MemoryInfo {
  std::uint64_t total_kb = 0;
  std::uint64_t available_kb = 0;
  std::uint64_t swap_total_kb = 0;
  std::uint64_t swap_free_kb = 0;
};

[[nodiscard]] std::optional<MemoryInfo> parseMeminfo(std::string_view text);

[[nodiscard]] std::optional<MemoryInfo>
readMeminfo(const std::filesystem::path& path = "/proc/meminfo");

} // namespace obar
