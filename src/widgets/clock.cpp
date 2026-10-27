#include "widgets/clock.h"

#include <ctime>
#include <utility>

#include "services/clock/clock_format.h"
#include "text/text_renderer.h"

namespace obar {

ClockWidget::ClockWidget(std::string format) : format_(std::move(format)) {}

std::string ClockWidget::currentText() const {
  const std::time_t now = std::time(nullptr);
  std::tm local_time{};
  if (localtime_r(&now, &local_time) == nullptr) {
    return {};
  }
  return formatClock(format_, local_time);
}

float ClockWidget::measure(TextRenderer& text) const {
  return text.measure(currentText());
}

void ClockWidget::draw(const WidgetContext& context, float x) const {
  if (context.viewport_width <= 0 || context.viewport_height <= 0) {
    return;
  }

  const std::string label = currentText();
  if (label.empty()) {
    return;
  }

  const float baseline =
      context.text_renderer.verticallyCenteredBaseline(static_cast<float>(context.viewport_height));
  context.text_renderer.draw(label, x, baseline, context.config.foreground, context.viewport_width,
                             context.viewport_height);
}

} // namespace obar
