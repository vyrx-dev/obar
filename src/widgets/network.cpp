#include "widgets/network.h"

#include <string>

#include "bar/bar.h"
#include "services/network/network_state.h"
#include "text/text_renderer.h"

namespace obar {

namespace {

constexpr float kPaddingRight = 8.0F;

} // namespace

void NetworkWidget::draw(const NetworkSnapshot& snapshot, TextRenderer& text,
                         const BarConfig& config, int viewport_width, int viewport_height) const {
  if (viewport_width <= 0 || viewport_height <= 0) {
    return;
  }

  const std::string label = formatNetworkText(snapshot);
  const float label_width = text.measure(label);
  const float x = static_cast<float>(viewport_width) - kPaddingRight - label_width;
  const float baseline = text.verticallyCenteredBaseline(static_cast<float>(viewport_height));
  const Color color = snapshot.connected ? config.foreground : config.network_disconnected;
  text.draw(label, x, baseline, color, viewport_width, viewport_height);
}

} // namespace obar
