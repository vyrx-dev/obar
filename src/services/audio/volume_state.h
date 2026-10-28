#pragma once

#include <cstdint>
#include <string>
#include <string_view>

namespace obar {

struct VolumeSnapshot {
  // False until the service has a definitive status. The widget draws nothing
  // while this is false so the initial libpulse connection does not flash "--".
  bool status_known = false;
  bool available = false;
  bool muted = false;
  int volume = 0;
  std::uint32_t sink_index = 0;
  std::string sink_name;

  [[nodiscard]] bool operator==(const VolumeSnapshot&) const = default;
};

[[nodiscard]] std::string formatVolumeText(const VolumeSnapshot& snapshot, std::string_view format,
                                           std::string_view muted_format);

// Applies a server-info result to the current snapshot. An empty default sink
// name (or a failed sink lookup) is transient during device changes, so an
// already-available snapshot is kept. If no sink has ever been sampled, an
// empty name means unavailable.
[[nodiscard]] VolumeSnapshot volumeSnapshotForServerInfo(const VolumeSnapshot& current,
                                                         bool has_default_sink);

// Maps a Wayland vertical wheel delta to a volume direction: +1 = scroll up
// (increase), -1 = scroll down (decrease), 0 = no movement. For this backend a
// positive Wayland axis value means scroll down, so the sign is inverted.
[[nodiscard]] int volumeScrollDirection(double delta);

} // namespace obar
