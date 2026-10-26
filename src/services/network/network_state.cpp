#include "services/network/network_state.h"

#include <cstddef>
#include <cstdint>
#include <string_view>

namespace obar {

namespace {

bool isValidUtf8Text(std::string_view text) {
  std::size_t index = 0;
  while (index < text.size()) {
    const auto byte = static_cast<unsigned char>(text[index]);
    std::uint32_t codepoint = 0;
    std::size_t length = 0;

    if (byte < 0x80) {
      codepoint = byte;
      length = 1;
    } else if ((byte & 0xE0) == 0xC0) {
      codepoint = byte & 0x1F;
      length = 2;
    } else if ((byte & 0xF0) == 0xE0) {
      codepoint = byte & 0x0F;
      length = 3;
    } else if ((byte & 0xF8) == 0xF0) {
      codepoint = byte & 0x07;
      length = 4;
    } else {
      return false;
    }

    if (index + length > text.size()) {
      return false;
    }
    for (std::size_t offset = 1; offset < length; ++offset) {
      const auto continuation = static_cast<unsigned char>(text[index + offset]);
      if ((continuation & 0xC0) != 0x80) {
        return false;
      }
      codepoint = (codepoint << 6) | (continuation & 0x3F);
    }

    const bool overlong = (length == 2 && codepoint < 0x80) || (length == 3 && codepoint < 0x800) ||
                          (length == 4 && codepoint < 0x10000);
    const bool surrogate = codepoint >= 0xD800 && codepoint <= 0xDFFF;
    const bool out_of_range = codepoint > 0x10FFFF;
    const bool control = codepoint < 0x20 || (codepoint >= 0x7F && codepoint <= 0x9F);
    if (overlong || surrogate || out_of_range || control) {
      return false;
    }

    index += length;
  }
  return true;
}

std::string fillToken(std::string_view format, std::string_view token, std::string_view value) {
  std::string output;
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

std::string sanitizeSsid(std::string_view raw, std::string_view fallback) {
  while (!raw.empty() && raw.back() == '\0') {
    raw.remove_suffix(1);
  }
  if (raw.empty() || !isValidUtf8Text(raw)) {
    return std::string(fallback);
  }
  return std::string(raw);
}

std::string formatNetworkText(const NetworkSnapshot& snapshot, const NetworkFormats& formats) {
  switch (snapshot.kind) {
  case NetworkKind::Wifi:
    if (snapshot.connected) {
      const std::string_view ssid =
          snapshot.ssid.empty() ? std::string_view("--") : std::string_view(snapshot.ssid);
      return fillToken(formats.wifi, "{essid}", ssid);
    }
    break;
  case NetworkKind::Ethernet:
    if (snapshot.connected) {
      const std::string_view ifname =
          snapshot.ifname.empty() ? std::string_view("--") : std::string_view(snapshot.ifname);
      return fillToken(formats.ethernet, "{ifname}", ifname);
    }
    break;
  case NetworkKind::Disconnected:
    break;
  }
  return formats.disconnected;
}

std::string formatNetworkText(const NetworkSnapshot& snapshot) {
  return formatNetworkText(snapshot, NetworkFormats{});
}

} // namespace obar
