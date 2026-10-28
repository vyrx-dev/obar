#pragma once

#include <vector>

namespace obar::workspace_layout {

inline constexpr float kPaddingX = 6.0F;
inline constexpr float kPaddingY = 3.0F;

struct SlotGeometry {
  float x = 0.0F;
  float width = 0.0F;
};

struct HighlightGeometry {
  float x = 0.0F;
  float width = 0.0F;
  float height = 0.0F;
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

[[nodiscard]] inline HighlightGeometry highlightGeometry(float slot_x, float slot_width,
                                                         float line_height) {
  return HighlightGeometry{slot_x, slot_width, line_height + 2.0F * kPaddingY};
}

} // namespace obar::workspace_layout
