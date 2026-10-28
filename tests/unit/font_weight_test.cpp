#include <fontconfig/fontconfig.h>

#include <cstdio>

#include "text/font.h"

namespace {

int failures = 0;

void expect(bool condition, const char* message) {
  if (!condition) {
    std::fprintf(stderr, "FAIL: %s\n", message);
    ++failures;
  }
}

} // namespace

int main() {
  // Fontconfig uses its own weight scale, not CSS/OpenType values.
  expect(obar::fontconfigWeight(400) == FC_WEIGHT_REGULAR, "CSS 400 maps to FC_WEIGHT_REGULAR");
  expect(obar::fontconfigWeight(600) == FC_WEIGHT_SEMIBOLD, "CSS 600 maps to FC_WEIGHT_SEMIBOLD");
  expect(obar::fontconfigWeight(600) == FcWeightFromOpenType(600),
         "CSS 600 matches FcWeightFromOpenType");
  expect(obar::fontconfigWeight(600) != FC_WEIGHT_BLACK, "CSS 600 does not map to FC_WEIGHT_BLACK");
  expect(obar::fontconfigWeight(600) != 600, "raw CSS 600 is not an FC_WEIGHT value");
  expect(obar::fontconfigWeight(700) == FC_WEIGHT_BOLD, "CSS 700 maps to FC_WEIGHT_BOLD");
  expect(obar::fontconfigWeight(900) == FC_WEIGHT_BLACK, "CSS 900 maps to FC_WEIGHT_BLACK");
  expect(obar::fontconfigWeight(0) == FC_WEIGHT_REGULAR,
         "invalid weight falls back to FC_WEIGHT_REGULAR");

  if (failures != 0) {
    std::fprintf(stderr, "%d font weight test(s) failed\n", failures);
    return 1;
  }
  std::printf("font weight tests passed\n");
  return 0;
}
