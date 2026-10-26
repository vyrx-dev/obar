#include "widgets/network.h"

#include <string>

#include "services/network/network_service.h"
#include "text/text_renderer.h"

namespace obar {

NetworkWidget::NetworkWidget(NetworkService& service, NetworkFormats formats)
    : service_(service), formats_(std::move(formats)) {}

float NetworkWidget::measure(TextRenderer& text) const {
  const std::string label = formatNetworkText(service_.snapshot(), formats_);
  return text.measure(label);
}

void NetworkWidget::draw(const WidgetContext& context, float x) const {
  if (context.viewport_width <= 0 || context.viewport_height <= 0) {
    return;
  }

  const std::string label = formatNetworkText(service_.snapshot(), formats_);
  if (label.empty()) {
    return;
  }

  const float baseline =
      context.text_renderer.verticallyCenteredBaseline(static_cast<float>(context.viewport_height));
  const Color color = service_.snapshot().connected ? context.config.foreground
                                                    : context.config.network_disconnected;
  context.text_renderer.draw(label, x, baseline, color, context.viewport_width,
                             context.viewport_height);
}

} // namespace obar
