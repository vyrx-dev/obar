#pragma once

#include <cstdint>
#include <string>
#include <string_view>

namespace obar {

// Base-1024 binary units. Disk stats are bytes; /proc/meminfo is KiB.
inline constexpr std::uint64_t kBytesPerKib = 1024;
inline constexpr std::uint64_t kKibPerGib = kBytesPerKib * kBytesPerKib;
inline constexpr std::uint64_t kBytesPerGib = kKibPerGib * kBytesPerKib;

[[nodiscard]] double gibFromBytes(std::uint64_t bytes);

[[nodiscard]] double gibFromKib(std::uint64_t kib);

// Formats a byte or KiB quantity as GiB with the template fixed-point spec
// ("0.1f"), defaulting to one decimal like formatFixed.
[[nodiscard]] std::string formatGib(std::uint64_t bytes, std::string_view spec = {});

[[nodiscard]] std::string formatGibFromKib(std::uint64_t kib, std::string_view spec = {});

} // namespace obar
