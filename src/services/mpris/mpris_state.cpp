#include "services/mpris/mpris_state.h"

#include <string>
#include <string_view>
#include <utility>

#include "services/system/format_template.h"

namespace obar {

namespace {

std::size_t utf8SequenceLength(std::string_view text, std::size_t index) {
  const auto lead = static_cast<unsigned char>(text[index]);
  std::size_t length = 1;
  if ((lead & 0x80U) == 0) {
    return 1;
  }
  if ((lead & 0xE0U) == 0xC0U) {
    length = 2;
  } else if ((lead & 0xF0U) == 0xE0U) {
    length = 3;
  } else if ((lead & 0xF8U) == 0xF0U) {
    length = 4;
  } else {
    return 1;
  }

  if (index + length > text.size()) {
    return 1;
  }
  for (std::size_t offset = 1; offset < length; ++offset) {
    const auto continuation = static_cast<unsigned char>(text[index + offset]);
    if ((continuation & 0xC0U) != 0x80U) {
      return 1;
    }
  }
  return length;
}

std::string_view formatForStatus(const MediaFormats& formats, PlaybackStatus status) {
  switch (status) {
  case PlaybackStatus::Stopped:
    return formats.format_stopped;
  case PlaybackStatus::Paused:
    return formats.format_paused;
  case PlaybackStatus::Playing:
  case PlaybackStatus::Unknown:
    break;
  }
  return formats.format;
}

} // namespace

std::string_view playbackStatusToken(PlaybackStatus status) {
  switch (status) {
  case PlaybackStatus::Playing:
    return "playing";
  case PlaybackStatus::Paused:
    return "paused";
  case PlaybackStatus::Stopped:
    return "stopped";
  case PlaybackStatus::Unknown:
    break;
  }
  return "unknown";
}

std::optional<MprisPlayer> selectMediaPlayer(const std::vector<MprisPlayer>& players) {
  if (players.empty()) {
    return std::nullopt;
  }

  const auto findStatus = [&players](PlaybackStatus status) -> std::optional<MprisPlayer> {
    for (const MprisPlayer& player : players) {
      if (player.status == status) {
        return player;
      }
    }
    return std::nullopt;
  };

  if (const auto player = findStatus(PlaybackStatus::Playing)) {
    return player;
  }
  if (const auto player = findStatus(PlaybackStatus::Paused)) {
    return player;
  }
  for (const MprisPlayer& player : players) {
    if (player.hasUsableMetadata()) {
      return player;
    }
  }
  return players.front();
}

MediaSnapshot mediaSnapshotFromPlayer(const MprisPlayer& player) {
  MediaSnapshot snapshot;
  snapshot.status = player.status;
  snapshot.artist = player.artist;
  snapshot.title = player.title;
  snapshot.album = player.album;
  snapshot.player = player.identity.empty() ? player.bus_name : player.identity;
  snapshot.length_us = player.length_us;
  return snapshot;
}

std::string truncateMediaText(std::string_view text, std::size_t max_length) {
  if (max_length == 0 || text.size() <= 1) {
    return std::string(text);
  }

  std::size_t index = 0;
  std::size_t code_points = 0;
  while (index < text.size() && code_points < max_length) {
    index += utf8SequenceLength(text, index);
    ++code_points;
  }
  if (index >= text.size()) {
    return std::string(text);
  }

  if (max_length <= 1) {
    return "…";
  }

  std::size_t keep = 0;
  std::size_t kept_code_points = 0;
  while (keep < text.size() && kept_code_points < max_length - 1) {
    keep += utf8SequenceLength(text, keep);
    ++kept_code_points;
  }

  std::string output(text.substr(0, keep));
  output += "…";
  return output;
}

std::string formatMediaText(const MediaSnapshot& snapshot, const MediaFormats& formats,
                            std::size_t max_length) {
  const std::string_view format = formatForStatus(formats, snapshot.status);

  const auto resolve = [&](std::string_view key,
                           std::string_view spec) -> std::optional<std::string> {
    (void)spec;
    if (key == "artist") {
      return snapshot.artist;
    }
    if (key == "title") {
      return snapshot.title;
    }
    if (key == "album") {
      return snapshot.album;
    }
    if (key == "player") {
      return snapshot.player;
    }
    if (key == "status") {
      return std::string(playbackStatusToken(snapshot.status));
    }
    return std::nullopt;
  };

  return truncateMediaText(formatTemplate(format, resolve), max_length);
}

} // namespace obar
