#include <cmath>
#include <cstdint>
#include <cstdio>
#include <string>
#include <vector>

#include "widgets/workspace_layout.h"

namespace {

int failures = 0;

void expect(bool condition, const char* message) {
  if (!condition) {
    std::fprintf(stderr, "FAIL: %s\n", message);
    ++failures;
  }
}

bool near(double actual, double expected) {
  return std::abs(actual - expected) < 0.0001;
}

} // namespace

int main() {
  namespace layout = obar::workspace_layout;

  expect(near(layout::slotWidth(20.0F), 32.0), "slot width adds both horizontal paddings");
  expect(near(layout::slotWidth(0.0F), 12.0), "empty text still reserves the stable slot");

  {
    const std::vector<float> widths = {10.0F, 20.0F, 5.0F};
    const std::vector<layout::SlotGeometry> slots = layout::slotGeometry(widths);
    expect(slots.size() == 3, "one slot per workspace");
    if (slots.size() == 3) {
      expect(near(slots[0].x, 0.0), "first slot starts at zero");
      expect(near(slots[0].width, 22.0), "first slot width");
      expect(near(slots[1].x, 22.0), "slots are adjacent with no extra gap");
      expect(near(slots[1].width, 32.0), "second slot width");
      expect(near(slots[2].x, 54.0), "third slot starts after the second");
      expect(near(slots[2].width, 17.0), "third slot width");

      const double first_text_start = slots[0].x + layout::textOffset();
      const double first_text_end = first_text_start + widths[0];
      const double second_text_start = slots[1].x + layout::textOffset();
      const double second_text_end = second_text_start + widths[1];
      const double third_text_start = slots[2].x + layout::textOffset();
      expect(near(first_text_start, 6.0), "first text starts after its left padding");
      expect(near(second_text_start - first_text_end, 12.0), "first text-to-text gap is 12px");
      expect(near(third_text_start - second_text_end, 12.0), "second text-to-text gap is 12px");
      expect(
          near(slots.back().x + slots.back().width, widths[0] + widths[1] + widths[2] + 3.0 * 12.0),
          "total width reserves padding for every workspace");
    }
  }

  {
    const std::vector<float> widths = {8.0F, 8.0F};
    const std::vector<layout::SlotGeometry> first = layout::slotGeometry(widths);
    const std::vector<layout::SlotGeometry> second = layout::slotGeometry(widths);
    expect(near(first.back().x + first.back().width, second.back().x + second.back().width),
           "slot total does not depend on which workspace is active");
  }

  expect(layout::identity(42, "DP-1", "one") == "42", "nonzero id is the stable identity");
  expect(layout::identity(0, "DP-1", "one") != layout::identity(0, "DP-1", "two"),
         "output plus name distinguishes workspaces without ids");
  expect(layout::identity(0, "DP-1", "one") != layout::identity(0, "HDMI-1", "one"),
         "output distinguishes same-named workspaces without ids");

  expect(near(layout::easeOutCubic(0.0), 0.0), "ease-out starts at zero");
  expect(near(layout::easeOutCubic(1.0), 1.0), "ease-out ends at one");
  expect(near(layout::easeOutCubic(0.5), 0.875), "ease-out midpoint");
  expect(layout::easeOutCubic(0.25) < layout::easeOutCubic(0.5), "ease-out is monotonic");

  expect(near(layout::animationProgress(-1.0), 0.0), "negative elapsed clamps to zero");
  expect(near(layout::animationProgress(0.0), 0.0), "zero elapsed starts the animation");
  expect(near(layout::animationProgress(layout::kAnimationDurationSeconds), 1.0),
         "full duration completes the animation");
  expect(near(layout::animationProgress(layout::kAnimationDurationSeconds * 2.0), 1.0),
         "overshoot clamps to complete");

  expect(near(layout::interpolate(10.0F, 30.0F, 0.0), 10.0), "interpolation starts at from");
  expect(near(layout::interpolate(10.0F, 30.0F, 1.0), 30.0), "interpolation ends at to");
  expect(near(layout::interpolate(0.0F, 100.0F, layout::easeOutCubic(0.5)), 87.5),
         "eased midpoint produces the retarget position");

  if (failures != 0) {
    std::fprintf(stderr, "%d workspace layout test(s) failed\n", failures);
    return 1;
  }
  return 0;
}
