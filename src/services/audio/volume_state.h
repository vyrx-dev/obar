#pragma once

#include <cstdint>
#include <string>
#include <string_view>

namespace obar {

struct VolumeSnapshot {
  bool available = false;
  bool muted = false;
  int volume = 0;
  std::uint32_t sink_index = 0;
  std::string sink_name;

  [[nodiscard]] bool operator==(const VolumeSnapshot&) const = default;
};

[[nodiscard]] std::string formatVolumeText(const VolumeSnapshot& snapshot, std::string_view format,
                                           std::string_view muted_format);

} // namespace obar
