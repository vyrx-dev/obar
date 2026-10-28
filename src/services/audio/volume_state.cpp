#include "services/audio/volume_state.h"

#include <algorithm>
#include <cstdint>
#include <string>
#include <string_view>

namespace obar {

namespace {

std::string replaceToken(std::string_view format, std::string_view token, std::string_view value) {
  std::string output;
  output.reserve(format.size());
  std::size_t position = 0;
  for (;;) {
    const std::size_t found = format.find(token, position);
    if (found == std::string_view::npos) {
      output.append(format.substr(position));
      break;
    }
    output.append(format.substr(position, found - position));
    output.append(value);
    position = found + token.size();
  }
  return output;
}

} // namespace

std::string formatVolumeText(const VolumeSnapshot& snapshot, std::string_view format,
                             std::string_view muted_format) {
  if (!snapshot.status_known) {
    return {};
  }

  const std::string_view selected = snapshot.muted ? muted_format : format;
  const std::string volume_text =
      snapshot.available ? std::to_string(std::clamp(snapshot.volume, 0, 100)) : std::string("--");
  const std::string_view muted_text =
      snapshot.muted ? std::string_view("muted") : std::string_view("false");

  std::string output = replaceToken(selected, "{volume}", volume_text);
  return replaceToken(output, "{muted}", muted_text);
}

VolumeSnapshot volumeSnapshotForServerInfo(const VolumeSnapshot& current, bool has_default_sink) {
  if (has_default_sink || current.available) {
    return current;
  }
  VolumeSnapshot unavailable;
  unavailable.status_known = true;
  return unavailable;
}

int volumeScrollDirection(double delta) {
  if (delta > 0.0) {
    return -1;
  }
  if (delta < 0.0) {
    return 1;
  }
  return 0;
}

} // namespace obar
