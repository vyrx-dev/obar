#include <cstdio>
#include <cstring>
#include <string>
#include <vector>

#include "services/compositor/sway_ipc.h"

namespace {

int failures = 0;

void expect(bool condition, const char* message) {
  if (!condition) {
    std::fprintf(stderr, "FAIL: %s\n", message);
    ++failures;
  }
}

std::uint32_t readU32(const char* source) {
  return static_cast<std::uint32_t>(static_cast<unsigned char>(source[0])) |
         (static_cast<std::uint32_t>(static_cast<unsigned char>(source[1])) << 8U) |
         (static_cast<std::uint32_t>(static_cast<unsigned char>(source[2])) << 16U) |
         (static_cast<std::uint32_t>(static_cast<unsigned char>(source[3])) << 24U);
}

obar::SwayIpcParseStatus parse(const std::vector<char>& bytes, obar::SwayIpcFrame& frame,
                               std::size_t& consumed) {
  return obar::parseSwayIpcFrame(std::string_view(bytes.data(), bytes.size()), frame, consumed);
}

} // namespace

int main() {
  const std::string payload = R"(["workspace","window"])";
  const std::vector<char> encoded = obar::encodeSwayIpcRequest(2, payload);
  expect(encoded.size() == obar::kSwayIpcHeaderSize + payload.size(), "frame length");
  expect(std::memcmp(encoded.data(), "i3-ipc", 6) == 0, "frame magic");
  expect(readU32(encoded.data() + 6) == payload.size(), "encoded payload length");
  expect(readU32(encoded.data() + 10) == 2, "encoded message type");
  expect(std::memcmp(encoded.data() + obar::kSwayIpcHeaderSize, payload.data(), payload.size()) ==
             0,
         "encoded payload");

  obar::SwayIpcFrame frame;
  std::size_t consumed = 0;

  const std::vector<char> short_header(encoded.begin(), encoded.begin() + 5);
  expect(parse(short_header, frame, consumed) == obar::SwayIpcParseStatus::NeedMore,
         "partial header needs more");
  expect(consumed == 0, "partial header consumes nothing");

  const std::vector<char> partial_payload(encoded.begin(), encoded.end() - 1);
  expect(parse(partial_payload, frame, consumed) == obar::SwayIpcParseStatus::NeedMore,
         "partial payload needs more");
  expect(consumed == 0, "partial payload consumes nothing");

  expect(parse(encoded, frame, consumed) == obar::SwayIpcParseStatus::Complete, "complete frame");
  expect(consumed == encoded.size(), "complete frame consumes header and payload");
  expect(frame.type == 2, "decoded type");
  expect(frame.payload == payload, "decoded payload");

  std::vector<char> empty_frame = obar::encodeSwayIpcRequest(1, {});
  expect(parse(empty_frame, frame, consumed) == obar::SwayIpcParseStatus::Complete,
         "empty payload frame");
  expect(consumed == obar::kSwayIpcHeaderSize, "empty payload frame length");
  expect(frame.type == 1 && frame.payload.empty(), "empty payload decoded");

  std::vector<char> two_frames = obar::encodeSwayIpcRequest(1, "one");
  const std::vector<char> second = obar::encodeSwayIpcRequest(4, "two");
  two_frames.insert(two_frames.end(), second.begin(), second.end());
  expect(parse(two_frames, frame, consumed) == obar::SwayIpcParseStatus::Complete,
         "first of two frames");
  expect(frame.type == 1 && frame.payload == "one", "first frame decoded");
  const std::vector<char> rest(two_frames.begin() + static_cast<std::ptrdiff_t>(consumed),
                               two_frames.end());
  expect(parse(rest, frame, consumed) == obar::SwayIpcParseStatus::Complete,
         "second of two frames");
  expect(frame.type == 4 && frame.payload == "two", "second frame decoded");

  std::vector<char> bad_magic(encoded);
  bad_magic[0] = 'x';
  expect(parse(bad_magic, frame, consumed) == obar::SwayIpcParseStatus::Malformed,
         "bad magic is malformed");

  std::vector<char> oversized(obar::kSwayIpcHeaderSize, '\0');
  std::memcpy(oversized.data(), "i3-ipc", 6);
  const std::uint32_t too_large = static_cast<std::uint32_t>(obar::kSwayIpcMaxMessageBytes + 1);
  oversized[6] = static_cast<char>(too_large & 0xffU);
  oversized[7] = static_cast<char>((too_large >> 8U) & 0xffU);
  oversized[8] = static_cast<char>((too_large >> 16U) & 0xffU);
  oversized[9] = static_cast<char>((too_large >> 24U) & 0xffU);
  expect(parse(oversized, frame, consumed) == obar::SwayIpcParseStatus::Oversized,
         "oversized frame");

  if (failures != 0) {
    std::fprintf(stderr, "%d ipc test(s) failed\n", failures);
    return 1;
  }
  std::printf("sway ipc tests passed\n");
  return 0;
}
