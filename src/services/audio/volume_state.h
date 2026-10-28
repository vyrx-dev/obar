#pragma once

#include <cstddef>
#include <cstdint>
#include <span>
#include <string>
#include <string_view>

namespace obar {

// libpulse's PA_VOLUME_NORM. Kept here so volume conversion helpers stay pure
// and GL-free test targets do not need the libpulse headers.
inline constexpr std::uint32_t kPulseVolumeNorm = 65536;

// Returned by selectDefaultSink when no candidate can be chosen.
inline constexpr std::size_t kNoSink = static_cast<std::size_t>(-1);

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

// Converts an averaged libpulse volume to the displayed 0..100 percentage.
[[nodiscard]] int volumePercentFromAverage(std::uint64_t average,
                                           std::uint32_t norm = kPulseVolumeNorm);

// Converts a 0..100 percentage to a libpulse volume value.
[[nodiscard]] std::uint32_t volumeValueForPercent(int percent,
                                                  std::uint32_t norm = kPulseVolumeNorm);

// Picks the sink index to track from a sink-info-list result. The exact
// server default name wins; a lone sink is accepted as a recovery fallback
// when the name is empty or temporarily stale. Returns kNoSink otherwise.
[[nodiscard]] std::size_t selectDefaultSink(std::string_view default_sink_name,
                                            std::span<const std::string_view> sink_names);

} // namespace obar
