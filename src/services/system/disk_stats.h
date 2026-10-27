#pragma once

#include <cstdint>
#include <optional>
#include <string_view>

namespace obar {

struct DiskStats {
  double used_percent = 0.0;
  std::uint64_t total_bytes = 0;
  std::uint64_t free_bytes = 0;
  std::uint64_t available_bytes = 0;
};

[[nodiscard]] std::optional<DiskStats> readDiskStats(std::string_view path);

} // namespace obar
