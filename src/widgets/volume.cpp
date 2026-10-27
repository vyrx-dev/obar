#include "widgets/volume.h"

#include <string>
#include <utility>

#include "services/audio/volume_service.h"
#include "services/audio/volume_state.h"
#include "text/text_renderer.h"

namespace obar {

VolumeWidget::VolumeWidget(VolumeService& service, std::string format, std::string format_muted,
                           int scroll_step)
    : service_(service), format_(std::move(format)), format_muted_(std::move(format_muted)),
      scroll_step_(scroll_step) {}

std::string VolumeWidget::label() const {
  return formatVolumeText(service_.snapshot(), format_, format_muted_);
}

float VolumeWidget::measure(TextRenderer& text) const {
  return text.measure(label());
}

void VolumeWidget::draw(const WidgetContext& context, float x) const {
  if (context.viewport_width <= 0 || context.viewport_height <= 0) {
    return;
  }

  const std::string text = label();
  if (text.empty()) {
    return;
  }

  const float baseline =
      context.text_renderer.verticallyCenteredBaseline(static_cast<float>(context.viewport_height));
  context.text_renderer.draw(text, x, baseline, context.config.foreground, context.viewport_width,
                             context.viewport_height);
}

bool VolumeWidget::handleScroll(float local_x, float y, double delta, TextRenderer& text) {
  (void)local_x;
  (void)y;
  (void)text;
  const int direction = volumeScrollDirection(delta);
  if (direction == 0) {
    return false;
  }

  const int before = service_.snapshot().volume;
  if (!service_.adjustVolume(direction * scroll_step_)) {
    return false;
  }
  return service_.snapshot().volume != before;
}

} // namespace obar
