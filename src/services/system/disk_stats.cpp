#include "services/system/disk_stats.h"

#include <sys/statvfs.h>

#include <string>

namespace obar {

std::optional<DiskStats> readDiskStats(std::string_view path) {
  struct statvfs stats{};
  const std::string filesystem_path(path);
  if (::statvfs(filesystem_path.c_str(), &stats) != 0 || stats.f_blocks == 0) {
    return std::nullopt;
  }

  const std::uint64_t block_size = stats.f_frsize != 0 ? static_cast<std::uint64_t>(stats.f_frsize)
                                                       : static_cast<std::uint64_t>(stats.f_bsize);
  const std::uint64_t total = static_cast<std::uint64_t>(stats.f_blocks);
  const std::uint64_t free = static_cast<std::uint64_t>(stats.f_bfree);
  const std::uint64_t used = total > free ? total - free : 0;

  return DiskStats{
      .used_percent = 100.0 * static_cast<double>(used) / static_cast<double>(total),
      .total_bytes = total * block_size,
      .free_bytes = free * block_size,
      .available_bytes = static_cast<std::uint64_t>(stats.f_bavail) * block_size,
  };
}

} // namespace obar
