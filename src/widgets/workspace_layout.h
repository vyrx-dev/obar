#pragma once

#include <algorithm>
#include <cstdint>
#include <string>
#include <string_view>
#include <vector>

namespace obar::workspace_layout {

inline constexpr float kPaddingX = 6.0F;
inline constexpr float kPaddingY = 3.0F;
inline constexpr double kAnimationDurationSeconds = 0.160;

struct SlotGeometry {
  float x = 0.0F;
  float width = 0.0F;
};

[[nodiscard]] inline float slotWidth(float text_width) {
  return text_width + 2.0F * kPaddingX;
}

[[nodiscard]] inline float textOffset() {
  return kPaddingX;
}

[[nodiscard]] inline std::vector<SlotGeometry> slotGeometry(const std::vector<float>& text_widths) {
  std::vector<SlotGeometry> slots;
  slots.reserve(text_widths.size());
  float x = 0.0F;
  for (const float text_width : text_widths) {
    const float width = slotWidth(text_width);
    slots.push_back(SlotGeometry{x, width});
    x += width;
  }
  return slots;
}

[[nodiscard]] inline std::string identity(std::uint64_t id, std::string_view output,
                                          std::string_view name) {
  if (id != 0) {
    return std::to_string(id);
  }
  std::string key(output);
  key.push_back('\x1f');
  key.append(name);
  return key;
}

[[nodiscard]] inline double easeOutCubic(double progress) {
  const double clamped = std::clamp(progress, 0.0, 1.0);
  const double remaining = 1.0 - clamped;
  return 1.0 - remaining * remaining * remaining;
}

[[nodiscard]] inline double animationProgress(double elapsed_seconds) {
  if (elapsed_seconds <= 0.0) {
    return 0.0;
  }
  return easeOutCubic(elapsed_seconds / kAnimationDurationSeconds);
}

[[nodiscard]] inline float interpolate(float from, float to, double progress) {
  return from + (to - from) * static_cast<float>(progress);
}

} // namespace obar::workspace_layout
