#pragma once

#include <cstddef>
#include <cstdint>
#include <string>
#include <string_view>
#include <vector>

namespace obar {

inline constexpr std::size_t kSwayIpcHeaderSize = 14;
inline constexpr std::size_t kSwayIpcMaxMessageBytes = 16U * 1024U * 1024U;

struct SwayIpcFrame {
  std::uint32_t type = 0;
  std::string payload;
};

enum class SwayIpcParseStatus { NeedMore, Complete, Malformed, Oversized };

// Builds one complete i3/sway IPC request frame (header + payload).
[[nodiscard]] std::vector<char> encodeSwayIpcRequest(std::uint32_t type, std::string_view payload);

// Parses at most one frame from the front of buffer. consumed is only updated
// when a complete frame is returned. Partial frames report NeedMore.
[[nodiscard]] SwayIpcParseStatus parseSwayIpcFrame(std::string_view buffer, SwayIpcFrame& frame,
                                                   std::size_t& consumed);

} // namespace obar
