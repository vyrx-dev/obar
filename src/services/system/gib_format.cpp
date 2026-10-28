#include "services/system/gib_format.h"

#include "services/system/format_template.h"

namespace obar {

double gibFromBytes(std::uint64_t bytes) {
  return static_cast<double>(bytes) / static_cast<double>(kBytesPerGib);
}

double gibFromKib(std::uint64_t kib) {
  return static_cast<double>(kib) / static_cast<double>(kKibPerGib);
}

std::string formatGib(std::uint64_t bytes, std::string_view spec) {
  return formatFixed(gibFromBytes(bytes), formatPrecision(spec));
}

std::string formatGibFromKib(std::uint64_t kib, std::string_view spec) {
  return formatFixed(gibFromKib(kib), formatPrecision(spec));
}

} // namespace obar
