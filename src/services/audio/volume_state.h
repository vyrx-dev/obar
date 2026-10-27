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

// Maps a Wayland vertical wheel delta to a volume direction: +1 = scroll up
// (increase), -1 = scroll down (decrease), 0 = no movement. For this backend a
// positive Wayland axis value means scroll down, so the sign is inverted.
[[nodiscard]] int volumeScrollDirection(double delta);

} // namespace obar
