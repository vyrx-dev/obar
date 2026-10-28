#include <cstdio>
#include <span>
#include <string>
#include <string_view>
#include <vector>

#include "services/audio/volume_state.h"

namespace {

int failures = 0;

void expectEqual(const std::string& actual, const std::string& expected, const char* message) {
  if (actual != expected) {
    std::fprintf(stderr, "FAIL: %s (expected '%s', got '%s')\n", message, expected.c_str(),
                 actual.c_str());
    ++failures;
  }
}

void expectInt(int actual, int expected, const char* message) {
  if (actual != expected) {
    std::fprintf(stderr, "FAIL: %s (expected %d, got %d)\n", message, expected, actual);
    ++failures;
  }
}

} // namespace

int main() {
  {
    obar::VolumeSnapshot snapshot;
    snapshot.status_known = true;
    snapshot.available = true;
    snapshot.muted = false;
    snapshot.volume = 42;
    snapshot.sink_index = 3;
    snapshot.sink_name = "alsa_output.test";

    expectEqual(obar::formatVolumeText(snapshot, "vol {volume}%", "vol muted"), "vol 42%",
                "normal volume format");
    expectEqual(obar::formatVolumeText(snapshot, "{volume} {muted}", "vol muted"), "42 false",
                "literal text and muted token");
    expectEqual(obar::formatVolumeText(snapshot, "prefix {volume} suffix", "vol muted"),
                "prefix 42 suffix", "literal text around token");
    expectEqual(obar::formatVolumeText(snapshot, "plain text", "vol muted"), "plain text",
                "literal-only format");
    expectEqual(obar::formatVolumeText(snapshot, "", "vol muted"), "", "empty format");
  }

  {
    obar::VolumeSnapshot snapshot;
    snapshot.status_known = true;
    snapshot.available = true;
    snapshot.muted = true;
    snapshot.volume = 30;

    expectEqual(obar::formatVolumeText(snapshot, "vol {volume}%", "vol muted"), "vol muted",
                "muted uses muted format");
    expectEqual(obar::formatVolumeText(snapshot, "vol {volume}%", "muted {volume} ({muted})"),
                "muted 30 (muted)", "muted format can contain tokens");
  }

  {
    obar::VolumeSnapshot snapshot;
    snapshot.status_known = true;
    snapshot.available = false;
    snapshot.volume = 77;

    expectEqual(obar::formatVolumeText(snapshot, "vol {volume}% {muted}", "vol muted"),
                "vol --% false", "unavailable volume renders --");
  }

  {
    obar::VolumeSnapshot snapshot;
    snapshot.status_known = true;
    snapshot.available = true;
    snapshot.volume = 150;
    expectEqual(obar::formatVolumeText(snapshot, "{volume}", "vol muted"), "100",
                "volume clamps above 100");

    snapshot.volume = -5;
    expectEqual(obar::formatVolumeText(snapshot, "{volume}", "vol muted"), "0",
                "volume clamps below 0");
  }

  {
    obar::VolumeSnapshot snapshot;
    snapshot.available = false;
    snapshot.volume = 42;
    expectEqual(obar::formatVolumeText(snapshot, "vol {volume}%", "vol muted"), "",
                "unknown status renders nothing before the first sample");
  }

  {
    obar::VolumeSnapshot available;
    available.status_known = true;
    available.available = true;
    available.volume = 42;
    available.sink_index = 7;
    available.sink_name = "alsa_output.test";

    const obar::VolumeSnapshot kept = obar::volumeSnapshotForServerInfo(available, false);
    expectInt(kept == available ? 1 : 0, 1,
              "empty default sink keeps an already-available snapshot");
    expectInt(obar::volumeSnapshotForServerInfo(available, true) == available ? 1 : 0, 1,
              "present default sink leaves the snapshot unchanged");

    obar::VolumeSnapshot unknown;
    const obar::VolumeSnapshot unavailable = obar::volumeSnapshotForServerInfo(unknown, false);
    expectInt(unavailable.status_known ? 1 : 0, 1,
              "empty default sink marks an unsampled snapshot known");
    expectInt(unavailable.available ? 1 : 0, 0,
              "empty default sink without a sample is unavailable");
    expectEqual(obar::formatVolumeText(unavailable, "vol {volume}%", "vol muted"), "vol --%",
                "known unavailable snapshot renders --");

    const obar::VolumeSnapshot still_unknown = obar::volumeSnapshotForServerInfo(unknown, true);
    expectInt(still_unknown.status_known ? 1 : 0, 0,
              "present default sink leaves an unsampled snapshot unknown");
  }

  {
    expectInt(obar::volumeScrollDirection(-1.0), 1, "Wayland scroll up increases volume");
    expectInt(obar::volumeScrollDirection(-0.5), 1, "fractional scroll up increases volume");
    expectInt(obar::volumeScrollDirection(1.0), -1, "Wayland scroll down decreases volume");
    expectInt(obar::volumeScrollDirection(0.5), -1, "fractional scroll down decreases volume");
    expectInt(obar::volumeScrollDirection(0.0), 0, "zero delta has no direction");
  }

  {
    expectInt(obar::volumePercentFromAverage(0), 0, "zero pulse volume is 0%");
    expectInt(obar::volumePercentFromAverage(obar::kPulseVolumeNorm), 100,
              "normal pulse volume is 100%");
    expectInt(obar::volumePercentFromAverage(obar::kPulseVolumeNorm / 2), 50,
              "half pulse volume is 50%");
    expectInt(obar::volumePercentFromAverage(obar::kPulseVolumeNorm * 2), 100,
              "above-normal pulse volume clamps to 100%");
    expectInt(obar::volumePercentFromAverage(1, 0), 0, "zero norm does not divide by zero");

    expectInt(static_cast<int>(obar::volumeValueForPercent(0)), 0, "0% maps to zero volume");
    expectInt(static_cast<int>(obar::volumeValueForPercent(50)), 32768,
              "50% maps to half normal volume");
    expectInt(static_cast<int>(obar::volumeValueForPercent(100)),
              static_cast<int>(obar::kPulseVolumeNorm), "100% maps to normal volume");
    expectInt(static_cast<int>(obar::volumeValueForPercent(150)),
              static_cast<int>(obar::kPulseVolumeNorm), "above-100% percent clamps");
    expectInt(static_cast<int>(obar::volumeValueForPercent(-10)), 0,
              "negative percent clamps to zero");
  }

  {
    const std::vector<std::string_view> two_sinks{"sink-a", "sink-b"};
    expectInt(static_cast<int>(obar::selectDefaultSink("sink-b", two_sinks)), 1,
              "default sink name selects the matching list entry");
    expectInt(static_cast<int>(obar::selectDefaultSink("missing", two_sinks)),
              static_cast<int>(obar::kNoSink),
              "unknown default name with multiple sinks is not guessed");
    expectInt(static_cast<int>(obar::selectDefaultSink("", two_sinks)),
              static_cast<int>(obar::kNoSink), "empty default with multiple sinks is ambiguous");

    const std::vector<std::string_view> one_sink{"only-sink"};
    expectInt(static_cast<int>(obar::selectDefaultSink("", one_sink)), 0,
              "empty default recovers with a single sink");
    expectInt(static_cast<int>(obar::selectDefaultSink("stale-name", one_sink)), 0,
              "stale default recovers with a single sink");

    const std::span<const std::string_view> no_sinks;
    expectInt(static_cast<int>(obar::selectDefaultSink("sink-a", no_sinks)),
              static_cast<int>(obar::kNoSink), "empty sink list selects nothing");
  }

  if (failures != 0) {
    std::fprintf(stderr, "%d volume format test(s) failed\n", failures);
    return 1;
  }
  std::printf("volume format tests passed\n");
  return 0;
}
