#include "services/compositor/sway_ipc.h"

#include <cstring>

namespace obar {

namespace {

constexpr char kIpcMagic[] = "i3-ipc";

void writeU32(char* destination, std::uint32_t value) {
  destination[0] = static_cast<char>(value & 0xffU);
  destination[1] = static_cast<char>((value >> 8U) & 0xffU);
  destination[2] = static_cast<char>((value >> 16U) & 0xffU);
  destination[3] = static_cast<char>((value >> 24U) & 0xffU);
}

std::uint32_t readU32(const char* source) {
  return static_cast<std::uint32_t>(static_cast<unsigned char>(source[0])) |
         (static_cast<std::uint32_t>(static_cast<unsigned char>(source[1])) << 8U) |
         (static_cast<std::uint32_t>(static_cast<unsigned char>(source[2])) << 16U) |
         (static_cast<std::uint32_t>(static_cast<unsigned char>(source[3])) << 24U);
}

} // namespace

std::vector<char> encodeSwayIpcRequest(std::uint32_t type, std::string_view payload) {
  std::vector<char> frame(kSwayIpcHeaderSize + payload.size());
  std::memcpy(frame.data(), kIpcMagic, 6);
  writeU32(frame.data() + 6, static_cast<std::uint32_t>(payload.size()));
  writeU32(frame.data() + 10, type);
  if (!payload.empty()) {
    std::memcpy(frame.data() + kSwayIpcHeaderSize, payload.data(), payload.size());
  }
  return frame;
}

SwayIpcParseStatus parseSwayIpcFrame(std::string_view buffer, SwayIpcFrame& frame,
                                     std::size_t& consumed) {
  if (buffer.size() < kSwayIpcHeaderSize) {
    return SwayIpcParseStatus::NeedMore;
  }
  if (std::memcmp(buffer.data(), kIpcMagic, 6) != 0) {
    return SwayIpcParseStatus::Malformed;
  }

  const std::uint32_t length = readU32(buffer.data() + 6);
  if (length > kSwayIpcMaxMessageBytes) {
    return SwayIpcParseStatus::Oversized;
  }
  if (buffer.size() - kSwayIpcHeaderSize < length) {
    return SwayIpcParseStatus::NeedMore;
  }

  frame.type = readU32(buffer.data() + 10);
  frame.payload.assign(buffer.data() + kSwayIpcHeaderSize, length);
  consumed = kSwayIpcHeaderSize + length;
  return SwayIpcParseStatus::Complete;
}

} // namespace obar
