#pragma once

#include <cstddef>
#include <cstdint>
#include <optional>
#include <string>
#include <string_view>
#include <vector>

namespace obar {

enum class PlaybackStatus : std::uint8_t {
  Unknown,
  Stopped,
  Paused,
  Playing,
};

struct MprisPlayer {
  std::string bus_name;
  std::string identity;
  PlaybackStatus status = PlaybackStatus::Unknown;
  std::string artist;
  std::string title;
  std::string album;
  std::int64_t length_us = 0;

  [[nodiscard]] bool hasUsableMetadata() const {
    return !artist.empty() || !title.empty() || !album.empty();
  }

  [[nodiscard]] bool operator==(const MprisPlayer&) const = default;
};

struct MediaSnapshot {
  PlaybackStatus status = PlaybackStatus::Stopped;
  std::string artist;
  std::string title;
  std::string album;
  std::string player;
  std::int64_t length_us = 0;

  [[nodiscard]] bool operator==(const MediaSnapshot&) const = default;
};

struct MediaFormats {
  std::string format = "{artist} • {title}";
  std::string format_paused = "{artist} • {title}";
  std::string format_stopped = "";
};

[[nodiscard]] std::string_view playbackStatusToken(PlaybackStatus status);

// Chooses the player to display: a Playing player first, then Paused, then the
// first player with usable metadata, then the first available player. The input
// order is preserved so callers can provide a deterministic order.
[[nodiscard]] std::optional<MprisPlayer> selectMediaPlayer(const std::vector<MprisPlayer>& players);

[[nodiscard]] MediaSnapshot mediaSnapshotFromPlayer(const MprisPlayer& player);

// Truncates to max_length Unicode code points and appends an ellipsis when the
// text is longer. max_length == 0 means unlimited. Invalid UTF-8 bytes are
// treated as single code points so the result never splits a valid sequence.
[[nodiscard]] std::string truncateMediaText(std::string_view text, std::size_t max_length);

[[nodiscard]] std::string formatMediaText(const MediaSnapshot& snapshot,
                                          const MediaFormats& formats, std::size_t max_length);

} // namespace obar
