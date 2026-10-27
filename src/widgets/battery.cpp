#include "widgets/battery.h"

#include <string>
#include <utility>

#include "services/battery/battery_service.h"
#include "text/text_renderer.h"

namespace obar {

BatteryWidget::BatteryWidget(BatteryService& service, BatteryFormats formats, int warning_threshold,
                             int critical_threshold)
    : service_(service), formats_(formats), warning_threshold_(warning_threshold),
      critical_threshold_(critical_threshold) {}

std::string BatteryWidget::label() const {
  return formatBatteryText(service_.snapshot(), formats_);
}

float BatteryWidget::measure(TextRenderer& text) const {
  return text.measure(label());
}

void BatteryWidget::draw(const WidgetContext& context, float x) const {
  if (context.viewport_width <= 0 || context.viewport_height <= 0) {
    return;
  }

  const std::string text = label();
  if (text.empty()) {
    return;
  }

  const BatterySnapshot& snapshot = service_.snapshot();
  Color color = context.config.foreground;
  if (snapshot.available && snapshot.present) {
    if (snapshot.capacity <= critical_threshold_) {
      color = context.config.danger;
    } else if (snapshot.capacity <= warning_threshold_) {
      color = context.config.warning;
    } else if (snapshot.state == BatteryState::Charging ||
               snapshot.state == BatteryState::PendingCharge) {
      color = context.config.charging;
    }
  }

  const float baseline =
      context.text_renderer.verticallyCenteredBaseline(static_cast<float>(context.viewport_height));
  context.text_renderer.draw(text, x, baseline, color, context.viewport_width,
                             context.viewport_height);
}

} // namespace obar
