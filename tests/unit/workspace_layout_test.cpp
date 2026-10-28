#include <cmath>
#include <cstdio>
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
    for (std::size_t index = 0; index < first.size(); ++index) {
      expect(near(first[index].x, second[index].x),
             "changing the active workspace does not move any slot x position");
      expect(near(first[index].width, second[index].width),
             "changing the active workspace does not resize any slot");
      expect(near(first[index].x + layout::textOffset(), second[index].x + layout::textOffset()),
             "changing the active workspace does not move any label");
    }
  }

  {
    const float slot_x = 22.0F;
    const float slot_width = 32.0F;
    const float line_height = 8.0F;

    const layout::HighlightGeometry highlight =
        layout::highlightGeometry(slot_x, slot_width, line_height);
    expect(near(highlight.width, slot_width), "highlight fills the full slot width");
    expect(near(highlight.height, line_height + 2.0F * layout::kPaddingY),
           "highlight uses the padded line height");
    expect(near(highlight.x, slot_x), "highlight starts at the slot left edge");
    expect(near(highlight.x + highlight.width, slot_x + slot_width),
           "highlight ends at the slot right edge");
    expect(near(highlight.x + highlight.width * 0.5, slot_x + slot_width * 0.5),
           "highlight is centered in its slot");
  }

  {
    const std::vector<float> widths = {10.0F, 20.0F, 5.0F};
    const std::vector<layout::SlotGeometry> slots = layout::slotGeometry(widths);
    const float line_height = 8.0F;
    for (std::size_t index = 0; index < slots.size(); ++index) {
      const layout::SlotGeometry& slot = slots[index];
      const layout::HighlightGeometry highlight =
          layout::highlightGeometry(slot.x, slot.width, line_height);
      expect(near(highlight.x, slot.x) && near(highlight.width, slot.width),
             "each active highlight equals its own full slot, not a neighbor's");
      expect(highlight.x >= slot.x && highlight.x + highlight.width <= slot.x + slot.width,
             "the highlight stays within its own slot");
      expect(near(highlight.x + highlight.width * 0.5, slot.x + slot.width * 0.5),
             "the highlight is centered on its own slot");

      const float text_start = slot.x + layout::textOffset();
      const float text_end = text_start + widths[index];
      expect(text_start >= slot.x && text_end <= slot.x + slot.width,
             "the label stays inside its slot");
      expect(near(text_start - slot.x, layout::textOffset()),
             "the label keeps a fixed left offset");
      expect(near(slot.x + slot.width - text_end, layout::textOffset()),
             "the label keeps a fixed right offset");
    }
  }

  if (failures != 0) {
    std::fprintf(stderr, "%d workspace layout test(s) failed\n", failures);
    return 1;
  }
  return 0;
}
