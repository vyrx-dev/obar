#include <cstdio>
#include <string>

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

} // namespace

int main() {
  {
    obar::VolumeSnapshot snapshot;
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
    snapshot.available = false;
    snapshot.volume = 77;

    expectEqual(obar::formatVolumeText(snapshot, "vol {volume}% {muted}", "vol muted"),
                "vol --% false", "unavailable volume renders --");
  }

  {
    obar::VolumeSnapshot snapshot;
    snapshot.available = true;
    snapshot.volume = 150;
    expectEqual(obar::formatVolumeText(snapshot, "{volume}", "vol muted"), "100",
                "volume clamps above 100");

    snapshot.volume = -5;
    expectEqual(obar::formatVolumeText(snapshot, "{volume}", "vol muted"), "0",
                "volume clamps below 0");
  }

  if (failures != 0) {
    std::fprintf(stderr, "%d volume format test(s) failed\n", failures);
    return 1;
  }
  std::printf("volume format tests passed\n");
  return 0;
}
