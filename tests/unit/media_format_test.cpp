#include <cstdio>
#include <optional>
#include <string>
#include <utility>
#include <vector>

#include "services/mpris/mpris_state.h"

namespace {

int failures = 0;

void expect(bool condition, const char* message) {
  if (!condition) {
    std::fprintf(stderr, "FAIL: %s\n", message);
    ++failures;
  }
}

void expectEqual(const std::string& actual, const std::string& expected, const char* message) {
  if (actual != expected) {
    std::fprintf(stderr, "FAIL: %s (expected '%s', got '%s')\n", message, expected.c_str(),
                 actual.c_str());
    ++failures;
  }
}

obar::MprisPlayer player(std::string bus_name, obar::PlaybackStatus status, std::string artist,
                         std::string title) {
  obar::MprisPlayer result;
  result.bus_name = std::move(bus_name);
  result.identity = result.bus_name;
  result.status = status;
  result.artist = std::move(artist);
  result.title = std::move(title);
  return result;
}

} // namespace

int main() {
  {
    obar::MprisPlayer empty;
    expect(!empty.hasUsableMetadata(), "empty player has no usable metadata");
    empty.title = "Song";
    expect(empty.hasUsableMetadata(), "title makes metadata usable");
  }

  {
    obar::MprisPlayer source =
        player("org.mpris.MediaPlayer2.alpha", obar::PlaybackStatus::Paused, "Artist", "Title");
    source.identity = "Alpha Player";
    source.album = "Album";
    source.length_us = 123456;

    const obar::MediaSnapshot snapshot = obar::mediaSnapshotFromPlayer(source);
    expect(snapshot.status == obar::PlaybackStatus::Paused, "snapshot copies status");
    expect(snapshot.artist == "Artist", "snapshot copies artist");
    expect(snapshot.title == "Title", "snapshot copies title");
    expect(snapshot.album == "Album", "snapshot copies album");
    expect(snapshot.player == "Alpha Player", "snapshot uses identity as player");
    expect(snapshot.length_us == 123456, "snapshot copies length");

    source.identity.clear();
    expect(obar::mediaSnapshotFromPlayer(source).player == source.bus_name,
           "snapshot falls back to the bus name when identity is empty");
  }

  {
    expect(obar::playbackStatusToken(obar::PlaybackStatus::Playing) == "playing",
           "playing status token");
    expect(obar::playbackStatusToken(obar::PlaybackStatus::Paused) == "paused",
           "paused status token");
    expect(obar::playbackStatusToken(obar::PlaybackStatus::Stopped) == "stopped",
           "stopped status token");
    expect(obar::playbackStatusToken(obar::PlaybackStatus::Unknown) == "unknown",
           "unknown status token");
  }

  {
    expect(!obar::selectMediaPlayer({}).has_value(), "no players selects nothing");

    const std::vector<obar::MprisPlayer> players{
        player("paused", obar::PlaybackStatus::Paused, "Paused Artist", "Paused Title"),
        player("playing-empty", obar::PlaybackStatus::Playing, "", ""),
        player("playing-meta", obar::PlaybackStatus::Playing, "Playing Artist", "Playing Title"),
    };
    const std::optional<obar::MprisPlayer> selected = obar::selectMediaPlayer(players);
    expect(selected.has_value() && selected->bus_name == "playing-empty",
           "first playing player wins over paused and metadata");
  }

  {
    const std::vector<obar::MprisPlayer> players{
        player("stopped", obar::PlaybackStatus::Stopped, "Stopped", "Song"),
        player("paused", obar::PlaybackStatus::Paused, "Paused", "Song"),
    };
    const std::optional<obar::MprisPlayer> selected = obar::selectMediaPlayer(players);
    expect(selected.has_value() && selected->bus_name == "paused",
           "paused player wins when nothing is playing");
  }

  {
    const std::vector<obar::MprisPlayer> players{
        player("empty-first", obar::PlaybackStatus::Stopped, "", ""),
        player("metadata", obar::PlaybackStatus::Stopped, "Artist", "Title"),
    };
    const std::optional<obar::MprisPlayer> selected = obar::selectMediaPlayer(players);
    expect(selected.has_value() && selected->bus_name == "metadata",
           "first player with metadata wins when nothing is playing or paused");
  }

  {
    const std::vector<obar::MprisPlayer> players{
        player("empty-first", obar::PlaybackStatus::Stopped, "", ""),
        player("empty-second", obar::PlaybackStatus::Stopped, "", ""),
    };
    const std::optional<obar::MprisPlayer> selected = obar::selectMediaPlayer(players);
    expect(selected.has_value() && selected->bus_name == "empty-first",
           "first player is the final fallback");
  }

  const obar::MediaFormats formats{
      .format = "{artist} - {title} [{album}] ({player}) {status}",
      .format_paused = "paused {artist} / {title}",
      .format_stopped = "stopped {title}",
  };

  {
    obar::MediaSnapshot snapshot;
    snapshot.status = obar::PlaybackStatus::Playing;
    snapshot.artist = "Artist";
    snapshot.title = "Title";
    snapshot.album = "Album";
    snapshot.player = "Player";

    expectEqual(obar::formatMediaText(snapshot, formats, 0),
                "Artist - Title [Album] (Player) playing", "playing format resolves every token");

    snapshot.status = obar::PlaybackStatus::Paused;
    expectEqual(obar::formatMediaText(snapshot, formats, 0), "paused Artist / Title",
                "paused status selects format_paused");

    snapshot.status = obar::PlaybackStatus::Stopped;
    expectEqual(obar::formatMediaText(snapshot, formats, 0), "stopped Title",
                "stopped status selects format_stopped");

    snapshot.status = obar::PlaybackStatus::Unknown;
    expectEqual(obar::formatMediaText(snapshot, formats, 0),
                "Artist - Title [Album] (Player) unknown", "unknown status uses the base format");
  }

  {
    const obar::MediaFormats empty_formats{
        .format = "{artist}{title}{album}{player}",
        .format_paused = "{artist}",
        .format_stopped = "",
    };
    expectEqual(obar::formatMediaText({}, empty_formats, 0), "",
                "stopped default format renders empty");
    expectEqual(obar::formatMediaText({}, empty_formats, 10), "",
                "empty formatted text stays empty under truncation");
  }

  {
    obar::MediaSnapshot missing;
    missing.status = obar::PlaybackStatus::Playing;
    missing.player = "Player";
    const obar::MediaFormats missing_formats{
        .format = "{artist}|{title}|{album}|{player}",
        .format_paused = "{artist}|{title}|{album}|{player}",
        .format_stopped = "",
    };
    expectEqual(obar::formatMediaText(missing, missing_formats, 0), "|||Player",
                "missing metadata tokens render empty and player still resolves");
  }

  {
    expectEqual(obar::truncateMediaText("abcdefgh", 5), "abcd…", "ASCII truncation keeps ellipsis");
    expectEqual(obar::truncateMediaText("abcde", 5), "abcde", "text at the limit is unchanged");
    expectEqual(obar::truncateMediaText("abcdef", 0), "abcdef", "zero max length is unlimited");
    expectEqual(obar::truncateMediaText("abcdef", 1), "…", "one code point becomes one ellipsis");
    expectEqual(obar::truncateMediaText("a", 1), "a", "single code point at limit is unchanged");
    expectEqual(obar::truncateMediaText("", 3), "", "empty text stays empty");
  }

  {
    expectEqual(obar::truncateMediaText("café", 3), "ca…", "UTF-8 truncation counts code points");
    expectEqual(obar::truncateMediaText("日本語", 2), "日…", "wide UTF-8 text truncates safely");
    expectEqual(obar::truncateMediaText("日本", 1), "…",
                "one UTF-8 code point becomes an ellipsis");
    expectEqual(obar::truncateMediaText("é", 1), "é", "single multi-byte code point is unchanged");
  }

  {
    const std::string invalid = std::string("\xff", 1) + "abc";
    const std::string truncated = obar::truncateMediaText(invalid, 2);
    expect(truncated.size() == 1 + std::string("…").size(),
           "invalid UTF-8 bytes count as single code points");
    expect(truncated.starts_with(std::string("\xff", 1)), "invalid byte is preserved, not split");
  }

  {
    obar::MediaSnapshot snapshot;
    snapshot.status = obar::PlaybackStatus::Playing;
    snapshot.artist = "Long Artist";
    snapshot.title = "Long Title";
    const obar::MediaFormats short_formats{
        .format = "{artist} - {title}",
        .format_paused = "{artist} - {title}",
        .format_stopped = "",
    };
    expectEqual(obar::formatMediaText(snapshot, short_formats, 10), "Long Arti…",
                "truncation is applied to the formatted result");
  }

  if (failures != 0) {
    std::fprintf(stderr, "%d media format test(s) failed\n", failures);
    return 1;
  }
  std::printf("media format tests passed\n");
  return 0;
}
